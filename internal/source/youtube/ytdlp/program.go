// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"
)

// CommandFunc builds a process that runs a program with arguments, bound to a context, or a process
// of a test's own.
type CommandFunc func(ctx context.Context, name string, args ...string) *exec.Cmd

// program is an executable this package runs, which is yt-dlp or a JavaScript runtime.
//
// The end of a run's context kills the program and the processes it started, and each run is waited
// for.
type program struct {
	// command builds each process.
	command CommandFunc
	// path is the executable.
	path string
}

// tailBuffer keeps the last bytes written to it, for a program's error stream, which ends with the
// error that matters.
type tailBuffer struct {
	// data holds the bytes kept.
	data []byte
	// mu guards data, since exec copies the stream on its own goroutine.
	mu sync.Mutex
	// limit is how many bytes are kept.
	limit int
}

// Limits of a run.
const (
	// outputLimit is the most a run may print, enough for a flat playlist of a thousand entries.
	outputLimit = 16 << 20
	// stderrLimit is how much of the error stream is kept.
	stderrLimit = 64 << 10
	// messageLimit is the most runes of yt-dlp's message that an error includes.
	messageLimit = 300
	// waitDelay bounds waiting for the pipes once the program is killed.
	waitDelay = 2 * time.Second
	// runLimit bounds any run that prints, such as a playlist's listing, so a yt-dlp that hangs
	// never holds its caller for longer.
	runLimit = time.Minute
)

// errOutputTooLarge is returned for a run that printed more than gofi reads.
var errOutputTooLarge = errors.New("yt-dlp printed more than gofi reads")

// String returns what is kept.
//
// Returns:
//   - string: the end of the stream.
func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return string(b.data)
}

// Write keeps the end of what is written.
//
// Parameters:
//   - chunk: the bytes.
//
// Returns:
//   - int: len(chunk), since every write succeeds.
//   - error: always nil.
func (b *tailBuffer) Write(chunk []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.data = append(b.data, chunk...)
	if len(b.data) > b.limit {
		b.data = append([]byte(nil), b.data[len(b.data)-b.limit:]...)
	}

	return len(chunk), nil
}

// output runs yt-dlp to its end, for at most a minute, and returns what it printed.
//
// Parameters:
//   - ctx: bounds the run, which is killed when it ends.
//   - args: the arguments.
//
// Returns:
//   - []byte: what yt-dlp printed on its output.
//   - error: an error for a run that printed more than 16 MiB, an error with yt-dlp's last error line
//     for a failed run, the error of ctx or of the limit when either ended the run, or [ErrFailed] when
//     yt-dlp does not start.
func (p program) output(ctx context.Context, args []string) ([]byte, error) {
	ctx, stop := context.WithTimeout(ctx, runLimit)
	defer stop()

	cmd, stderr := p.prepare(ctx, args)

	out, err := start(ctx, cmd, stderr)
	if err != nil {
		return nil, err
	}

	data, readErr := io.ReadAll(io.LimitReader(out, outputLimit+1))
	if len(data) > outputLimit {
		stop()
	}

	err = ended(ctx, cmd.Wait(), stderr)

	switch {
	case len(data) > outputLimit:
		return nil, errOutputTooLarge
	case err != nil:
		return nil, err
	case readErr != nil:
		return nil, fmt.Errorf("read yt-dlp output: %w", readErr)
	default:
		return data, nil
	}
}

// prepare builds one process. It runs in a process group of its own where the system has them. Its
// error stream is kept, and its pipes close soon after it is killed.
//
// Parameters:
//   - ctx: bounds the process.
//   - args: the arguments.
//
// Returns:
//   - *[exec.Cmd]: the process, not started.
//   - *tailBuffer: what it writes to its error stream.
func (p program) prepare(ctx context.Context, args []string) (*exec.Cmd, *tailBuffer) {
	cmd := p.command(ctx, p.path, args...)
	stderr := &tailBuffer{data: nil, mu: sync.Mutex{}, limit: stderrLimit}

	cmd.Stderr = stderr
	cmd.WaitDelay = waitDelay

	group(cmd)

	return cmd, stderr
}

// start starts a process with a pipe on its output.
//
// Parameters:
//   - ctx: bounds the process, which does not start once it has ended.
//   - cmd: the process.
//   - stderr: what it writes to its error stream.
//
// Returns:
//   - [io.ReadCloser]: the output, which waiting for the process closes.
//   - error: the cause of ctx, or the start failure, which matches [ErrFailed].
func start(ctx context.Context, cmd *exec.Cmd, stderr *tailBuffer) (io.ReadCloser, error) {
	out, err := cmd.StdoutPipe()
	if err == nil {
		err = cmd.Start()
	}

	if err != nil {
		return nil, ended(ctx, err, stderr)
	}

	return out, nil
}
