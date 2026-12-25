// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package refusal

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/cause"
)

// Named is an error and the phrases that name it in a message.
type Named struct {
	// Err is the error.
	Err error
	// Phrases are the phrases, in lower case.
	Phrases []string
}

var (
	// ErrUnavailable is matched by a refusal of a video or playlist that is not available, such as a
	// private or removed video.
	ErrUnavailable = cause.New("not available on YouTube", cause.Unavailable)
	// ErrSignIn is matched by a refusal that asks to sign in, such as for an age-restricted video or a
	// check that the viewer is not a bot.
	ErrSignIn = cause.New("YouTube asks to sign in", cause.SignIn)
	// ErrBotCheck is matched by a refusal that asks to sign in to confirm the viewer is not a bot. It
	// matches [ErrSignIn].
	ErrBotCheck = fmt.Errorf("YouTube checks for bots: %w", ErrSignIn)
	// ErrPrivate is matched by a refusal of a private video, which only an account it is shared with
	// plays. It matches [ErrUnavailable].
	ErrPrivate = fmt.Errorf("private video: %w", ErrUnavailable)
	// errRateLimited is matched by a refusal because YouTube limits the requests for now.
	errRateLimited = cause.New("YouTube limits the requests for now", cause.RateLimited)
	// errRequest is matched by an HTTP status that refuses the request itself.
	errRequest = errors.New("request refused")
)

// What YouTube's reasons say, in lower case, by the refusal they name.
var (
	// botPhrases mark YouTube's check that the viewer is not a bot.
	botPhrases = []string{"not a bot"}
	// privatePhrases mark a private video.
	privatePhrases = []string{"private video", "this video is private"}
	// signInPhrases mark a refusal that signing in fixes, such as of an age-restricted or members-only
	// video, or any reason that yt-dlp follows with its hint to pass cookies.
	signInPhrases = []string{
		"sign in to confirm", "confirm your age", "inappropriate for some users", "members-only",
		"--cookies for the authentication", "login details are needed", "available for registered users",
	}
	// transientPhrases mark a refusal that passes, such as YouTube's rate limit, which no video is
	// marked unavailable for.
	transientPhrases = []string{"try again later", "rate-limited"}
	// unavailablePhrases mark a video or playlist that is removed, blocked where the user is, or shown to
	// no one.
	unavailablePhrases = []string{
		"video unavailable", "video is unavailable", "has been removed", "is not available", "no longer available",
		"does not exist", "is unviewable",
		"available in your country", "not available from your location", "blocked it in your country",
	}
)

// Match returns the first error of a list that a message names, in any case.
//
// Parameters:
//   - message: the message.
//   - list: the errors, in the order they are checked.
//
// Returns:
//   - error: the error, or nil for a message that names none of them.
func Match(message string, list []Named) error {
	lower := strings.ToLower(message)

	for _, named := range list {
		if slices.ContainsFunc(named.Phrases, func(phrase string) bool { return strings.Contains(lower, phrase) }) {
			return named.Err
		}
	}

	return nil
}

// Of returns the refusal a reason names.
//
// Parameters:
//   - reason: YouTube's reason, or a message of yt-dlp that repeats it.
//
// Returns:
//   - error: [ErrBotCheck], [ErrPrivate], [ErrSignIn], a refusal of [cause.RateLimited],
//     [ErrUnavailable], or nil for a reason that names none of them.
func Of(reason string) error {
	// The phrases of a private video come first, since its message also asks to sign in.
	return Match(reason, []Named{
		{Err: ErrBotCheck, Phrases: botPhrases},
		{Err: ErrPrivate, Phrases: privatePhrases},
		{Err: ErrSignIn, Phrases: signInPhrases},
		{Err: errRateLimited, Phrases: transientPhrases},
		{Err: ErrUnavailable, Phrases: unavailablePhrases},
	})
}

// Status returns the refusal an HTTP error status of YouTube stands for.
//
// A status such as 403 or 404 refuses gofi's request and says nothing of the video, which yt-dlp may still
// get. Only a status that limits the requests or tells of a failing server gives a [cause.Kind].
//
// Parameters:
//   - code: the HTTP status, such as 403.
//
// Returns:
//   - error: a failure of [cause.RateLimited], of [cause.ServerError], or of no kind.
func Status(code int) error {
	status := cause.Status(code)

	switch cause.Of(status) {
	case cause.RateLimited, cause.ServerError:
		return status
	default:
		return fmt.Errorf("%w: HTTP %d", errRequest, code)
	}
}
