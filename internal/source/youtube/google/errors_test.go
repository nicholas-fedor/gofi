// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/oauth2"

	"github.com/nicholas-fedor/gofi/e2e/fake/googletest"
	"github.com/nicholas-fedor/gofi/internal/cause"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// TestOAuthFailure covers how each OAuth error code reads. The sign-in tells some codes apart, and
// invalid_grant by the endpoint that gave it. The rest read as an error with Google's code and
// description.
//
// An answer x/oauth2 cannot read is one gofi cannot read either. The codes of a sign-in still
// waiting, authorization_pending and slow_down, are x/oauth2's to read, and TestDeviceFlow covers
// them.
func TestOAuthFailure(t *testing.T) {
	t.Parallel()

	// cases lists each answer, the error invalid_grant becomes, and the error it gives.
	cases := []struct {
		name  string
		body  string
		grant error
		want  error
	}{
		{name: "denied", body: `{"error":"access_denied"}`, want: errDenied},
		{name: "expired", body: `{"error":"expired_token"}`, want: errCodeExpired},
		{
			name: "client", body: `{"error":"invalid_client","error_description":"Invalid client type."}`,
			want: errInvalidClient,
		},
		{name: "grant at refresh", body: `{"error":"invalid_grant"}`, grant: ErrSignedOut, want: ErrSignedOut},
		{name: "grant at check", body: `{"error":"invalid_grant"}`, grant: errCodeExpired, want: errCodeExpired},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			require.ErrorIs(t, oauthFailure(retrieved(http.StatusBadRequest, tc.body), tc.grant), tc.want)
		})
	}

	other := oauthFailure(retrieved(http.StatusForbidden,
		`{"error":"org_internal","error_description":"Only for the organization."}`), ErrSignedOut)

	answer, ok := errors.AsType[*oauthError](other)
	require.True(t, ok)
	assert.Equal(t, "Google's sign-in answered HTTP 403: org_internal: Only for the organization.", answer.Error())

	quota := oauthAnswer(retrieved(http.StatusForbidden, `{"error_code":"rate_limit_exceeded"}`))
	assert.Equal(t, "rate_limit_exceeded", quota.Code)

	garbled := oauthAnswer(retrieved(http.StatusBadGateway, "<html>"))
	assert.Equal(t, "Google's sign-in answered HTTP 502", garbled.Error())

	unread := oauthFailure(errors.New("oauth2: server response missing access_token "+googletest.AccessPrefix),
		ErrSignedOut)
	assert.Equal(t, errBadResponse, unread, "x/oauth2's own words are never kept")
}

// retrieved returns an error answer as x/oauth2 reads it, with the code and description of RFC 6749
// section 5.2 taken from body when it holds them.
//
// Parameters:
//   - status: the HTTP status.
//   - body: the answer.
//
// Returns:
//   - *oauth2.RetrieveError: the answer.
func retrieved(status int, body string) *oauth2.RetrieveError {
	var fields struct {
		Error       string `json:"error"`
		Description string `json:"error_description"` //nolint:tagliatelle // RFC 6749 names it.
	}

	_ = json.Unmarshal([]byte(body), &fields)

	return &oauth2.RetrieveError{
		Response: &http.Response{StatusCode: status}, Body: []byte(body), ErrorCode: fields.Error,
		ErrorDescription: fields.Description, ErrorURI: "",
	}
}

// TestAPIAnswer covers how each Data API failure reads:
//   - a refused token.
//   - a project without the API, or one over its quota.
//   - a token without the scope.
//   - a missing playlist.
//   - any other answer, as an error with the API's reason and message, and the kind of its status.
func TestAPIAnswer(t *testing.T) {
	t.Parallel()

	reason := func(name string) []byte {
		return []byte(`{"error":{"code":403,"message":"m","errors":[{"reason":"` + name + `"}]}}`)
	}

	assert.Equal(t, errUnauthorized, apiAnswer(http.StatusUnauthorized, nil))
	assert.Equal(t, errAPIDisabled, apiAnswer(http.StatusForbidden, reason("accessNotConfigured")))
	assert.Equal(t, errAPIDisabled, apiAnswer(http.StatusForbidden,
		[]byte(`{"error":{"code":403,"details":[{"reason":"SERVICE_DISABLED"}]}}`)))
	assert.Equal(t, errQuota, apiAnswer(http.StatusForbidden, reason("dailyLimitExceeded")))
	assert.Equal(t, ErrSignedOut, apiAnswer(http.StatusForbidden, reason("insufficientPermissions")))
	assert.Equal(t, errNotFound, apiAnswer(http.StatusNotFound, reason("playlistNotFound")))
	assert.Equal(t, cause.NotFound, cause.Of(errNotFound))
	assert.Equal(t, errNoChannel, apiAnswer(http.StatusNotFound, reason("channelNotFound")))

	unknown := apiAnswer(http.StatusNotFound, reason("videoNotFound"))
	assert.Equal(t, "the YouTube Data API answered HTTP 404: videoNotFound: m", unknown.Error())

	other := apiAnswer(http.StatusInternalServerError, reason("backendError"))
	assert.Equal(t, "the YouTube Data API answered HTTP 500: backendError: m", other.Error())

	refused := apiAnswer(http.StatusForbidden, reason("playlistItemsNotAccessible"))
	assert.Equal(t, cause.Forbidden, cause.Of(refused))

	bare := apiAnswer(http.StatusBadGateway, []byte("<html>"))
	assert.Equal(t, "the YouTube Data API answered HTTP 502", bare.Error())
}

// TestCut covers a long message from Google, cut to its first 200 runes.
func TestCut(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "short", cut("short"))
	assert.Equal(t, strings.Repeat("é", messageLimit)+"…", cut(strings.Repeat("é", messageLimit+5)))
}

// TestCodeExpiredCategory covers each failure of a Google sign-in. Wrapped or not, it matches
// the category the frontends word it by, and its message reads as the case lists it.
func TestCodeExpiredCategory(t *testing.T) {
	t.Parallel()

	tests := []struct {
		err      error
		category error
		text     string
	}{
		{errCodeExpired, signin.ErrCodeExpired, "the Google code expired"},
		{errDenied, signin.ErrDenied, "the sign-in was refused in the Google account"},
		{errInvalidClient, signin.ErrInvalidClient, "the OAuth client was refused: check the client ID and secret, " +
			"and that the client's type is TVs and Limited Input devices"},
		{errAPIDisabled, signin.ErrAPIDisabled, "the YouTube Data API v3 is not enabled in the Google Cloud project"},
		{errQuota, signin.ErrQuota, "the Google Cloud project used up its YouTube Data API quota for today"},
	}

	for _, tt := range tests {
		wrapped := fmt.Errorf("sign in: %w", tt.err)

		require.ErrorIs(t, wrapped, tt.category, tt.text)
		require.ErrorIs(t, wrapped, tt.err, tt.text)
		assert.Equal(t, tt.text, tt.err.Error())
	}
}
