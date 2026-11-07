// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/signin"
)

// TestOAuthFailure covers how each OAuth error code reads: the ones the sign-in tells apart,
// invalid_grant by the endpoint that gave it, and the rest as an [*OAuthError] with Google's
// code and description.
func TestOAuthFailure(t *testing.T) {
	t.Parallel()

	// cases lists each answer, the error invalid_grant becomes, and the error it gives.
	cases := []struct {
		name  string
		body  string
		grant error
		want  error
	}{
		{name: "pending", body: `{"error":"authorization_pending"}`, want: errPending},
		{name: "slow down", body: `{"error":"slow_down"}`, want: errSlowDown},
		{name: "denied", body: `{"error":"access_denied"}`, want: ErrDenied},
		{name: "expired", body: `{"error":"expired_token"}`, want: ErrCodeExpired},
		{
			name: "client", body: `{"error":"invalid_client","error_description":"Invalid client type."}`,
			want: ErrInvalidClient,
		},
		{name: "grant at refresh", body: `{"error":"invalid_grant"}`, grant: ErrSignedOut, want: ErrSignedOut},
		{name: "grant at check", body: `{"error":"invalid_grant"}`, grant: ErrCodeExpired, want: ErrCodeExpired},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.ErrorIs(t, oauthFailure(oauthAnswer(http.StatusBadRequest, []byte(tc.body)), tc.grant), tc.want)
		})
	}

	other := oauthFailure(oauthAnswer(http.StatusForbidden,
		[]byte(`{"error":"org_internal","error_description":"Only for the organization."}`)), ErrSignedOut)

	answer, ok := errors.AsType[*OAuthError](other)
	require.True(t, ok)
	assert.Equal(t, "Google's sign-in answered HTTP 403: org_internal: Only for the organization.", answer.Error())

	quota := oauthAnswer(http.StatusForbidden, []byte(`{"error_code":"rate_limit_exceeded"}`))
	assert.Equal(t, "rate_limit_exceeded", quota.Code)

	garbled := oauthAnswer(http.StatusBadGateway, []byte("<html>"))
	assert.Equal(t, "Google's sign-in answered HTTP 502", garbled.Error())
	assert.Equal(t, errPending, oauthFailure(errPending, ErrSignedOut), "other errors pass as they are")
}

// TestAPIAnswer covers how each Data API failure reads: a refused token, a project without the
// API, one over its quota, a token without the scope, a missing playlist, and any other answer
// as an [*APIError].
func TestAPIAnswer(t *testing.T) {
	t.Parallel()

	reason := func(name string) []byte {
		return []byte(`{"error":{"code":403,"message":"m","errors":[{"reason":"` + name + `"}]}}`)
	}

	assert.Equal(t, errUnauthorized, apiAnswer(http.StatusUnauthorized, nil))
	assert.Equal(t, ErrAPIDisabled, apiAnswer(http.StatusForbidden, reason("accessNotConfigured")))
	assert.Equal(t, ErrAPIDisabled, apiAnswer(http.StatusForbidden,
		[]byte(`{"error":{"code":403,"details":[{"reason":"SERVICE_DISABLED"}]}}`)))
	assert.Equal(t, ErrQuota, apiAnswer(http.StatusForbidden, reason("dailyLimitExceeded")))
	assert.Equal(t, ErrSignedOut, apiAnswer(http.StatusForbidden, reason("insufficientPermissions")))
	assert.Equal(t, ErrNotFound, apiAnswer(http.StatusNotFound, reason("playlistNotFound")))

	other := apiAnswer(http.StatusInternalServerError, reason("backendError"))
	assert.Equal(t, "the YouTube Data API answered HTTP 500: backendError: m", other.Error())

	bare := apiAnswer(http.StatusBadGateway, []byte("<html>"))
	assert.Equal(t, "the YouTube Data API answered HTTP 502", bare.Error())
}

// TestCut covers a long message from Google, cut to its first 200 runes.
func TestCut(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "short", cut("short"))
	assert.Equal(t, strings.Repeat("é", messageLimit)+"…", cut(strings.Repeat("é", messageLimit+5)))
}

// TestCodeExpiredCategory covers each failure of a Google sign-in falling in the category the
// frontends word it by, wrapped or not, with the message it has always had.
func TestCodeExpiredCategory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err      error
		category error
		text     string
	}{
		{ErrCodeExpired, signin.ErrCodeExpired, "the Google code expired"},
		{ErrDenied, signin.ErrDenied, "the sign-in was refused in the Google account"},
		{ErrInvalidClient, signin.ErrInvalidClient, "the OAuth client was refused: check the client ID and secret, " +
			"and that the client's type is TVs and Limited Input devices"},
		{ErrAPIDisabled, signin.ErrAPIDisabled, "the YouTube Data API v3 is not enabled in the Google Cloud project"},
		{ErrQuota, signin.ErrQuota, "the Google Cloud project used up its YouTube Data API quota for today"},
	}

	for _, tt := range tests {
		wrapped := fmt.Errorf("sign in: %w", tt.err)

		require.ErrorIs(t, wrapped, tt.category, tt.text)
		require.ErrorIs(t, wrapped, tt.err, tt.text)
		assert.Equal(t, tt.text, tt.err.Error())
	}
}
