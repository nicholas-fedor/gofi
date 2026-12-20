// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ytdlp

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/cause"
)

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

var (
	// ErrUnavailable is matched by a run that failed because the video or playlist is not
	// available, such as a private or removed video.
	ErrUnavailable = cause.New("not available on YouTube", cause.Unavailable)
	// ErrSignIn is matched by a run that failed because YouTube asks to sign in, such as for an
	// age-restricted video or a check that the viewer is not a bot.
	ErrSignIn = cause.New("YouTube asks to sign in", cause.SignIn)
	// ErrBotCheck is matched by a run that failed because YouTube asks to sign in to confirm the
	// viewer is not a bot. It matches [ErrSignIn].
	ErrBotCheck = fmt.Errorf("YouTube checks for bots: %w", ErrSignIn)
	// ErrPrivate is matched by a run that failed on a private video, which only an account it is
	// shared with plays. It matches [ErrUnavailable].
	ErrPrivate = fmt.Errorf("private video: %w", ErrUnavailable)
	// errRateLimited is matched by a run that failed because YouTube limits the requests for now.
	errRateLimited = cause.New("YouTube limits the requests for now", cause.RateLimited)
	// errLookup is matched by a run that failed because a server's name was not found.
	errLookup = cause.New("yt-dlp could not find a server's name", cause.Lookup)
	// errRefused is matched by a run that failed because a server refused the connection.
	errRefused = cause.New("a server refused yt-dlp's connection", cause.Refused)
	// errUnreachable is matched by a run that failed because this computer has no route to a
	// server.
	errUnreachable = cause.New("yt-dlp has no route to a server", cause.Unreachable)
	// errTimeout is matched by a run that failed because a server did not answer in time.
	errTimeout = cause.New("a server did not answer yt-dlp in time", cause.Timeout)
)

// What yt-dlp's messages say, in lower case, by the kind of failure they name.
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
	// lookupPhrases mark a server name that was not found, as the system's resolver words it.
	lookupPhrases = []string{
		"failed to resolve", "name or service not known", "temporary failure in name resolution",
		"nodename nor servname", "getaddrinfo failed",
	}
	// refusedPhrases mark a server that refused the connection.
	refusedPhrases = []string{"connection refused"}
	// unreachablePhrases mark a network or a host with no route to it.
	unreachablePhrases = []string{"network is unreachable", "no route to host"}
	// timeoutPhrases mark a server that did not answer in time.
	timeoutPhrases = []string{"timed out"}
	// unavailablePhrases mark a video or playlist that is not there to play: removed, or
	// blocked where the user is.
	unavailablePhrases = []string{
		"video unavailable", "has been removed", "is not available", "no longer available", "does not exist",
		"available in your country", "not available from your location", "blocked it in your country",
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
//   - []error: the run's error, then [ErrUnavailable] or [ErrSignIn] when the message describes
//     one.
func (e *runError) Unwrap() []error {
	if e.kind == nil {
		return []error{e.Err}
	}

	return []error{e.Err, e.kind}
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
//   - error: [ErrBotCheck], [ErrSignIn], [ErrPrivate], [ErrUnavailable], a failure of the network
//     or the rate limit that matches its [cause.Kind], or nil.
func failureKind(msg string) error {
	lower := strings.ToLower(msg)
	has := func(phrase string) bool { return strings.Contains(lower, phrase) }

	// kinds are in the order they are checked, since a private video's message also asks to sign
	// in.
	kinds := []struct {
		kind    error
		phrases []string
	}{
		{ErrBotCheck, botPhrases},
		{ErrPrivate, privatePhrases},
		{ErrSignIn, signInPhrases},
		{errRateLimited, transientPhrases},
		{errLookup, lookupPhrases},
		{errRefused, refusedPhrases},
		{errUnreachable, unreachablePhrases},
		{errTimeout, timeoutPhrases},
		{ErrUnavailable, unavailablePhrases},
	}

	for _, named := range kinds {
		if slices.ContainsFunc(named.phrases, has) {
			return named.kind
		}
	}

	return nil
}
