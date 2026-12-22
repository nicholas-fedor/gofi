// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// readCloser returns a body that reads text.
//
// Parameters:
//   - text: the text.
//
// Returns:
//   - io.ReadCloser: the body.
func readCloser(text string) io.ReadCloser {
	return io.NopCloser(strings.NewReader(text))
}

// TestTokenFailure covers reading the token endpoint's error answers:
//   - invalid_grant in either shape becomes the grant's error.
//   - an unknown app becomes errInvalidClient.
//   - HTTP 429 becomes ErrRateLimited.
//   - any other code becomes an error that names it, unless it is too long to repeat.
func TestTokenFailure(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// name names the case.
		name string
		// status is the HTTP status.
		status int
		// body is the answer.
		body string
		// err is the error expected.
		err error
	}{
		{name: "oauth grant", status: http.StatusBadRequest, body: `{"error":"invalid_grant"}`, err: ErrSignedOut},
		{
			name: "own grant", status: http.StatusBadRequest, body: `{"code":400,"message":"invalid_grant"}`,
			err: ErrSignedOut,
		},
		{
			name: "client", status: http.StatusUnauthorized, body: `{"code":401,"message":"invalid_client"}`,
			err: errInvalidClient,
		},
		{
			name: "unauthorized client", status: http.StatusBadRequest, body: `{"error":"unauthorized_client"}`,
			err: errInvalidClient,
		},
		{name: "401", status: http.StatusUnauthorized, body: `not json`, err: errInvalidClient},
		{name: "429", status: http.StatusTooManyRequests, body: `{"error":"invalid_grant"}`, err: ErrRateLimited},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := cannedClient(answering(tt.status, tt.body)).Refresh(t.Context(), secrets.New("r"))
			require.ErrorIs(t, err, tt.err)
		})
	}

	_, long := cannedClient(answering(http.StatusBadRequest, `{"error":"`+strings.Repeat("x", 100)+`"}`)).
		Refresh(t.Context(), secrets.New("r"))

	var signInErr *signInError

	require.ErrorAs(t, long, &signInErr)
	assert.Empty(t, signInErr.Code)
	assert.Equal(t, "renew the SoundCloud sign-in: SoundCloud's sign-in answered HTTP 400", long.Error())
}

// TestFailureCategories covers each failure of a SoundCloud sign-in matching the category the
// frontends word it by, wrapped or not, with its own message unchanged.
func TestFailureCategories(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err      error
		category error
		text     string
	}{
		{errCodeRefused, signin.ErrCodeRefused, "SoundCloud refused the sign-in: sign in again, with the redirect " +
			"address registered in the app"},
		{errInvalidClient, signin.ErrInvalidClient, "SoundCloud refused the app: check the client ID and secret"},
		{ErrRateLimited, signin.ErrRateLimited, "SoundCloud is limiting this app's requests or plays for now: try " +
			"again later"},
		{errDenied, signin.ErrDenied, "the sign-in was refused on SoundCloud"},
		{errState, signin.ErrOtherSignIn, "the address is not from this sign-in: its state does not match"},
		{errNoCode, signin.ErrOtherSignIn, "the address holds no sign-in code"},
		{errNotRedirect, signin.ErrBadRedirect, "the address is not the sign-in's redirect address"},
	}

	for _, tt := range tests {
		wrapped := fmt.Errorf("sign in: %w", tt.err)

		require.ErrorIs(t, wrapped, tt.category, tt.text)
		require.ErrorIs(t, wrapped, tt.err, tt.text)
		assert.Equal(t, tt.text, tt.err.Error())
	}
}
