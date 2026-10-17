// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/hls"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud/oauth"
)

// APIError is an answer of SoundCloud's API that gofi has no sentinel for.
type APIError struct {
	// Message is SoundCloud's message, cut short, or "".
	Message string
	// Status is the HTTP status.
	Status int
}

// apiBody is an error answer of SoundCloud's API.
type apiBody struct {
	// Message describes the error.
	Message string `json:"message"`
}

// messageLimit is the most runes of SoundCloud's message an error carries.
const messageLimit = 200

var (
	// ErrSignedOut is returned when SoundCloud no longer accepts the account's sign-in. It is
	// wrapped with [remote.ErrSignIn], since signing in again fixes it.
	ErrSignedOut = oauth.ErrSignedOut
	// ErrRateLimited is returned for an answer of HTTP 429: the app has made too many requests
	// for now, or played its 15,000 streams for the day.
	ErrRateLimited = oauth.ErrRateLimited
	// ErrPreviewOnly is returned for a track SoundCloud serves to the account as a 30-second
	// preview alone, which gofi does not play.
	ErrPreviewOnly = errors.New("preview only: SoundCloud serves this account a 30-second preview of the track alone")
	// ErrUnavailable is returned for a track SoundCloud does not stream to the account.
	ErrUnavailable = errors.New("unavailable: SoundCloud does not stream the track to this account")
	// ErrDRM is returned for a track whose stream is protected by DRM, which gofi never plays.
	ErrDRM = errors.New("SoundCloud streams the track with DRM, which gofi does not play")
	// ErrBadRef is returned for a ref that is not a SoundCloud track or playlist.
	ErrBadRef = errors.New("not a SoundCloud track or playlist")
	// ErrNotFound is returned for a track or playlist SoundCloud does not have.
	ErrNotFound = errors.New("not found on SoundCloud")
	// ErrBadResponse is returned for an answer gofi cannot read.
	ErrBadResponse = oauth.ErrBadResponse
	// ErrForeignLink is returned for a link SoundCloud's answer names off its API's host, which
	// the account's token never goes to.
	ErrForeignLink = errors.New("SoundCloud's answer links off its API")
	// errUnauthorized is an access token the API refuses, which a new one fixes.
	errUnauthorized = errors.New("the access token was refused")
	// errForbidden is a request the API refuses for the account.
	errForbidden = errors.New("SoundCloud refused the request")
	// errArtRefused is an artwork request the CDN answers with neither the image nor 404.
	errArtRefused = errors.New("the CDN refused the artwork")
)

// Error describes the answer.
//
// Returns:
//   - string: the status and SoundCloud's message.
func (e *APIError) Error() string {
	text := fmt.Sprintf("SoundCloud's API answered HTTP %d", e.Status)

	if e.Message != "" {
		text += ": " + e.Message
	}

	return text
}

// apiAnswer reads an error answer of the API.
//
// Parameters:
//   - status: the HTTP status.
//   - body: the answer.
//
// Returns:
//   - error: errUnauthorized for 401, errForbidden for 403, [ErrNotFound] for 404,
//     [ErrRateLimited] for 429, or an [*APIError].
func apiAnswer(status int, body []byte) error {
	switch status {
	case http.StatusUnauthorized:
		return errUnauthorized
	case http.StatusForbidden:
		return errForbidden
	case http.StatusNotFound:
		return ErrNotFound
	case http.StatusTooManyRequests:
		return ErrRateLimited
	default:
		var answer apiBody

		// An answer that does not decode gives no message, and the status says the rest.
		_ = json.Unmarshal(body, &answer) //nolint:errcheck // The status describes an answer that does not decode.

		message := answer.Message
		if runes := []rune(message); len(runes) > messageLimit {
			message = string(runes[:messageLimit]) + "…"
		}

		return &APIError{Message: message, Status: status}
	}
}

// signedOut marks a failure that signing in again fixes with [remote.ErrSignIn], so the Sources
// view shows the source's sign-in status as it does a server's: a sign-in SoundCloud no longer
// accepts, or a credential missing from the secrets store.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - error: err, wrapped with [remote.ErrSignIn] when signing in again fixes it.
func signedOut(err error) error {
	if err == nil || errors.Is(err, remote.ErrSignIn) {
		return err
	}

	if errors.Is(err, ErrSignedOut) || errors.Is(err, secrets.ErrNotFound) {
		return fmt.Errorf("%w: %w", remote.ErrSignIn, err)
	}

	return err
}

// streamFailure names the HLS reader's refusal of a stream: DRM, which gofi never plays, and any
// other encryption.
//
// Parameters:
//   - err: the failure to open the stream.
//
// Returns:
//   - error: err, wrapped with [ErrDRM] for a DRM key.
func streamFailure(err error) error {
	if errors.Is(err, hls.ErrDRM) {
		return fmt.Errorf("%w: %w", ErrDRM, err)
	}

	return err
}
