// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ffmpeg

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/audio/decode"
	"github.com/nicholas-fedor/gofi/internal/audio/decode/check"
	"github.com/nicholas-fedor/gofi/internal/audio/output"
)

// Decoder decodes the formats gofi has no native decoder for by running ffmpeg.
//
// It has ffmpeg turn them into float stereo samples at a fixed rate, or a file at its own rate. It
// converts rates with the SoX resampler when ffmpeg was built with it.
type Decoder struct {
	// path is the ffmpeg executable.
	path string
	// rate is the sample rate of ffmpeg's output, or 0 for a file's own rate.
	rate int
	// soxr reports whether ffmpeg converts rates with the SoX resampler.
	soxr bool
}

// The ffmpeg runs.
const (
	// program is the name of the ffmpeg executable on the PATH.
	program = "ffmpeg"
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
	// probeTimeout bounds the run that reads a file's length and rate.
	probeTimeout = 10 * time.Second
	// soxrPrecision is the SoX resampler's precision in bits, which SoX names "Very High Quality".
	soxrPrecision = 28
)

var (
	// errNotInstalled is returned by [Find] when ffmpeg is not installed.
	errNotInstalled = errors.New("ffmpeg is not installed")
	// errFFmpegClosed is reported by a stream used after Close.
	errFFmpegClosed = errors.New("ffmpeg stream closed")
	// ffmpegEnvKeys are the environment variables ffmpeg keeps.
	ffmpegEnvKeys = []string{
		"PATH", "LD_LIBRARY_PATH", "DYLD_LIBRARY_PATH", "DYLD_FALLBACK_LIBRARY_PATH", "SYSTEMROOT", "WINDIR",
		"TEMP", "TMP", "TMPDIR",
	}
	// durationLine finds the length ffmpeg prints for its input.
	durationLine = regexp.MustCompile(`Duration: (\d+):(\d{2}):(\d{2}(?:\.\d+)?)`)
	// rateLine finds the sample rate that ffmpeg prints for its input's first audio stream.
	rateLine = regexp.MustCompile(`Stream #\d+:\d+.*: Audio: [^\n]*?, (\d+) Hz`)
)

// ffmpeg decodes the formats gofi has no native decoder for.
var _ decode.Decoder = (*Decoder)(nil)

// demuxers are the ffmpeg demuxers that read each codec gofi may hand ffmpeg.
//
// That includes the formats gofi decodes itself. ffmpeg's format_whitelist matches any of a
// demuxer's names, so "mov" covers MP4 and its kin, and "matroska" covers WebM. AAC arrives as ADTS
// or, from an HLS station, in an MPEG transport stream.
//
// An unknown codec has no demuxer. The exhaustive linter fails on a codec missing here, and the
// test fails on one without a demuxer.
var demuxers = map[audio.Codec][]string{
	audio.CodecUnknown: nil, audio.CodecMP3: {"mp3"}, audio.CodecFLAC: {"flac"}, audio.CodecWAV: {"wav"},
	audio.CodecOgg: {"ogg"}, audio.CodecVorbis: {"ogg"}, audio.CodecOpus: {"ogg"}, audio.CodecOggFLAC: {"ogg"},
	audio.CodecAAC: {"aac", "mpegts"}, audio.CodecALAC: {"mov"}, audio.CodecM4A: {"mov"},
	audio.CodecM4B: {"mov"}, audio.CodecMP4: {"mov"}, audio.CodecWebM: {"matroska"},
	audio.CodecMKA: {"matroska"}, audio.CodecWMA: {"asf"}, audio.CodecAIF: {"aiff"},
	audio.CodecAIFF: {"aiff"}, audio.CodecAPE: {"ape"}, audio.CodecWavPack: {"wv"}, audio.CodecMP2: {"mp3"},
}

// formatWhitelist is the -format_whitelist every ffmpeg run gets.
//
// It lists the demuxers of every codec once each, in order. Only those may read what gofi hands
// ffmpeg. The rest of its demuxers, such as the one for HLS, never read a file that claims to be in
// their format.
var formatWhitelist = whitelist(demuxers)

// Find looks for ffmpeg on the PATH, and whether it was built with the SoX resampler.
//
// Parameters:
//   - ctx: bounds the run that looks for the SoX resampler.
//   - rate: the sample rate ffmpeg should produce, such as the output's rate. For an output that
//     follows the tracks' rates, it is 0. That means a file's own rate, and
//     [output.DefaultSampleRate] for a stream.
//
// Returns:
//   - *Decoder: the decoder.
//   - error: a failure when ffmpeg is not on the PATH.
func Find(ctx context.Context, rate int) (*Decoder, error) {
	path, err := exec.LookPath(program)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errNotInstalled, err)
	}

	ff := &Decoder{path: path, rate: rate, soxr: false}

	ff.soxr = ff.hasSoxr(ctx)

	return ff, nil
}

// Installed reports whether ffmpeg is on the PATH, without running it.
//
// Returns:
//   - bool: true when [Find] would find it.
func Installed() bool {
	_, err := exec.LookPath(program)

	return err == nil
}

// Decode starts decoding in, and takes ownership of the body. A local file is read by its path, so
// formats that keep their index at the end, such as M4A, work and seeking is possible. Anything
// else is fed through stdin and cannot seek.
//
// Parameters:
//   - ctx: bounds ffmpeg for as long as the stream plays.
//   - in: the input. A decoder of each file's own rate decodes a stream on stdin at the input's
//     rate, since ffmpeg cannot read a stream's rate ahead, or without one at
//     [output.DefaultSampleRate].
//
// Returns:
//   - *decode.Decoded: the decoded stream, with its length when ffmpeg reports one for a file.
//   - error: the failure starting ffmpeg.
func (f *Decoder) Decode(ctx context.Context, in decode.Input) (*decode.Decoded, error) {
	src, path, rate := in.Body, in.Path, in.Rate

	stream := &ffmpegStream{
		ctx: ctx, err: nil, src: src, proc: nil, ff: f, path: "", rate: f.rate, pos: 0, frames: 0, ended: false,
	}

	if stream.rate == 0 {
		stream.rate = output.DefaultSampleRate
		if output.Playable(rate) {
			stream.rate = rate
		}
	}

	if path != "" {
		stream.path, stream.src = path, nil
		_ = src.Close()

		length, rate, err := f.probe(ctx, stream.path)
		if f.rate == 0 && rate > 0 {
			stream.rate = rate
		}

		if err == nil {
			stream.frames = audio.FrameCount(length, stream.rate)
		}
	}

	err := stream.start(ctx, 0)
	if err != nil {
		_ = stream.Close()

		return nil, err
	}

	return &decode.Decoded{
		Stream: stream,
		Format: beep.Format{
			SampleRate: beep.SampleRate(stream.rate), NumChannels: check.Channels,
			Precision: frameBytes / check.Channels,
		},
		Frames:   stream.frames,
		Seekable: stream.path != "" && stream.frames > 0, Live: nil, Damaged: nil, Revision: 0,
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
func (f *Decoder) Length(ctx context.Context, path string) (time.Duration, error) {
	length, _, err := f.probe(ctx, path)

	return length, err
}

// Path returns the ffmpeg executable.
//
// Returns:
//   - string: the path.
func (f *Decoder) Path() string {
	return f.path
}

// Soxr reports whether ffmpeg converts rates with the SoX resampler.
//
// Returns:
//   - bool: true when ffmpeg was built with it.
func (f *Decoder) Soxr() bool {
	return f.soxr
}

// command returns a run of ffmpeg bound to ctx. The run gets only the environment ffmpeg needs to
// start, so a variable such as FFREPORT cannot make it write files. It waits for ffmpeg's pipes
// once ffmpeg is killed.
//
// Parameters:
//   - ctx: bounds the run.
//   - args: the arguments.
//
// Returns:
//   - *[exec.Cmd]: the command.
func (f *Decoder) command(ctx context.Context, args ...string) *exec.Cmd {
	//nolint:gosec // The path is ffmpeg from the PATH, and the arguments are gofi's own.
	cmd := exec.CommandContext(ctx, f.path, args...)

	cmd.Env = ffmpegEnv(os.Environ())
	cmd.WaitDelay = waitDelay

	return cmd
}

// hasSoxr tells whether ffmpeg was built with the SoX resampler, by converting a moment of silence
// with it, since its help lists the resampler either way.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - bool: whether the conversion ran.
func (f *Decoder) hasSoxr(ctx context.Context) bool {
	ctx, cancel := context.WithTimeout(ctx, soxrProbeTimeout)
	defer cancel()

	cmd := f.command(ctx,
		"-hide_banner", "-nostdin", "-loglevel", "error", "-f", "lavfi", "-i", "anullsrc=r=48000:cl=stereo",
		"-t", "0.01", "-af", resampleFilter(output.DefaultSampleRate), "-f", "null", "-")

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
func (f *Decoder) probe(ctx context.Context, path string) (time.Duration, int, error) {
	var stderr bytes.Buffer

	// A file that keeps ffmpeg reading, such as a library scan's malformed one, holds up only its
	// own probe.
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()

	// With no output named, ffmpeg prints the input's details and exits with an error.
	cmd := f.command(ctx, "-hide_banner", "-nostdin", "-protocol_whitelist", fileProtocols,
		"-format_whitelist", formatWhitelist, "-i", path)

	cmd.Stderr = &limitedWriter{w: &stderr, mu: sync.Mutex{}, left: outputBuffer}

	_ = cmd.Run() //nolint:errcheck // ffmpeg exits with an error when no output is named.

	rate := 0
	if found := rateLine.FindSubmatch(stderr.Bytes()); found != nil {
		rate, _ = strconv.Atoi(string(found[1])) //nolint:errcheck // The pattern holds digits alone.
	}

	match := durationLine.FindSubmatch(stderr.Bytes())
	if match == nil {
		return 0, rate, fmt.Errorf("read length of %s: %w", path, decode.ErrUnsupportedCodec)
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
//   - [time.Duration]: the length, or the longest Duration, about 292 years, for a header that
//     claims a longer one.
//   - error: a part that does not parse.
func clockLength(hours, minutes, seconds []byte) (time.Duration, error) {
	wholeHours, hourErr := strconv.Atoi(string(hours))
	wholeMinutes, minuteErr := strconv.Atoi(string(minutes))
	fracSeconds, secondErr := strconv.ParseFloat(string(seconds), 64)

	err := errors.Join(hourErr, minuteErr, secondErr)
	if err != nil {
		return 0, fmt.Errorf("read ffmpeg length: %w", err)
	}

	// The parts add up as seconds in a float, which cannot wrap, and the pattern matches no sign.
	length, _ := audio.SecondsTime(float64(wholeHours)*time.Hour.Seconds() +
		float64(wholeMinutes)*time.Minute.Seconds() + fracSeconds)

	return length, nil
}

// ffmpegEnv returns the variables of an environment that ffmpeg needs to start. They say where it
// finds its libraries and give the system and temporary folders Windows programs read.
//
// Parameters:
//   - env: the environment, as KEY=value.
//
// Returns:
//   - []string: the variables ffmpeg keeps.
func ffmpegEnv(env []string) []string {
	kept := make([]string, 0, len(ffmpegEnvKeys))

	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")

		if slices.ContainsFunc(ffmpegEnvKeys, func(name string) bool { return strings.EqualFold(name, key) }) {
			kept = append(kept, entry)
		}
	}

	return kept
}

// whitelist joins the demuxers of every codec into a -format_whitelist.
//
// Parameters:
//   - byCodec: the demuxers of each codec.
//
// Returns:
//   - string: the demuxers' names in order, once each, separated by commas.
func whitelist(byCodec map[audio.Codec][]string) string {
	var names []string

	for codecNames := range maps.Values(byCodec) {
		names = append(names, codecNames...)
	}

	slices.Sort(names)

	return strings.Join(slices.Compact(names), ",")
}
