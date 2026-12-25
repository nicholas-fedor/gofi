// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
)

// Runner runs yt-dlp with fixed argument lists and reads what it prints.
//
// It looks for yt-dlp at each run, so a yt-dlp installed or updated while gofi runs serves the next
// one. A run without yt-dlp fails with [toolchain.ErrNoYtdlp].
//
// It remembers whether yt-dlp works, for [Runner.Probe]. It is safe for concurrent use.
type Runner struct {
	// look finds a program on the PATH.
	look LookFunc
	// command builds each process.
	command CommandFunc
	// failure is why the last run that says anything of yt-dlp failed because of yt-dlp itself, or nil.
	failure error
	// mu guards failure and proved.
	mu sync.Mutex
	// proved reports whether yt-dlp read the test video in this run of gofi.
	proved bool
}

// LookFunc returns the path of a program on the PATH, as [exec.LookPath] does.
type LookFunc func(file string) (string, error)

const (
	// Program is the name yt-dlp is looked up by on the PATH.
	Program = "yt-dlp"
	// versionTimeout bounds asking yt-dlp for its version.
	versionTimeout = 15 * time.Second
)

// Installed returns the runner of the yt-dlp on the PATH.
//
// Returns:
//   - *Runner: the runner.
func Installed() *Runner {
	return NewRunner(exec.LookPath, exec.CommandContext)
}

// NewRunner returns a runner of the yt-dlp that a lookup finds. [Installed] looks on the PATH, and
// tests pass a lookup and a command of a fake.
//
// Parameters:
//   - look: finds yt-dlp and the JavaScript runtimes.
//   - command: builds each process.
//
// Returns:
//   - *Runner: the runner.
func NewRunner(look LookFunc, command CommandFunc) *Runner {
	return &Runner{look: look, command: command, failure: nil, mu: sync.Mutex{}, proved: false}
}

// Path returns where yt-dlp is.
//
// Returns:
//   - string: the path of yt-dlp.
//   - error: [toolchain.ErrNoYtdlp].
func (r *Runner) Path() (string, error) {
	found, err := r.find()

	return found.path, err
}

// Proved records that yt-dlp read the test video, which [Runner.Probe] then reports until yt-dlp
// fails.
func (r *Runner) Proved() {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.proved = true
}

// Read runs yt-dlp to its end, for at most a minute, and decodes the JSON it prints on its last line. It
// marks the call the context belongs to as [source.Answered] once yt-dlp printed any.
//
// Parameters:
//   - ctx: bounds the run, which is killed when it ends.
//   - args: the arguments. That is a fixed list with "--" before any link.
//   - into: points at what the JSON decodes into.
//
// Returns:
//   - error: [toolchain.ErrNoYtdlp], an error for a run that printed more than 16 MiB, an error with
//     yt-dlp's last error line for a failed run, the error of ctx or of the limit when either ended
//     the run, [ErrFailed] when yt-dlp does not start, or [ErrBadOutput].
func (r *Runner) Read(ctx context.Context, args []string, into any) error {
	found, err := r.find()
	if err != nil {
		return err
	}

	out, err := found.output(ctx, args)
	if err == nil {
		// yt-dlp prints JSON only for what YouTube answered.
		source.Answered(ctx)

		err = decode(out, into)
	}

	r.note(err)

	return err
}

// Version asks yt-dlp for its version.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - string: the version, such as 2026.08.19.
//   - error: [toolchain.ErrNoYtdlp], an error with yt-dlp's last error line for a failed run, or
//     [ErrFailed] when yt-dlp does not start.
func (r *Runner) Version(ctx context.Context) (string, error) {
	found, err := r.find()
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(ctx, versionTimeout)
	defer cancel()

	// The version prints without a word of YouTube, so it says nothing of whether yt-dlp works there.
	out, err := found.output(ctx, []string{"--version"})
	if err != nil {
		return "", err
	}

	return strings.TrimSpace(string(out)), nil
}

// find looks for yt-dlp.
//
// Returns:
//   - program: yt-dlp.
//   - error: [toolchain.ErrNoYtdlp].
func (r *Runner) find() (program, error) {
	path, err := r.look(Program)
	if err != nil {
		return program{command: nil, path: ""}, fmt.Errorf("%w: %w", toolchain.ErrNoYtdlp, err)
	}

	return program{command: r.command, path: path}, nil
}

// note remembers what the end of a run says of yt-dlp. A run that failed because of the video, the
// network, or its caller says nothing.
//
// Parameters:
//   - err: how the run ended, or nil.
func (r *Runner) note(err error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	switch {
	case err == nil:
		r.failure = nil
	case errors.Is(err, ErrFailed):
		r.failure, r.proved = err, false
	default:
		// The failure is not yt-dlp's.
	}
}

// decode reads the JSON on the last line of what yt-dlp printed that is not blank.
//
// Parameters:
//   - out: the output.
//   - into: points at what the JSON decodes into.
//
// Returns:
//   - error: [ErrBadOutput].
func decode(out []byte, into any) error {
	lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))

	err := json.Unmarshal(lines[len(lines)-1], into)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBadOutput, err)
	}

	return nil
}
