// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cause

import (
	"net/http"
	"strconv"
)

// StatusError is an HTTP request a service answered with an error status.
type StatusError struct {
	// Code is the HTTP status, such as 503.
	Code int
}

// Status returns the failure of an HTTP request a service answered with an error status.
//
// Parameters:
//   - code: the HTTP status, such as 503.
//
// Returns:
//   - error: a *StatusError, which [Of] reports by its status.
func Status(code int) error {
	return &StatusError{Code: code}
}

// Error returns the status, as in HTTP 503.
//
// Returns:
//   - string: the message.
func (e *StatusError) Error() string {
	return "HTTP " + strconv.Itoa(e.Code)
}

// kind returns what an error status says went wrong.
//
// It is [SignIn] for 401, [Forbidden] for 403, [NotFound] for 404 and 410, [RateLimited] for 429,
// and [ServerError] for 500 and up.
//
// Returns:
//   - Kind: what went wrong, or [Unknown] for any other status.
func (e *StatusError) kind() Kind {
	switch {
	case e.Code == http.StatusUnauthorized:
		return SignIn
	case e.Code == http.StatusForbidden:
		return Forbidden
	case e.Code == http.StatusNotFound, e.Code == http.StatusGone:
		return NotFound
	case e.Code == http.StatusTooManyRequests:
		return RateLimited
	case e.Code >= http.StatusInternalServerError:
		return ServerError
	default:
		return Unknown
	}
}
