// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"slices"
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

// runError is a yt-dlp run that failed, with what yt-dlp said about it.
type runError struct {
	// Err is how the run ended, such as its exit status.
	Err error
	// kind is the kind of failure the message names, such as [ErrUnavailable] or [ErrSignIn],
	// or nil.
	kind error
	// Message is yt-dlp's last error line, with each link cut to its host, or "".
	Message string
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

var (
	// errOutputTooLarge is returned for a run that printed more than gofi reads.
	errOutputTooLarge = errors.New("yt-dlp printed more than gofi reads")
	// ErrUnavailable is matched by a run that failed because the video or playlist is not
	// available, such as a private or removed video.
	ErrUnavailable = errors.New("not available on YouTube")
	// ErrSignIn is matched by a run that failed because YouTube asks to sign in, such as for an
	// age-restricted video or a check that the viewer is not a bot.
	ErrSignIn = errors.New("YouTube asks to sign in")
	// ErrBotCheck is matched by a run that failed because YouTube asks to sign in to confirm the
	// viewer is not a bot. It matches [ErrSignIn].
	ErrBotCheck = fmt.Errorf("YouTube checks for bots: %w", ErrSignIn)
	// ErrPrivate is matched by a run that failed on a private video, which only an account it is
	// shared with plays. It matches [ErrUnavailable].
	ErrPrivate = fmt.Errorf("private video: %w", ErrUnavailable)
)

// What yt-dlp's messages say, in lower case, by the kind of failure they name. They are in the
// order they are checked, since a private video's message also asks to sign in.
var (
	// botPhrases mark YouTube's check that the viewer is not a bot.
	botPhrases = []string{"not a bot"}
	// privatePhrases mark a private video.
	privatePhrases = []string{"private video", "this video is private"}
	// signInPhrases mark a failure that signing in fixes, such as an age-restricted or
	// members-only video, or any reason YouTube gives that yt-dlp follows with its hint to pass
	// cookies.
	signInPhrases = []string{
		"sign in to confirm", "confirm your age", "inappropriate for some users", "members-only",
		"--cookies for the authentication", "login details are needed", "available for registered users",
	}
	// transientPhrases mark a refusal that passes, such as YouTube's rate limit, which no video
	// is marked unavailable for.
	transientPhrases = []string{"try again later", "rate-limited"}
	// unavailablePhrases mark a video or playlist that is not there to play: removed, or
	// blocked where the user is.
	unavailablePhrases = []string{
		"video unavailable", "has been removed", "is not available", "no longer available", "does not exist",
		"available in your country", "not available from your location", "blocked it in your country",
	}
)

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

// Error describes the run's failure.
//
// Returns:
//   - string: yt-dlp's message, or how the run ended when it said nothing.
func (e *runError) Error() string {
	if e.Message == "" {
		return "yt-dlp: " + e.Err.Error()
	}

	return "yt-dlp: " + e.Message
}

// Unwrap returns how the run ended, and the kind of failure its message describes.
//
// Returns:
//   - []error: the run's error, then [ErrUnavailable] or [ErrSignIn] when the message describes
//     one.
func (e *runError) Unwrap() []error {
	if e.kind == nil {
		return []error{e.Err}
	}

	return []error{e.Err, e.kind}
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

// runErrorOf describes a failed run from what yt-dlp wrote to its error stream.
//
// Parameters:
//   - err: how the run ended.
//   - stderr: the end of the error stream.
//
// Returns:
//   - *runError: the failure, with yt-dlp's last error line and the kind it names.
func runErrorOf(err error, stderr string) *runError {
	msg := lastError(stderr)

	return &runError{Err: err, kind: failureKind(msg), Message: msg}
}

// lastError returns yt-dlp's last error line without its ERROR: label, or its last line when it
// wrote no error line. The line is scrubbed and cut to 300 runes.
//
// Parameters:
//   - stderr: the end of the error stream.
//
// Returns:
//   - string: the message, or "" when yt-dlp wrote nothing.
func lastError(stderr string) string {
	var last, lastErr string

	for line := range strings.Lines(stderr) {
		line = strings.TrimSpace(line)

		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, "ERROR:"):
			lastErr = strings.TrimSpace(strings.TrimPrefix(line, "ERROR:"))
		default:
			last = line
		}
	}

	msg := lastErr
	if msg == "" {
		msg = last
	}

	msg = scrub(msg)
	if runes := []rune(msg); len(runes) > messageLimit {
		msg = string(runes[:messageLimit]) + "…"
	}

	return msg
}

// failureKind returns the kind of failure a yt-dlp message names.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - error: [ErrBotCheck], [ErrSignIn], [ErrPrivate], [ErrUnavailable], or nil.
func failureKind(msg string) error {
	lower := strings.ToLower(msg)
	has := func(phrase string) bool { return strings.Contains(lower, phrase) }

	switch {
	case slices.ContainsFunc(botPhrases, has):
		return ErrBotCheck
	case slices.ContainsFunc(privatePhrases, has):
		return ErrPrivate
	case slices.ContainsFunc(signInPhrases, has):
		return ErrSignIn
	case slices.ContainsFunc(transientPhrases, has):
		return nil
	case slices.ContainsFunc(unavailablePhrases, has):
		return ErrUnavailable
	default:
		return nil
	}
}
