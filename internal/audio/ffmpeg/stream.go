// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ffmpeg

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"math"
	"os/exec"
	"strconv"
	"sync"

	"github.com/gopxl/beep/v2"

	"github.com/nicholas-fedor/gofi/internal/audio"
)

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
	ff *Decoder
	// path is the input file, or "" for a stream fed through stdin.
	path string
	// rate is the sample rate of ffmpeg's output for the stream.
	rate int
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
	// input feeds a stream to ffmpeg through stdin and keeps the first failure reading it, or is
	// nil for a file read by path.
	input *inputReader
}

// inputReader passes a stream's input to ffmpeg and keeps the first failure reading it. exec
// drops that failure once ffmpeg itself fails, as ffmpeg does when its input stops before any
// audio.
type inputReader struct {
	// err is the first failure reading the input, other than its end.
	err error
	// src is the input.
	src io.Reader
	// mu guards err, since exec copies stdin on its own goroutine.
	mu sync.Mutex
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

var _ beep.StreamSeekCloser = (*ffmpegStream)(nil)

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
//   - error: [audio.ErrNotSeekable] for a stream fed through stdin, or the failure restarting ffmpeg.
func (s *ffmpegStream) Seek(frame int) error {
	if s.path == "" {
		return audio.ErrNotSeekable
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

// finish records why the output ended. A clean end is not a failure. When ffmpeg fails after its
// input failed, the input's failure is the one recorded, such as yt-dlp's, since ffmpeg failed
// only because the input stopped.
//
// Parameters:
//   - err: the read error that ended the output.
func (s *ffmpegStream) finish(err error) {
	s.ended = true

	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		waitErr := s.proc.cmd.Wait()

		switch {
		case waitErr == nil || s.err != nil:
		case s.proc.input.failure() != nil:
			s.err = fmt.Errorf("read input: %w", s.proc.input.failure())
		default:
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
	// Either way ffmpeg may open nothing else. A file or a stream whose content is a playlist,
	// such as HLS, then cannot make it fetch an address of its choosing.
	input, protocols := "pipe:0", pipeProtocols
	if s.path != "" {
		args, input, protocols = append(args, "-nostdin"), s.path, fileProtocols
	}

	// Only the formats that gofi hands to ffmpeg may be read. The rest of its demuxers, such as the one
	// for HLS, never read a file that claims to be in their format.
	args = append(args, "-protocol_whitelist", protocols, "-format_whitelist", formatWhitelist)

	if frame > 0 {
		offset, _ := audio.FrameTime(int64(frame), s.rate)

		args = append(args, "-ss", strconv.FormatFloat(offset.Seconds(), 'f', 3, 64))
	}

	args = append(args, "-i", input, "-vn")

	// The filter includes the rate. Otherwise ffmpeg would convert to the -ar rate with its own
	// resampler first.
	if s.ff.soxr {
		args = append(args, "-af", resampleFilter(s.rate))
	}

	args = append(args, "-f", "f32le", "-ac", "2", "-ar", strconv.Itoa(s.rate), "pipe:1")

	cmd := s.ff.command(ctx, args...)

	var fed *inputReader

	if s.src != nil {
		fed = &inputReader{err: nil, src: s.src, mu: sync.Mutex{}}
		cmd.Stdin = fed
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

	s.proc = &ffmpegProcess{
		cmd: cmd, out: bufio.NewReaderSize(out, outputBuffer), stop: cancel, stderr: stderr, input: fed,
	}

	return nil
}

// stop kills a running ffmpeg and waits for it.
func (s *ffmpegStream) stop() {
	if s.proc == nil {
		return
	}

	s.proc.stop()

	// Closing the source of stdin unblocks the copy into ffmpeg, so Wait can return.
	if s.src != nil {
		_ = s.src.Close()
	}

	// A killed ffmpeg always reports its signal, which says nothing new.
	_ = s.proc.cmd.Wait() //nolint:errcheck // The process was killed on purpose.
	s.proc = nil
}

// Read reads the input and keeps the first failure, other than the input's end.
//
// Parameters:
//   - dst: the buffer.
//
// Returns:
//   - int: how many bytes were read.
//   - error: the input's error, unchanged.
func (r *inputReader) Read(dst []byte) (int, error) {
	read, err := r.src.Read(dst)
	if err != nil && !errors.Is(err, io.EOF) {
		r.mu.Lock()

		if r.err == nil {
			r.err = err
		}

		r.mu.Unlock()
	}

	return read, err //nolint:wrapcheck // The input's error, EOF included, passes through as it is.
}

// failure returns the first failure reading the input.
//
// Returns:
//   - error: the failure, or nil for a reader that is nil or read without one.
func (r *inputReader) failure() error {
	if r == nil {
		return nil
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	return r.err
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
