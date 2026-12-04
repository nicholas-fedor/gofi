// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package soundcloud

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/auth"
	hlsplaylist "github.com/nicholas-fedor/gofi/internal/stream/hls/playlist"
)

// apiError is an answer of SoundCloud's API that gofi has no sentinel for.
type apiError struct {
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
	// errPreviewOnly is returned for a track SoundCloud serves to the account as a 30-second
	// preview alone, which gofi does not play.
	errPreviewOnly = errors.New("preview only: SoundCloud serves this account a 30-second preview of the track alone")
	// errUnavailable is returned for a track SoundCloud does not stream to the account.
	errUnavailable = errors.New("unavailable: SoundCloud does not stream the track to this account")
	// errDRM is returned for a track whose stream is protected by DRM, which gofi never plays.
	errDRM = errors.New("SoundCloud streams the track with DRM, which gofi does not play")
	// errBadRef is returned for a ref that is not a SoundCloud track or playlist.
	errBadRef = errors.New("not a SoundCloud track or playlist")
	// errNotFound is returned for a track or playlist SoundCloud does not have.
	errNotFound = errors.New("not found on SoundCloud")
	// errForeignLink is returned for a link SoundCloud's answer names off its API's host, which
	// the account's token never goes to.
	errForeignLink = errors.New("SoundCloud's answer links off its API")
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
func (e *apiError) Error() string {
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
//   - error: a refused access token for 401, a refused request for 403, a not-found error for
//     404, [auth.ErrRateLimited] for 429, or an error that carries any other status and
//     SoundCloud's message.
func apiAnswer(status int, body []byte) error {
	switch status {
	case http.StatusUnauthorized:
		return errUnauthorized
	case http.StatusForbidden:
		return errForbidden
	case http.StatusNotFound:
		return errNotFound
	case http.StatusTooManyRequests:
		return auth.ErrRateLimited
	default:
		var answer apiBody

		// An answer that does not decode gives no message, and the status says the rest.
		_ = json.Unmarshal(body, &answer) //nolint:errcheck // The status describes an answer that does not decode.

		message := answer.Message
		if runes := []rune(message); len(runes) > messageLimit {
			message = string(runes[:messageLimit]) + "…"
		}

		return &apiError{Message: message, Status: status}
	}
}

// signedOut marks a failure that signing in again fixes with [source.ErrSignIn]. Such a failure
// is a sign-in SoundCloud no longer accepts, or a credential missing from the secrets store. The
// Sources view then shows the source's sign-in status as it does a server's.
//
// Parameters:
//   - err: the failure, or nil.
//
// Returns:
//   - error: err, wrapped with [source.ErrSignIn] when signing in again fixes it.
func signedOut(err error) error {
	if err == nil || errors.Is(err, source.ErrSignIn) {
		return err
	}

	if errors.Is(err, auth.ErrSignedOut) || errors.Is(err, secrets.ErrNotFound) {
		return fmt.Errorf("%w: %w", source.ErrSignIn, err)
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
//   - error: err, wrapped with an error that names DRM for a DRM key.
func streamFailure(err error) error {
	if errors.Is(err, hlsplaylist.ErrDRM) {
		return fmt.Errorf("%w: %w", errDRM, err)
	}

	return err
}
