// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package auth

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
)

// readCloser returns a body that reads text.
func readCloser(text string) io.ReadCloser {
	return io.NopCloser(strings.NewReader(text))
}

// TestTokenFailure covers reading the token endpoint's error answers:
//   - invalid_grant in either shape becomes the grant's error.
//   - an unknown app becomes ErrInvalidClient.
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
			err: soundcloudkind.ErrInvalidClient,
		},
		{
			name: "unauthorized client", status: http.StatusBadRequest, body: `{"error":"unauthorized_client"}`,
			err: soundcloudkind.ErrInvalidClient,
		},
		{name: "401", status: http.StatusUnauthorized, body: `not json`, err: soundcloudkind.ErrInvalidClient},
		{name: "429", status: http.StatusTooManyRequests, body: `{"error":"invalid_grant"}`, err: soundcloudkind.ErrRateLimited},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			require.ErrorIs(t, tokenFailure(tt.status, []byte(tt.body), ErrSignedOut), tt.err)
		})
	}

	long := tokenFailure(http.StatusBadRequest, []byte(`{"error":"`+strings.Repeat("x", 100)+`"}`), ErrSignedOut)

	var signInErr *SignInError

	require.ErrorAs(t, long, &signInErr)
	assert.Empty(t, signInErr.Code)
	assert.Equal(t, "SoundCloud's sign-in answered HTTP 400", long.Error())
}
