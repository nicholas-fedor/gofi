// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// oauthError is an answer of Google's OAuth endpoints that gofi has no sentinel for, such as
// admin_policy_enforced or org_internal.
type oauthError struct {
	// Code is Google's error code, or "" when the answer named none.
	Code string
	// Description is Google's description of the error, or "".
	Description string
	// Status is the HTTP status.
	Status int
}

// apiError is an answer of the YouTube Data API that gofi has no sentinel for.
type apiError struct {
	// Reason is the API's reason, such as backendError, or "".
	Reason string
	// Message is the API's message, or "".
	Message string
	// Status is the HTTP status.
	Status int
}

// reasonError is an error the YouTube Data API's answer gives for any of its reasons.
type reasonError struct {
	// err is the error.
	err error
	// reasons are the API's reasons that give it, such as quotaExceeded.
	reasons []string
}

// oauthBody is the part of an error answer of Google's OAuth endpoints that x/oauth2 does not
// read.
//
//nolint:tagliatelle // The field matches Google's OAuth answers.
type oauthBody struct {
	// ErrorCode is the error code of a device sign-in over its quota, rate_limit_exceeded, which
	// Google gives in place of error.
	ErrorCode string `json:"error_code"`
}

// The OAuth error codes gofi tells apart.
const (
	// codeDenied is a sign-in the user refused.
	codeDenied = "access_denied"
	// codeExpired is a device code that expired.
	codeExpired = "expired_token"
	// codeInvalidClient is a client Google does not know, or one of a type the device flow refuses.
	codeInvalidClient = "invalid_client"
	// codeInvalidGrant is a device code or a refresh token Google no longer accepts.
	codeInvalidGrant = "invalid_grant"
	// messageLimit is the most runes of Google's description that an error includes.
	messageLimit = 200
)

// DevicePage is Google's page where the user enters the code of a Google account's sign-in.
const DevicePage = "https://www.google.com/device"

var (
	// errInvalidClient is returned when Google does not accept the OAuth client. That is a mistyped
	// client ID or secret, or a client of another type that the device flow refuses, such as
	// Desktop app.
	errInvalidClient = signin.Failure(
		"the OAuth client was refused: check the client ID and secret, and that the client's type is "+
			"TVs and Limited Input devices", signin.ErrInvalidClient,
	)
	// errDenied is returned when the user refused the sign-in in the Google account.
	errDenied = signin.Failure("the sign-in was refused in the Google account", signin.ErrDenied)
	// errCodeExpired is returned when the device code expired, or was used, before the user
	// approved it, and matches [signin.ErrCodeExpired].
	errCodeExpired = signin.Failure("the Google code expired", signin.ErrCodeExpired)
	// errAPIDisabled is returned when the YouTube Data API v3 is not enabled in the project of
	// the OAuth client.
	errAPIDisabled = signin.Failure(
		"the YouTube Data API v3 is not enabled in the Google Cloud project", signin.ErrAPIDisabled,
	)
	// errQuota is returned when the project used up its YouTube Data API quota for the day.
	errQuota = signin.Failure("the Google Cloud project used up its YouTube Data API quota for today", signin.ErrQuota)
	// ErrSignedOut is returned when Google no longer accepts the account's sign-in, such as a
	// refresh token the user revoked, one unused for six months, or one of a client in the Testing
	// state.
	//
	// A token of the last lasts seven days, and signing in again fixes it.
	ErrSignedOut = errors.New("the Google account needs signing in again")
	// errNotFound is returned for a playlist the YouTube Data API does not have.
	errNotFound = cause.New("not found in the YouTube Data API", cause.NotFound)
	// errNoChannel is returned for a call about the account's own channel when the account has
	// no YouTube channel.
	errNoChannel = errors.New("the Google account has no YouTube channel")
	// errBadResponse is returned for an answer gofi cannot read.
	errBadResponse = errors.New("the answer from Google is not one gofi reads")
	// errUnauthorized is an access token the YouTube Data API refuses, which a new one fixes.
	errUnauthorized = errors.New("the access token was refused")
	// reasonErrors are the errors the API's reasons give, of which an answer gets that of the first
	// entry that matches one of its reasons. The entries are for:
	//   - a project without the API enabled.
	//   - a project over its quota.
	//   - a token without the scope.
	//   - an account without a channel.
	//   - a playlist the API does not have.
	reasonErrors = []reasonError{
		{reasons: []string{"accessNotConfigured", "SERVICE_DISABLED"}, err: errAPIDisabled},
		{reasons: []string{"quotaExceeded", "dailyLimitExceeded", "rateLimitExceeded"}, err: errQuota},
		{reasons: []string{"insufficientPermissions"}, err: ErrSignedOut},
		{reasons: []string{"channelNotFound"}, err: errNoChannel},
		{reasons: []string{"playlistNotFound"}, err: errNotFound},
	}
)

// Error describes the answer.
//
// Returns:
//   - string: Google's code and description, with the status.
func (e *oauthError) Error() string {
	return answered("Google's sign-in", e.Status, e.Code, e.Description)
}

// Error describes the answer.
//
// Returns:
//   - string: the API's reason and message, with the status.
func (e *apiError) Error() string {
	return answered("the YouTube Data API", e.Status, e.Reason, e.Message)
}

// Unwrap returns the status as a [cause.StatusError].
//
// Returns:
//   - error: the status.
func (e *apiError) Unwrap() error {
	return cause.Status(e.Status)
}

// oauthAnswer reads an error answer of an OAuth endpoint.
//
// Parameters:
//   - answer: the answer. Its body is never quoted beyond Google's code and description.
//
// Returns:
//   - *oauthError: the error. The callers turn its Code into a sentinel.
func oauthAnswer(answer *oauth2.RetrieveError) *oauthError {
	var own oauthBody

	// An answer that does not decode leaves the code empty, and the status says the rest.
	_ = json.Unmarshal(answer.Body, &own) //nolint:errcheck // The status describes an answer that does not decode.

	status := 0
	if answer.Response != nil {
		status = answer.Response.StatusCode
	}

	return &oauthError{
		Code: firstOf(answer.ErrorCode, own.ErrorCode), Description: cut(answer.ErrorDescription), Status: status,
	}
}

// oauthFailure turns the answer to a failed call of an OAuth endpoint into the error the callers
// check.
//
// Parameters:
//   - err: the call's failure.
//   - grant: what the error invalid_grant becomes. That is the failure for an expired code when a
//     device code is traded, and [ErrSignedOut] for a refresh token.
//
// Returns:
//   - error: a failure for a sign-in the user denied, a failure for an expired code, a refusal of
//     the OAuth client, the error passed in for invalid_grant, an error with Google's answer for
//     any other error answer, or a failure for an answer gofi cannot read.
func oauthFailure(err, grant error) error {
	answer, ok := errors.AsType[*oauth2.RetrieveError](err)
	if !ok {
		// x/oauth2 describes an answer it cannot read in its own words, which may quote the answer,
		// so none of them is kept.
		return errBadResponse
	}

	failure := oauthAnswer(answer)

	switch failure.Code {
	case codeDenied:
		return errDenied
	case codeExpired:
		return errCodeExpired
	case codeInvalidClient:
		return errInvalidClient
	case codeInvalidGrant:
		return grant
	default:
		return failure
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
//     scope, errors matching [signin.ErrAPIDisabled] or [signin.ErrQuota], errors for an account
//     without a channel and for a playlist the API does not have, or an error with the API's reason
//     and message for any other answer.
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

	if status == http.StatusUnauthorized {
		return errUnauthorized
	}

	for _, known := range reasonErrors {
		if slices.ContainsFunc(reasons, func(reason string) bool { return slices.Contains(known.reasons, reason) }) {
			return known.err
		}
	}

	reason := ""
	if len(reasons) > 0 {
		reason = reasons[0]
	}

	return &apiError{Reason: reason, Message: cut(answer.Error.Message), Status: status}
}

// answered describes an error answer by what answered with which HTTP status and then each detail
// it sent.
//
// Parameters:
//   - who: what answered, such as Google's sign-in.
//   - status: the HTTP status.
//   - details: the answer's code or reason and its description, each left out when "".
//
// Returns:
//   - string: the description.
func answered(who string, status int, details ...string) string {
	var text strings.Builder

	fmt.Fprintf(&text, "%s answered HTTP %d", who, status)

	for _, detail := range details {
		if detail != "" {
			text.WriteString(": " + detail)
		}
	}

	return text.String()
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
