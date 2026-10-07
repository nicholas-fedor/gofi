// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package audio

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"sync"
	"time"

	"github.com/gopxl/beep/v2"
)

// FFmpeg decodes the formats gofi has no native decoder for by running ffmpeg, which turns
// them into float stereo samples at a fixed rate.
type FFmpeg struct {
	// path is the ffmpeg executable.
	path string
	// rate is the sample rate ffmpeg produces.
	rate int
}

// ffmpegStream is one running ffmpeg decode. Seeking restarts ffmpeg at the new position.
type ffmpegStream struct {
	// ctx bounds every ffmpeg the stream runs, for as long as it plays.
	ctx context.Context //nolint:containedctx // A seek restarts ffmpeg under the stream's own lifetime.
	// err is the first failure, reported by Err.
	err error
	// src is the input for a stream fed through stdin, or nil for a file read by path.
	src io.ReadCloser
	// proc is the running ffmpeg, or nil after Close.
	proc *ffmpegProcess
	// ff is the decoder that started the stream.
	ff *FFmpeg
	// path is the input file, or "" for a stream fed through stdin.
	path string
	// pos is the frame position.
	pos int
	// frames is the length in frames, or 0 when unknown.
	frames int
	// ended reports that the output ended, so later calls give nothing.
	ended bool
}

// ffmpegProcess is one ffmpeg run and the pipe of its output.
type ffmpegProcess struct {
	// cmd is the process.
	cmd *exec.Cmd
	// out reads its output.
	out *bufio.Reader
	// stop kills the process.
	stop context.CancelFunc
	// stderr collects its error messages.
	stderr *bytes.Buffer
}

// limitedWriter keeps at most left bytes and drops the rest, so a chatty ffmpeg cannot grow
// memory without bound.
type limitedWriter struct {
	// w receives the bytes kept.
	w io.Writer
	// mu guards left, since exec copies stderr on its own goroutine.
	mu sync.Mutex
	// left is how many more bytes are kept.
	left int
}

// FFmpeg tuning.
const (
	// frameBytes is one interleaved stereo frame of float32 samples.
	frameBytes = 8
	// outputBuffer is the read buffer on ffmpeg's output.
	outputBuffer = 64 << 10
	// waitDelay bounds waiting for ffmpeg's pipes after it is killed.
	waitDelay = time.Second
)

var (
	// ErrNoFFmpeg is returned by [FindFFmpeg] when ffmpeg is not installed.
	ErrNoFFmpeg = errors.New("ffmpeg is not installed")
	// errFFmpegClosed is reported by a stream used after Close.
	errFFmpegClosed = errors.New("ffmpeg stream closed")
	// durationLine finds the length ffmpeg prints for its input.
	durationLine = regexp.MustCompile(`Duration: (\d+):(\d{2}):(\d{2}(?:\.\d+)?)`)
)

var _ beep.StreamSeekCloser = (*ffmpegStream)(nil)

// FindFFmpeg looks for ffmpeg on the PATH.
//
// Parameters:
//   - rate: the sample rate ffmpeg should produce, usually the output rate.
//
// Returns:
//   - *FFmpeg: the decoder.
//   - error: [ErrNoFFmpeg] when ffmpeg is not on the PATH.
func FindFFmpeg(rate int) (*FFmpeg, error) {
	path, err := exec.LookPath("ffmpeg")
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrNoFFmpeg, err)
	}

	return &FFmpeg{path: path, rate: rate}, nil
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
	cmd := exec.CommandContext(ctx, f.path, "-hide_banner", "-nostdin", "-i", path)

	cmd.Stderr = &stderr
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

// Close stops ffmpeg and closes the input.
//
// Returns:
//   - error: always nil. A failed run shows in Err.
func (s *ffmpegStream) Close() error {
	s.stop()

	if s.src != nil {
		_ = s.src.Close()
		s.src = nil
	}

	return nil
}

// Err returns the first failure.
//
// Returns:
//   - error: the failure, or nil.
func (s *ffmpegStream) Err() error {
	return s.err
}

// Len returns the length in frames, or 0 when unknown.
//
// Returns:
//   - int: the length.
func (s *ffmpegStream) Len() int {
	return s.frames
}

// Position returns the frame position.
//
// Returns:
//   - int: the position.
func (s *ffmpegStream) Position() int {
	return s.pos
}

// Seek restarts ffmpeg at frame. Only files can seek.
//
// Parameters:
//   - frame: the frame to continue from.
//
// Returns:
//   - error: [ErrNotSeekable] for a stream fed through stdin, or the failure restarting ffmpeg.
func (s *ffmpegStream) Seek(frame int) error {
	if s.path == "" {
		return ErrNotSeekable
	}

	s.stop()

	err := s.start(s.ctx, frame)
	if err != nil {
		return err
	}

	s.pos, s.err, s.ended = frame, nil, false

	return nil
}

// Stream fills samples with decoded frames.
//
// Parameters:
//   - samples: where the frames go.
//
// Returns:
//   - int: how many frames were filled.
//   - bool: false at the end of the stream or after a failure.
func (s *ffmpegStream) Stream(samples [][2]float64) (int, bool) {
	if s.proc == nil {
		s.err = errFFmpegClosed

		return 0, false
	}

	if s.ended {
		return 0, false
	}

	var frame [frameBytes]byte

	for i := range samples {
		_, err := io.ReadFull(s.proc.out, frame[:])
		if err != nil {
			s.finish(err)

			return i, i > 0
		}

		samples[i][0] = float64(math.Float32frombits(binary.LittleEndian.Uint32(frame[0:4])))
		samples[i][1] = float64(math.Float32frombits(binary.LittleEndian.Uint32(frame[4:8])))
		s.pos++
	}

	return len(samples), true
}

// finish records why the output ended. A clean end is not a failure.
//
// Parameters:
//   - err: the read error that ended the output.
func (s *ffmpegStream) finish(err error) {
	s.ended = true

	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		waitErr := s.proc.cmd.Wait()
		if waitErr != nil && s.err == nil {
			s.err = fmt.Errorf("ffmpeg: %w: %s", waitErr, bytes.TrimSpace(s.proc.stderr.Bytes()))
		}

		return
	}

	if s.err == nil {
		s.err = fmt.Errorf("read ffmpeg output: %w", err)
	}
}

// start runs ffmpeg from frame on.
//
// Parameters:
//   - ctx: bounds ffmpeg, the stream's own context.
//   - frame: the frame to start at.
//
// Returns:
//   - error: the failure starting ffmpeg.
func (s *ffmpegStream) start(ctx context.Context, frame int) error {
	ctx, cancel := context.WithCancel(ctx)

	args := []string{"-hide_banner", "-loglevel", "error"}

	// A file is read by path, and ffmpeg must not touch stdin. A stream comes through stdin.
	input := "pipe:0"
	if s.path != "" {
		args, input = append(args, "-nostdin"), s.path
	}

	if frame > 0 {
		offset := beep.SampleRate(s.ff.rate).D(frame).Seconds()

		args = append(args, "-ss", strconv.FormatFloat(offset, 'f', 3, 64))
	}

	args = append(args, "-i", input, "-vn", "-f", "f32le", "-ac", "2", "-ar", strconv.Itoa(s.ff.rate), "pipe:1")

	//nolint:gosec // The path is ffmpeg from the PATH, and the arguments are fixed.
	cmd := exec.CommandContext(ctx, s.ff.path, args...)

	cmd.WaitDelay = waitDelay

	if s.src != nil {
		cmd.Stdin = s.src
	}

	stderr := &bytes.Buffer{}

	cmd.Stderr = &limitedWriter{w: stderr, mu: sync.Mutex{}, left: outputBuffer}

	out, err := cmd.StdoutPipe()
	if err != nil {
		cancel()

		return fmt.Errorf("start ffmpeg: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		cancel()

		return fmt.Errorf("start ffmpeg: %w", err)
	}

	s.proc = &ffmpegProcess{cmd: cmd, out: bufio.NewReaderSize(out, outputBuffer), stop: cancel, stderr: stderr}

	return nil
}

// stop kills a running ffmpeg and waits for it.
func (s *ffmpegStream) stop() {
	if s.proc == nil {
		return
	}

	s.proc.stop()

	// Closing stdin's source unblocks the copy into ffmpeg, so Wait can return.
	if s.src != nil {
		_ = s.src.Close()
	}

	// A killed ffmpeg always reports its signal, which says nothing new.
	_ = s.proc.cmd.Wait() //nolint:errcheck // The process was killed on purpose.
	s.proc = nil
}

// Write keeps what fits and reports every byte written.
//
// Parameters:
//   - data: the bytes.
//
// Returns:
//   - int: len(data).
//   - error: the underlying write failure.
func (l *limitedWriter) Write(data []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	keep := data[:min(len(data), l.left)]

	l.left -= len(keep)

	_, err := l.w.Write(keep)
	if err != nil {
		return 0, err //nolint:wrapcheck // The writer is a buffer.
	}

	return len(data), nil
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
