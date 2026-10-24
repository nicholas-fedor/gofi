// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/gopxl/beep/v2"
)

// FFmpeg decodes the formats gofi has no native decoder for by running ffmpeg, which turns
// them into float stereo samples at a fixed rate. It converts rates with the SoX resampler when
// ffmpeg was built with it.
type FFmpeg struct {
	// path is the ffmpeg executable.
	path string
	// rate is the sample rate ffmpeg produces.
	rate int
	// soxr reports whether ffmpeg converts rates with the SoX resampler.
	soxr bool
}

// FFmpeg tuning.
const (
	// frameBytes is one interleaved stereo frame of float32 samples.
	frameBytes = 8
	// outputBuffer is the read buffer on ffmpeg's output.
	outputBuffer = 64 << 10
	// fileProtocols are the only protocols ffmpeg may open while it reads a local file.
	fileProtocols = "file"
	// pipeProtocols are the only protocols ffmpeg may open while it reads a stream on stdin.
	pipeProtocols = "pipe"
	// waitDelay bounds waiting for ffmpeg's pipes after it is killed.
	waitDelay = time.Second
	// soxrProbeTimeout bounds the run that tells whether ffmpeg has the SoX resampler.
	soxrProbeTimeout = 5 * time.Second
	// soxrPrecision is the SoX resampler's precision in bits, its very high quality setting.
	soxrPrecision = 28
)

var (
	// ErrNoFFmpeg is returned by [FindFFmpeg] when ffmpeg is not installed.
	ErrNoFFmpeg = errors.New("ffmpeg is not installed")
	// errFFmpegClosed is reported by a stream used after Close.
	errFFmpegClosed = errors.New("ffmpeg stream closed")
	// durationLine finds the length ffmpeg prints for its input.
	durationLine = regexp.MustCompile(`Duration: (\d+):(\d{2}):(\d{2}(?:\.\d+)?)`)
)

// FindFFmpeg looks for ffmpeg on the PATH, and whether it was built with the SoX resampler.
//
// Parameters:
//   - ctx: bounds the run that looks for the SoX resampler.
//   - rate: the sample rate ffmpeg should produce, usually the output rate.
//
// Returns:
//   - *FFmpeg: the decoder.
//   - error: [ErrNoFFmpeg] when ffmpeg is not on the PATH.
func FindFFmpeg(ctx context.Context, rate int) (*FFmpeg, error) {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoFFmpeg, err)
	}

	ff := &FFmpeg{path: path, rate: rate, soxr: false}

	ff.soxr = ff.hasSoxr(ctx)

	return ff, nil
}

// Decode starts decoding src. A file is read by path, so formats that keep their index at the
// end, such as M4A, work and seeking is possible. Anything else is fed through stdin and cannot
// seek. Decode takes ownership of src.
//
// Parameters:
//   - ctx: bounds ffmpeg for as long as the stream plays.
//   - src: the input, an [*os.File] for a local file.
//
// Returns:
//   - *Decoded: the decoded stream, with its length when ffmpeg reports one for a file.
//   - error: the failure starting ffmpeg.
func (f *FFmpeg) Decode(ctx context.Context, src io.ReadCloser) (*Decoded, error) {
	stream := &ffmpegStream{ctx: ctx, err: nil, src: src, proc: nil, ff: f, path: "", pos: 0, frames: 0, ended: false}

	if file, ok := src.(*os.File); ok {
		stream.path, stream.src = file.Name(), nil
		_ = file.Close()

		length, err := f.Length(ctx, stream.path)
		if err == nil {
			stream.frames = beep.SampleRate(f.rate).N(length)
		}
	}

	err := stream.start(ctx, 0)
	if err != nil {
		_ = stream.Close()

		return nil, err
	}

	return &Decoded{
		Stream:   stream,
		Warnings: nil,
		Format: beep.Format{
			SampleRate: beep.SampleRate(f.rate), NumChannels: channels, Precision: frameBytes / channels,
		},
		Codec:    CodecFFmpeg,
		Frames:   stream.frames,
		Seekable: stream.path != "" && stream.frames > 0,
	}, nil
}

// Length reads the length of a local file from the header ffmpeg prints, without decoding it.
//
// Parameters:
//   - ctx: bounds ffmpeg.
//   - path: the file.
//
// Returns:
//   - [time.Duration]: the length.
//   - error: the run failure, or when ffmpeg reports no length.
func (f *FFmpeg) Length(ctx context.Context, path string) (time.Duration, error) {
	var stderr bytes.Buffer

	// With no output named, ffmpeg prints the input's details and exits with an error.
	//nolint:gosec // The path is ffmpeg from the PATH, reading the file to probe.
	cmd := exec.CommandContext(ctx, f.path,
		"-hide_banner", "-nostdin", "-protocol_whitelist", fileProtocols, "-i", path)

	cmd.Stderr = &limitedWriter{w: &stderr, mu: sync.Mutex{}, left: outputBuffer}
	cmd.WaitDelay = waitDelay

	_ = cmd.Run() //nolint:errcheck // ffmpeg exits with an error when no output is named.

	match := durationLine.FindSubmatch(stderr.Bytes())
	if match == nil {
		return 0, fmt.Errorf("read length of %s: %w", path, ErrUnsupportedCodec)
	}

	return clockLength(match[1], match[2], match[3])
}

// Path returns the ffmpeg executable.
//
// Returns:
//   - string: the path.
func (f *FFmpeg) Path() string {
	return f.path
}

// Soxr reports whether ffmpeg converts rates with the SoX resampler.
//
// Returns:
//   - bool: true when ffmpeg was built with it.
func (f *FFmpeg) Soxr() bool {
	return f.soxr
}

// hasSoxr tells whether ffmpeg was built with the SoX resampler, by converting a moment of
// silence with it. Its help names the resampler either way.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - bool: whether the conversion ran.
func (f *FFmpeg) hasSoxr(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, soxrProbeTimeout)
	defer cancel()

	//nolint:gosec // The path is ffmpeg from the PATH, and the arguments are fixed.
	cmd := exec.CommandContext(ctx, f.path,
		"-hide_banner", "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo",
		"-t", "0.01", "-af", f.resampleFilter(), "-f", "null", "-")

	cmd.WaitDelay = waitDelay

	return cmd.Run() == nil
}

// resampleFilter returns the filter that converts to the output rate with the SoX resampler.
//
// Returns:
//   - string: the filter.
func (f *FFmpeg) resampleFilter() string {
	return fmt.Sprintf("aresample=%d:resampler=soxr:precision=%d", f.rate, soxrPrecision)
}

// clockLength turns the parts of an ffmpeg "Duration: h:mm:ss.ss" line into a length.
//
// Parameters:
//   - hours: the hours.
//   - minutes: the minutes.
//   - seconds: the seconds, with a fraction.
//
// Returns:
//   - [time.Duration]: the length.
//   - error: a part that does not parse.
func clockLength(hours, minutes, seconds []byte) (time.Duration, error) {
	wholeHours, hourErr := strconv.Atoi(string(hours))
	wholeMinutes, minuteErr := strconv.Atoi(string(minutes))
	fracSeconds, secondErr := strconv.ParseFloat(string(seconds), 64)

	err := errors.Join(hourErr, minuteErr, secondErr)
	if err != nil {
		return 0, fmt.Errorf("read ffmpeg length: %w", err)
	}

	return time.Duration(wholeHours)*time.Hour + time.Duration(wholeMinutes)*time.Minute +
		time.Duration(fracSeconds*float64(time.Second)), nil
}
