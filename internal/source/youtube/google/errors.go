// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// OAuthError is an answer of Google's OAuth endpoints that gofi has no sentinel for, such as
// admin_policy_enforced or org_internal.
type OAuthError struct {
	// Code is Google's error code, or "" when the answer named none.
	Code string
	// Description is Google's description of the error, or "".
	Description string
	// Status is the HTTP status.
	Status int
}

// APIError is an answer of the YouTube Data API that gofi has no sentinel for.
type APIError struct {
	// Reason is the API's reason, such as backendError, or "".
	Reason string
	// Message is the API's message, or "".
	Message string
	// Status is the HTTP status.
	Status int
}

// oauthBody is an error answer of Google's OAuth endpoints.
//
//nolint:tagliatelle // The fields match Google's OAuth answers.
type oauthBody struct {
	// Error is the error code, such as authorization_pending.
	Error string `json:"error"`
	// ErrorCode is the error code of a device sign-in over its quota, rate_limit_exceeded.
	ErrorCode string `json:"error_code"`
	// Description describes the error.
	Description string `json:"error_description"`
}

// The OAuth error codes gofi tells apart.
const (
	// codePending is a device sign-in the user has not approved yet.
	codePending = "authorization_pending"
	// codeSlowDown asks a device sign-in to check less often.
	codeSlowDown = "slow_down"
	// codeDenied is a sign-in the user refused.
	codeDenied = "access_denied"
	// codeExpired is a device code that expired.
	codeExpired = "expired_token"
	// codeInvalidClient is a client Google does not know, or one of a type the device flow refuses.
	codeInvalidClient = "invalid_client"
	// codeInvalidGrant is a device code or a refresh token Google no longer accepts.
	codeInvalidGrant = "invalid_grant"
	// messageLimit is the most runes of Google's description an error carries.
	messageLimit = 200
)

// DevicePage is Google's page where the user enters the code of a Google account's sign-in.
const DevicePage = "https://www.google.com/device"

var (
	// ErrInvalidClient is returned when Google does not accept the OAuth client. That is a
	// mistyped client ID or secret, or a client of another type that the device flow refuses,
	// such as Desktop app.
	ErrInvalidClient = signin.Failure(
		"the OAuth client was refused: check the client ID and secret, and that the client's type is "+
			"TVs and Limited Input devices", signin.ErrInvalidClient,
	)
	// ErrDenied is returned when the user refused the sign-in in the Google account.
	ErrDenied = signin.Failure("the sign-in was refused in the Google account", signin.ErrDenied)
	// ErrCodeExpired is returned when the device code expired, or was used, before the user
	// approved it. It matches [signin.ErrCodeExpired].
	ErrCodeExpired = signin.Failure("the Google code expired", signin.ErrCodeExpired)
	// ErrAPIDisabled is returned when the YouTube Data API v3 is not enabled in the project of
	// the OAuth client.
	ErrAPIDisabled = signin.Failure(
		"the YouTube Data API v3 is not enabled in the Google Cloud project", signin.ErrAPIDisabled,
	)
	// ErrQuota is returned when the project used up its YouTube Data API quota for the day.
	ErrQuota = signin.Failure("the Google Cloud project used up its YouTube Data API quota for today", signin.ErrQuota)
	// ErrSignedOut is returned when Google no longer accepts the account's sign-in, such as a
	// refresh token the user revoked, one unused for six months, or one of a client in the
	// Testing state, which lasts seven days. Signing in again fixes it.
	ErrSignedOut = errors.New("the Google account needs signing in again")
	// ErrNotFound is returned for a playlist the YouTube Data API does not have.
	ErrNotFound = errors.New("not found in the YouTube Data API")
	// ErrBadResponse is returned for an answer gofi cannot read.
	ErrBadResponse = errors.New("the answer from Google is not one gofi reads")
	// errPending is a device sign-in the user has not approved yet.
	errPending = errors.New("waiting for approval")
	// errSlowDown is a device sign-in Google asks to check less often.
	errSlowDown = errors.New("checking too often")
	// errUnauthorized is an access token the YouTube Data API refuses, which a new one fixes.
	errUnauthorized = errors.New("the access token was refused")
	// quotaReasons are the reasons of an API answer over the project's quota.
	quotaReasons = []string{"quotaExceeded", "dailyLimitExceeded", "rateLimitExceeded"}
	// disabledReasons are the reasons of an API answer from a project without the API enabled.
	disabledReasons = []string{"accessNotConfigured", "SERVICE_DISABLED"}
)

// Error describes the answer.
//
// Returns:
//   - string: Google's code and description, with the status.
func (e *OAuthError) Error() string {
	text := fmt.Sprintf("Google's sign-in answered HTTP %d", e.Status)

	if e.Code != "" {
		text += ": " + e.Code
	}

	if e.Description != "" {
		text += ": " + e.Description
	}

	return text
}

// Error describes the answer.
//
// Returns:
//   - string: the API's reason and message, with the status.
func (e *APIError) Error() string {
	text := fmt.Sprintf("the YouTube Data API answered HTTP %d", e.Status)

	if e.Reason != "" {
		text += ": " + e.Reason
	}

	if e.Message != "" {
		text += ": " + e.Message
	}

	return text
}

// oauthAnswer reads an error answer of an OAuth endpoint.
//
// Parameters:
//   - status: the HTTP status.
//   - body: the answer, which is never quoted beyond Google's code and description.
//
// Returns:
//   - *OAuthError: the error, whose Code the callers turn into a sentinel.
func oauthAnswer(status int, body []byte) *OAuthError {
	var answer oauthBody

	// An answer that does not decode leaves the code empty, and the status says the rest.
	_ = json.Unmarshal(body, &answer) //nolint:errcheck // The status describes an answer that does not decode.

	return &OAuthError{
		Code: firstOf(answer.Error, answer.ErrorCode), Description: cut(answer.Description), Status: status,
	}
}

// oauthFailure turns an OAuth error answer into the error the callers check.
//
// Parameters:
//   - err: the failure of a call to an OAuth endpoint.
//   - grant: the error invalid_grant becomes: [ErrCodeExpired] for a device code, and
//     [ErrSignedOut] for a refresh token.
//
// Returns:
//   - error: a sign-in still waiting for approval, a request to check less often,
//     [ErrDenied], [ErrCodeExpired], [ErrInvalidClient],
//     grant, or err as it is.
func oauthFailure(err, grant error) error {
	answer, ok := errors.AsType[*OAuthError](err)
	if !ok {
		return err
	}

	switch answer.Code {
	case codePending:
		return errPending
	case codeSlowDown:
		return errSlowDown
	case codeDenied:
		return ErrDenied
	case codeExpired:
		return ErrCodeExpired
	case codeInvalidClient:
		return ErrInvalidClient
	case codeInvalidGrant:
		return grant
	default:
		return err
	}
}

// apiAnswer reads an error answer of the YouTube Data API.
//
// Parameters:
//   - status: the HTTP status.
//   - body: the answer.
//
// Returns:
//   - error: a refusal a new access token fixes, for 401, [ErrSignedOut] for a token without the
//     scope, [ErrAPIDisabled], [ErrQuota], [ErrNotFound] for 404, or a
//     [*APIError].
func apiAnswer(status int, body []byte) error {
	var answer apiBody

	// An answer that does not decode gives no reason, and the status says the rest.
	_ = json.Unmarshal(body, &answer) //nolint:errcheck // The status describes an answer that does not decode.

	reasons := make([]string, 0, len(answer.Error.Errors)+len(answer.Error.Details))

	for _, item := range answer.Error.Errors {
		reasons = append(reasons, item.Reason)
	}

	for _, item := range answer.Error.Details {
		reasons = append(reasons, item.Reason)
	}

	has := func(list []string) bool {
		return slices.ContainsFunc(reasons, func(reason string) bool { return slices.Contains(list, reason) })
	}

	switch {
	case status == http.StatusUnauthorized:
		return errUnauthorized
	case has(disabledReasons):
		return ErrAPIDisabled
	case has(quotaReasons):
		return ErrQuota
	case slices.Contains(reasons, "insufficientPermissions"):
		return ErrSignedOut
	case status == http.StatusNotFound:
		return ErrNotFound
	default:
		reason := ""
		if len(reasons) > 0 {
			reason = reasons[0]
		}

		return &APIError{Reason: reason, Message: cut(answer.Error.Message), Status: status}
	}
}

// firstOf returns the first text that is not empty.
//
// Parameters:
//   - texts: the candidates, in order.
//
// Returns:
//   - string: the first that is not "", or "".
func firstOf(texts ...string) string {
	for _, text := range texts {
		if text != "" {
			return text
		}
	}

	return ""
}

// cut caps a message from Google at 200 runes.
//
// Parameters:
//   - text: the message.
//
// Returns:
//   - string: the message, cut with an ellipsis when it is longer.
func cut(text string) string {
	if runes := []rune(text); len(runes) > messageLimit {
		return string(runes[:messageLimit]) + "…"
	}

	return text
}
