// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// Runner runs yt-dlp with fixed argument lists and reads what it prints. Each run is bound to
// its context, which kills yt-dlp and the processes it started when it ends. Each run is waited
// for.
type Runner struct {
	// command builds each process, as [exec.CommandContext] does.
	command CommandFunc
	// path is the yt-dlp executable.
	path string
}

// CommandFunc builds a process that runs a program with arguments, bound to a context, as
// [exec.CommandContext] does. Tests build processes of their own.
type CommandFunc func(ctx context.Context, name string, args ...string) *exec.Cmd

// tailBuffer keeps the last bytes written to it, for yt-dlp's error stream, which ends with the
// error that matters.
type tailBuffer struct {
	// data holds the bytes kept.
	data []byte
	// mu guards data, since exec copies the stream on its own goroutine.
	mu sync.Mutex
	// limit is how many bytes are kept.
	limit int
}

// yt-dlp run limits.
const (
	// Program is the name yt-dlp is looked up by on the PATH.
	Program = "yt-dlp"
	// outputLimit is the most a run may print: a flat playlist of a thousand entries fits.
	outputLimit = 16 << 20
	// stderrLimit is how much of yt-dlp's error stream is kept.
	stderrLimit = 64 << 10
	// messageLimit is the most runes of yt-dlp's message that an error includes.
	messageLimit = 300
	// waitDelay bounds waiting for yt-dlp's pipes once it is killed.
	waitDelay = 2 * time.Second
	// versionTimeout bounds asking yt-dlp for its version.
	versionTimeout = 15 * time.Second
	// runLimit bounds any run that prints, such as a playlist's listing, so a yt-dlp that hangs
	// never holds its caller for longer.
	runLimit = time.Minute
)

// errOutputTooLarge is returned for a run that printed more than gofi reads.
var errOutputTooLarge = errors.New("yt-dlp printed more than gofi reads")

// FindRunner looks for yt-dlp on the PATH.
//
// Returns:
//   - *Runner: the runner.
//   - error: [toolchain.ErrNoYtdlp] when yt-dlp is not on the PATH.
func FindRunner() (*Runner, error) {
	path, err := exec.LookPath(Program)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", toolchain.ErrNoYtdlp, err)
	}

	return NewRunner(path, exec.CommandContext), nil
}

// InstalledVersion looks for yt-dlp on the PATH, as [FindRunner] does, and asks it for its
// version. A command that adds a YouTube source checks yt-dlp this way before it asks anything.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - string: the version, such as 2026.08.19.
//   - error: [toolchain.ErrNoYtdlp] when yt-dlp is not on the PATH, or the run's failure.
func InstalledVersion(ctx context.Context) (string, error) {
	runner, err := FindRunner()
	if err != nil {
		return "", err
	}

	return runner.Version(ctx)
}

// NewRunner returns a runner of the yt-dlp at path. [FindRunner] finds the one on PATH, and
// tests pass a command that runs a fake.
//
// Parameters:
//   - path: the yt-dlp executable.
//   - command: builds each process, [exec.CommandContext] outside tests.
//
// Returns:
//   - *Runner: the runner.
func NewRunner(path string, command CommandFunc) *Runner {
	return &Runner{command: command, path: path}
}

// Output runs yt-dlp to its end and returns what it printed. The run lasts at most a minute.
//
// Parameters:
//   - ctx: bounds the run, which is killed when it ends.
//   - args: the arguments, a fixed list with "--" before any link.
//
// Returns:
//   - []byte: what yt-dlp printed on its output.
//   - error: an error for a run that printed more than 16 MiB, an error with yt-dlp's last error
//     line for a failed run, the error of ctx or of the limit when either ended the run, or the
//     start failure.
func (r *Runner) Output(ctx context.Context, args []string) ([]byte, error) {
	ctx, stop := context.WithTimeout(ctx, runLimit)
	defer stop()

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	cmd, stderr := r.prepare(runCtx, args)

	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("start yt-dlp: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("start yt-dlp: %w", err)
	}

	data, readErr := io.ReadAll(io.LimitReader(out, outputLimit+1))
	if len(data) > outputLimit {
		cancel()
	}

	waitErr := cmd.Wait()

	switch {
	case len(data) > outputLimit:
		return nil, errOutputTooLarge
	case ctx.Err() != nil:
		return nil, fmt.Errorf("yt-dlp: %w", context.Cause(ctx))
	case waitErr != nil:
		return nil, runErrorOf(waitErr, stderr.String())
	case readErr != nil:
		return nil, fmt.Errorf("read yt-dlp output: %w", readErr)
	default:
		return data, nil
	}
}

// Version asks yt-dlp for its version.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - string: the version, such as 2026.08.19.
//   - error: an error with yt-dlp's last error line for a failed run, or the start failure.
func (r *Runner) Version(ctx context.Context) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()

	out, err := r.Output(ctx, []string{"--version"})
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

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

// prepare builds one yt-dlp process: in a process group of its own where the system has them,
// with its error stream kept and its pipes closed soon after it is killed.
//
// Parameters:
//   - ctx: bounds the process.
//   - args: the arguments.
//
// Returns:
//   - *[exec.Cmd]: the process, not started.
//   - *tailBuffer: what it writes to its error stream.
func (r *Runner) prepare(ctx context.Context, args []string) (*exec.Cmd, *tailBuffer) {
	cmd := r.command(ctx, r.path, args...)
	stderr := &tailBuffer{data: nil, mu: sync.Mutex{}, limit: stderrLimit}

	cmd.Stderr = stderr
	cmd.WaitDelay = waitDelay

	group(cmd)

	return cmd, stderr
}
