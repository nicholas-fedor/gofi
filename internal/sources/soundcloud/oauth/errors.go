// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package oauth

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// SignInError is an answer of SoundCloud's sign-in that gofi has no sentinel for.
type SignInError struct {
	// Code is SoundCloud's error code, such as invalid_request, or "" when the answer named none.
	Code string
	// Status is the HTTP status, or 0 for an error the redirect brought back.
	Status int
}

// errorBody is an error answer of SoundCloud's token endpoint, which comes in two shapes: the
// OAuth one, {"error": "invalid_grant"}, and SoundCloud's own, {"code": 400, "message":
// "invalid_grant"}.
type errorBody struct {
	// Error is the OAuth error code.
	Error string `json:"error"`
	// Message is SoundCloud's message, which holds the code in its own shape.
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
	// ErrSignedOut is returned when SoundCloud no longer accepts the account's refresh token,
	// such as one the user revoked, one already spent, or one of an app that was removed. Signing
	// in again fixes it.
	ErrSignedOut = errors.New("the SoundCloud account needs signing in again")
	// ErrCodeRefused is returned when SoundCloud does not take the sign-in's code, such as one
	// that expired or was already used, or a redirect address the app does not have.
	ErrCodeRefused = errors.New(
		"SoundCloud refused the sign-in: sign in again, with the redirect address registered in the app",
	)
	// ErrInvalidClient is returned when SoundCloud does not accept the app: a mistyped client ID or
	// secret, or an app SoundCloud has not approved.
	ErrInvalidClient = errors.New("SoundCloud refused the app: check the client ID and secret")
	// ErrRateLimited is returned for an answer of HTTP 429, when the app has made too many
	// requests, or played its 15,000 streams for the day.
	ErrRateLimited = errors.New("SoundCloud is limiting this app's requests or plays for now: try again later")
	// ErrDenied is returned when the user refused the sign-in on SoundCloud.
	ErrDenied = errors.New("the sign-in was refused on SoundCloud")
	// ErrState is returned for a redirect whose state is not the sign-in's, as one another site
	// sent would be.
	ErrState = errors.New("the address is not from this sign-in: its state does not match")
	// ErrNoCode is returned for a redirect without the sign-in's code.
	ErrNoCode = errors.New("the address holds no sign-in code")
	// ErrNotRedirect is returned for an address that is not the sign-in's redirect address.
	ErrNotRedirect = errors.New("the address is not the sign-in's redirect address")
	// ErrBadResponse is returned for an answer gofi cannot read.
	ErrBadResponse = errors.New("the answer from SoundCloud is not one gofi reads")
	// ErrNotLoopback is returned for a listen address that is not on 127.0.0.1 or ::1.
	ErrNotLoopback = errors.New("the sign-in listens on a loopback address alone")
)

// Error describes the answer.
//
// Returns:
//   - string: SoundCloud's code, with the status.
func (e *SignInError) Error() string {
	text := "SoundCloud's sign-in answered"

	if e.Status != 0 {
		text += fmt.Sprintf(" HTTP %d", e.Status)
	}

	if e.Code != "" {
		text += ": " + e.Code
	}

	return text
}

// tokenFailure reads an error answer of the token endpoint.
//
// Parameters:
//   - status: the HTTP status.
//   - body: the answer, which is never quoted beyond SoundCloud's code.
//   - grant: the error invalid_grant becomes: [ErrCodeRefused] for a code, and [ErrSignedOut] for
//     a refresh token.
//
// Returns:
//   - error: [ErrRateLimited], grant, [ErrInvalidClient], or a [*SignInError].
func tokenFailure(status int, body []byte, grant error) error {
	var answer errorBody

	// An answer that does not decode leaves the code empty, and the status says the rest.
	_ = json.Unmarshal(body, &answer) //nolint:errcheck // The status describes an answer that does not decode.

	code := answer.Error
	if code == "" {
		code = answer.Message
	}

	switch {
	case status == http.StatusTooManyRequests:
		return ErrRateLimited
	case code == codeInvalidGrant:
		return grant
	case code == codeInvalidClient, code == codeUnauthorizedClient:
		return ErrInvalidClient
	case status == http.StatusUnauthorized:
		return ErrInvalidClient
	default:
		if len(code) > maxCode {
			code = ""
		}

		return &SignInError{Code: code, Status: status}
	}
}
