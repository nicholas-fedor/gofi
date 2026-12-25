// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
)

// runError is a yt-dlp run that failed, with what yt-dlp said about it.
type runError struct {
	// Err is how the run ended, such as its exit status.
	Err error
	// kind is the kind of failure the message names, such as [refusal.ErrUnavailable] or [ErrFailed],
	// or nil.
	kind error
	// Message is yt-dlp's last error line, with each link cut to its host, or "".
	Message string
}

// errorLabel starts the lines in which yt-dlp says why a run failed.
const errorLabel = "ERROR:"

var (
	// ErrFailed is matched by a run that failed because of yt-dlp itself. That is one that did not
	// start, crashed, or found no way to read a video that YouTube plays.
	ErrFailed = cause.New("yt-dlp failed", cause.YtdlpFailed)
	// ErrBadOutput is returned when yt-dlp prints something gofi cannot read. It matches [ErrFailed].
	ErrBadOutput = fmt.Errorf("%w: it printed something gofi cannot read", ErrFailed)
	// errLookup is matched by a run that failed because a server's name was not found.
	errLookup = cause.New("yt-dlp could not find a server's name", cause.Lookup)
	// errRefused is matched by a run that failed because a server refused the connection.
	errRefused = cause.New("a server refused yt-dlp's connection", cause.Refused)
	// errUnreachable is matched by a run that failed because this computer has no route to a
	// server.
	errUnreachable = cause.New("yt-dlp has no route to a server", cause.Unreachable)
	// errTimeout is matched by a run that failed because a server did not answer in time.
	errTimeout = cause.New("a server did not answer yt-dlp in time", cause.Timeout)
	// errMix is matched by a run that failed because yt-dlp does not list a mix by its ID. It does not match
	// [ErrFailed], since yt-dlp works for everything else.
	errMix = cause.New("yt-dlp does not list a mix by its ID", cause.YtdlpFailed)
)

// mixMessage finds what yt-dlp says of a mix it reads by the mix's ID. YouTube shows no one the page of a
// mix, even of one that plays.
var mixMessage = regexp.MustCompile(`\[youtube:tab\] RD[\w-]+: .*is unviewable`)

// What yt-dlp's messages say, in lower case, by the kind of failure they name.
var (
	// albumPhrases mark a YouTube Music album that does not exist.
	albumPhrases = []string{"failed to resolve album to playlist"}
	// lookupPhrases mark a server name that was not found. The quote starts the name, since yt-dlp also
	// says that it failed to resolve an album or a link.
	lookupPhrases = []string{
		"failed to resolve '", "name or service not known", "temporary failure in name resolution",
		"nodename nor servname", "getaddrinfo failed",
	}
	// refusedPhrases mark a server that refused the connection.
	refusedPhrases = []string{"connection refused"}
	// unreachablePhrases mark a network or a host with no route to it.
	unreachablePhrases = []string{"network is unreachable", "no route to host"}
	// timeoutPhrases mark a server that did not answer in time.
	timeoutPhrases = []string{"timed out"}
	// failedPhrases mark a failure of yt-dlp itself. yt-dlp asks to report each error it did not
	// expect. It finds no format when it could not read the ones YouTube has.
	failedPhrases = []string{
		"please report this issue", "requested format is not available", "no video formats found",
	}
)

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
//   - []error: the run's error, and then the kind when the message has one.
func (e *runError) Unwrap() []error {
	if e.kind == nil {
		return []error{e.Err}
	}

	return []error{e.Err, e.kind}
}

// Fallback returns what YouTube itself gives, or runs yt-dlp for it when YouTube does not serve.
//
// Parameters:
//   - ctx: bounds both.
//   - ask: asks YouTube itself.
//   - run: runs yt-dlp.
//
// Returns:
//   - T: what the first that served gave.
//   - error: the cause of ctx, or what [Reason] makes of both failures.
//
//nolint:ireturn // T is the type of what is asked for, not an interface.
func Fallback[T any](ctx context.Context, ask, run func(ctx context.Context) (T, error)) (T, error) {
	var none T

	found, asked := ask(ctx)
	if asked == nil {
		return found, nil
	}

	if ctx.Err() != nil {
		return none, fmt.Errorf("ask YouTube: %w", context.Cause(ctx))
	}

	found, err := run(ctx)
	if err != nil {
		return none, Reason(asked, err)
	}

	return found, nil
}

// Prefer returns what yt-dlp gives, or asks YouTube itself when yt-dlp is not installed or failed itself.
// It serves what YouTube refused gofi before, which yt-dlp is likelier to get.
//
// Parameters:
//   - ctx: bounds both.
//   - run: runs yt-dlp.
//   - ask: asks YouTube itself.
//
// Returns:
//   - T: what the first that served gave.
//   - error: the run's failure, or what [Reason] makes of both failures.
//
//nolint:ireturn // T is the type of what is asked for, not an interface.
func Prefer[T any](ctx context.Context, run, ask func(ctx context.Context) (T, error)) (T, error) {
	var none T

	found, failed := run(ctx)
	if failed == nil {
		return found, nil
	}

	if ctx.Err() != nil || !troubled(failed) {
		return none, failed
	}

	found, err := ask(ctx)
	if err != nil {
		return none, Reason(err, failed)
	}

	return found, nil
}

// Reason returns why a step failed that asked YouTube itself first and then ran yt-dlp.
//
// The run's failure says why, unless yt-dlp is not installed or failed itself. YouTube's own refusal
// then says why, when it names something gofi reads, such as a removed video or a network that is
// down.
//
// Parameters:
//   - asked: why YouTube's answer did not serve.
//   - run: why the run failed.
//
// Returns:
//   - error: the reason. A run's failure that gives no more than yt-dlp's own trouble holds asked too.
func Reason(asked, run error) error {
	switch {
	case !troubled(run):
		return run
	case cause.Of(asked) != cause.Unknown:
		return asked
	default:
		return fmt.Errorf("%w (YouTube itself: %w)", run, asked)
	}
}

// troubled reports whether a run failed because of yt-dlp itself, which says nothing of what was asked
// for.
//
// Parameters:
//   - run: why the run failed.
//
// Returns:
//   - bool: whether yt-dlp is not installed or failed itself.
func troubled(run error) bool {
	kind := cause.Of(run)

	return kind == cause.NoYtdlp || kind == cause.YtdlpFailed
}

// ended returns how a run of yt-dlp ended.
//
// Parameters:
//   - ctx: the run's context, whose end killed it.
//   - waited: how waiting for it ended.
//   - stderr: the end of its error stream.
//
// Returns:
//   - error: the cause of ctx, an error with yt-dlp's last error line for a failed run, or nil.
func ended(ctx context.Context, waited error, stderr *tailBuffer) error {
	switch {
	case ctx.Err() != nil:
		return fmt.Errorf("yt-dlp: %w", context.Cause(ctx))
	case waited != nil:
		return runErrorOf(waited, stderr.String())
	default:
		return nil
	}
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
	line, labeled := lastError(stderr)

	kind := failureKind(line)
	if kind == nil && !labeled {
		// yt-dlp labels every reason it has, so a run without one crashed or refused its arguments.
		kind = ErrFailed
	}

	return &runError{Err: err, kind: kind, Message: shorten(line)}
}

// lastError returns yt-dlp's last error line without its "ERROR:" label, or its last line when it
// wrote no error line.
//
// Parameters:
//   - stderr: the end of the error stream.
//
// Returns:
//   - string: the line as yt-dlp wrote it, or "" when it wrote nothing.
//   - bool: whether it is an error line.
func lastError(stderr string) (string, bool) {
	var last, lastErr string

	for line := range strings.Lines(stderr) {
		line = strings.TrimSpace(line)

		switch {
		case line == "":
			continue
		case strings.HasPrefix(line, errorLabel):
			lastErr = strings.TrimSpace(strings.TrimPrefix(line, errorLabel))
		default:
			last = line
		}
	}

	if lastErr != "" {
		return lastErr, true
	}

	return last, false
}

// shorten makes a line of yt-dlp's fit to show and log. Each link in it is cut to its host, and the
// line to 300 runes.
//
// Parameters:
//   - line: the line.
//
// Returns:
//   - string: the message.
func shorten(line string) string {
	msg := scrub(line)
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
//   - error: [refusal.ErrUnavailable] for a missing album, a failure of the network or of a mix that matches
//     its [cause.Kind], [ErrFailed], what [refusal.Of] reads in the message, or nil.
func failureKind(msg string) error {
	if mixMessage.MatchString(msg) {
		return errMix
	}

	// The album comes before yt-dlp's own failures, since yt-dlp asks to report a missing album too.
	own := refusal.Match(msg, []refusal.Named{
		{Err: refusal.ErrUnavailable, Phrases: albumPhrases},
		{Err: errLookup, Phrases: lookupPhrases},
		{Err: errRefused, Phrases: refusedPhrases},
		{Err: errUnreachable, Phrases: unreachablePhrases},
		{Err: errTimeout, Phrases: timeoutPhrases},
		{Err: ErrFailed, Phrases: failedPhrases},
	})
	if own != nil {
		return own //nolint:wrapcheck // The error is the kind itself.
	}

	// "Requested format is not available" also reads as a video that is not available, so a refusal is
	// looked for last.
	return refusal.Of(msg) //nolint:wrapcheck // The refusal is the kind itself.
}
