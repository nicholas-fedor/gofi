// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// signInError is an answer of SoundCloud's sign-in that gofi has no sentinel for.
type signInError struct {
	// Code is SoundCloud's error code, such as invalid_request, or "" when the answer named none.
	Code string
	// Status is the HTTP status, or 0 for an error the redirect brought back.
	Status int
}

// errorBody is an error answer of SoundCloud's token endpoint in SoundCloud's own format,
// {"code": 400, "message": "invalid_grant"}, beside OAuth's {"error": "invalid_grant"}.
type errorBody struct {
	// Message is the message, which is the OAuth error code in SoundCloud's own format.
	Message string `json:"message"`
}

// The OAuth error codes gofi tells apart.
const (
	// codeInvalidGrant is a code or a refresh token SoundCloud no longer accepts.
	codeInvalidGrant = "invalid_grant"
	// codeInvalidClient is an app SoundCloud does not know, or a wrong client secret.
	codeInvalidClient = "invalid_client"
	// codeUnauthorizedClient is an app SoundCloud does not let sign in this way.
	codeUnauthorizedClient = "unauthorized_client"
	// codeDenied is a sign-in the user refused.
	codeDenied = "access_denied"
)

var (
	// errCodeRefused is returned when SoundCloud does not take the sign-in's code, such as one
	// that expired or was already used, or a redirect address the app does not have.
	errCodeRefused = signin.Failure(
		"SoundCloud refused the sign-in: sign in again, with the redirect address registered in the app",
		signin.ErrCodeRefused,
	)
	// errInvalidClient is returned when SoundCloud does not accept the app: a mistyped client ID or
	// secret, or an app SoundCloud has not approved.
	errInvalidClient = signin.Failure(
		"SoundCloud refused the app: check the client ID and secret", signin.ErrInvalidClient,
	)
	// ErrRateLimited is returned for an answer of HTTP 429. SoundCloud sends it when the app has
	// made too many requests or played its 15,000 streams for the day.
	ErrRateLimited = signin.Failure(
		"SoundCloud is limiting this app's requests or plays for now: try again later", signin.ErrRateLimited,
	)
	// errDenied is returned when the user refused the sign-in on SoundCloud.
	errDenied = signin.Failure("the sign-in was refused on SoundCloud", signin.ErrDenied)
	// errState is returned for a redirect whose state is not the sign-in's, as one another site
	// sent would be.
	errState = signin.Failure("the address is not from this sign-in: its state does not match", signin.ErrOtherSignIn)
	// errNoCode is returned for a redirect without the sign-in's code.
	errNoCode = signin.Failure("the address holds no sign-in code", signin.ErrOtherSignIn)
	// errNotRedirect is returned for an address that is not the sign-in's redirect address.
	errNotRedirect = signin.Failure("the address is not the sign-in's redirect address", signin.ErrBadRedirect)
	// ErrSignedOut is returned when SoundCloud no longer accepts the account's refresh token,
	// such as one the user revoked, one already spent, or one of an app that was removed. Signing
	// in again fixes it.
	ErrSignedOut = errors.New("the SoundCloud account needs signing in again")
	// ErrBadResponse is returned for an answer gofi cannot read.
	ErrBadResponse = errors.New("the answer from SoundCloud is not one gofi reads")
	// errNotLoopback is returned for a listen address that is not on 127.0.0.1 or ::1.
	errNotLoopback = errors.New("the sign-in listens on a loopback address alone")
)

// Error describes the answer.
//
// Returns:
//   - string: SoundCloud's code, with the status.
func (e *signInError) Error() string {
	text := "SoundCloud's sign-in answered"

	if e.Status != 0 {
		text += fmt.Sprintf(" HTTP %d", e.Status)
	}

	if e.Code != "" {
		text += ": " + e.Code
	}

	return text
}

// tokenFailure turns the token endpoint's answer to a failed call into the error the callers
// check. It never quotes the answer beyond SoundCloud's code, since the answer may contain a
// token.
//
// Parameters:
//   - err: the call's failure, as [oauth2.Config] returns it for an answer.
//   - grant: the error invalid_grant becomes. That is an error matching [signin.ErrCodeRefused]
//     for a code, and [ErrSignedOut] for a refresh token.
//
// Returns:
//   - error: for an error answer, [ErrRateLimited], grant, an error matching
//     [signin.ErrInvalidClient], or an error naming SoundCloud's code and the HTTP status. For an
//     answer without an access token, [ErrBadResponse].
func tokenFailure(err, grant error) error {
	answer, ok := errors.AsType[*oauth2.RetrieveError](err)
	if !ok {
		// x/oauth2 describes an answer it cannot read in its own words, which may quote the
		// answer, so none of them is kept.
		return fmt.Errorf("%w: an answer without an access token", ErrBadResponse)
	}

	code := answer.ErrorCode
	if code == "" {
		var own errorBody

		// An answer that does not decode leaves the code empty, and the status says the rest.
		_ = json.Unmarshal(answer.Body, &own) //nolint:errcheck // The status describes an answer that does not decode.

		code = own.Message
	}

	status := answer.Response.StatusCode

	switch {
	case status == http.StatusTooManyRequests:
		return ErrRateLimited
	case code == codeInvalidGrant:
		return grant
	case code == codeInvalidClient, code == codeUnauthorizedClient:
		return errInvalidClient
	case status == http.StatusUnauthorized:
		return errInvalidClient
	default:
		if len(code) > maxCode {
			code = ""
		}

		return &signInError{Code: code, Status: status}
	}
}
