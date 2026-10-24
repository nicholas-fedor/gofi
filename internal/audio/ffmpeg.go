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
// them into float stereo samples at a fixed rate, or a file at its own rate. It converts rates
// with the SoX resampler when ffmpeg was built with it.
type FFmpeg struct {
	// path is the ffmpeg executable.
	path string
	// rate is the sample rate ffmpeg produces, or 0 for a file's own rate.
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
	// rateLine finds the sample rate ffmpeg prints for its input's first audio stream.
	rateLine = regexp.MustCompile(`Stream #\d+:\d+.*: Audio: [^\n]*?, (\d+) Hz`)
)

// FindFFmpeg looks for ffmpeg on the PATH, and whether it was built with the SoX resampler.
//
// Parameters:
//   - ctx: bounds the run that looks for the SoX resampler.
//   - rate: the sample rate ffmpeg should produce, usually the output rate, or 0 for a file's own
//     rate and [DefaultSampleRate] for a stream, as an output that follows the tracks' rates
//     plays them.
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
//   - rate: the input's sample rate when the caller knows it, such as a server track's, or 0. A
//     decoder of each file's own rate decodes a stream on stdin at it, since ffmpeg cannot read
//     a stream's rate ahead, or at [DefaultSampleRate] without it.
//
// Returns:
//   - *Decoded: the decoded stream, with its length when ffmpeg reports one for a file.
//   - error: the failure starting ffmpeg.
func (f *FFmpeg) Decode(ctx context.Context, src io.ReadCloser, rate int) (*Decoded, error) {
	stream := &ffmpegStream{
		ctx: ctx, err: nil, src: src, proc: nil, ff: f, path: "", rate: f.rate, pos: 0, frames: 0, ended: false,
	}

	if stream.rate == 0 {
		stream.rate = DefaultSampleRate
		if playableRate(rate) {
			stream.rate = rate
		}
	}

	if file, ok := src.(*os.File); ok {
		stream.path, stream.src = file.Name(), nil
		_ = file.Close()

		length, rate, err := f.probe(ctx, stream.path)
		if f.rate == 0 && rate > 0 {
			stream.rate = rate
		}

		if err == nil {
			stream.frames = beep.SampleRate(stream.rate).N(length)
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
			SampleRate: beep.SampleRate(stream.rate), NumChannels: channels, Precision: frameBytes / channels,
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
	length, _, err := f.probe(ctx, path)

	return length, err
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
		"-t", "0.01", "-af", resampleFilter(DefaultSampleRate), "-f", "null", "-")

	cmd.WaitDelay = waitDelay

	return cmd.Run() == nil
}

// probe reads the length of a local file and the sample rate of its first audio stream from the
// header ffmpeg prints, without decoding it.
//
// Parameters:
//   - ctx: bounds ffmpeg.
//   - path: the file.
//
// Returns:
//   - [time.Duration]: the length.
//   - int: the sample rate, or 0 when ffmpeg reports none.
//   - error: the run failure, or when ffmpeg reports no length.
func (f *FFmpeg) probe(ctx context.Context, path string) (time.Duration, int, error) {
	var stderr bytes.Buffer

	// With no output named, ffmpeg prints the input's details and exits with an error.
	//nolint:gosec // The path is ffmpeg from the PATH, reading the file to probe.
	cmd := exec.CommandContext(ctx, f.path,
		"-hide_banner", "-nostdin", "-protocol_whitelist", fileProtocols, "-i", path)

	cmd.Stderr = &limitedWriter{w: &stderr, mu: sync.Mutex{}, left: outputBuffer}
	cmd.WaitDelay = waitDelay

	_ = cmd.Run() //nolint:errcheck // ffmpeg exits with an error when no output is named.

	rate := 0
	if found := rateLine.FindSubmatch(stderr.Bytes()); found != nil {
		rate, _ = strconv.Atoi(string(found[1])) //nolint:errcheck // The pattern holds digits alone.
	}

	match := durationLine.FindSubmatch(stderr.Bytes())
	if match == nil {
		return 0, rate, fmt.Errorf("read length of %s: %w", path, ErrUnsupportedCodec)
	}

	length, err := clockLength(match[1], match[2], match[3])

	return length, rate, err
}

// resampleFilter returns the filter that converts to a rate with the SoX resampler.
//
// Parameters:
//   - rate: the rate to convert to.
//
// Returns:
//   - string: the filter.
func resampleFilter(rate int) string {
	return fmt.Sprintf("aresample=%d:resampler=soxr:precision=%d", rate, soxrPrecision)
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
