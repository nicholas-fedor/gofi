// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfmtest

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testAccount is the account the fake knows.
var testAccount = Account{Key: "key", Secret: "secret", User: "nick", Session: "session"}

// post signs and posts a call to the fake through client.
//
// Parameters:
//   - t: the test.
//   - client: the client.
//   - fake: the fake.
//   - params: the call's parameters, without the signature or the format.
//
// Returns:
//   - string: the body.
func post(t *testing.T, client *http.Client, fake *Fake, params url.Values) string {
	t.Helper()

	params.Set("api_sig", Sign(params, testAccount.Secret))
	params.Set("format", "json")

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, fake.URL(), strings.NewReader(params.Encode()))
	require.NoError(t, err)

	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	require.NoError(t, err)

	defer func() { _ = resp.Body.Close() }()

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	return string(body)
}

// TestFake covers the fake's answers to calls it refuses, over the network and in memory alike:
//   - a get.
//   - an unknown method.
//   - a session for a token not allowed.
//   - a scrobble without its timestamp.
//   - a wrong session key.
func TestFake(t *testing.T) {
	t.Parallel()

	fake := New(t, testAccount)

	resp, err := http.Get(fake.URL()) //nolint:noctx // A bare get is what the test refuses.
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Equal(t, http.StatusForbidden, resp.StatusCode)

	for _, client := range []*http.Client{http.DefaultClient, fake.Client()} {
		assert.Contains(t, post(t, client, fake, url.Values{"api_key": {"key"}, "method": {"user.getInfo"}}),
			`"error":6`)
		assert.Contains(t, post(t, client, fake, url.Values{
			"api_key": {"key"}, "method": {"auth.getSession"}, "token": {"none"},
		}), `"error":14`)
		assert.Contains(t, post(t, client, fake, url.Values{
			"api_key": {"key"}, "method": {"track.scrobble"}, "sk": {"session"}, "artist[0]": {"A"}, "track[0]": {"T"},
		}), `"error":6`)
		assert.Contains(t, post(t, client, fake, url.Values{
			"api_key": {"key"}, "method": {"track.scrobble"}, "sk": {"wrong"},
		}), `"error":9`)
	}

	assert.Empty(t, fake.Scrobbles())
	assert.Empty(t, fake.Batches())
}

// TestFakeAllowAll covers a fake that allows every request token, one handed out before and one
// handed out after. A sign-in that answers every question at once then finishes.
func TestFakeAllowAll(t *testing.T) {
	t.Parallel()

	fake := New(t, testAccount)
	client := fake.Client()

	body := post(t, client, fake, url.Values{"api_key": {"key"}, "method": {"auth.getToken"}})
	assert.JSONEq(t, `{"token":"token-1"}`, body)

	fake.AllowAll()

	body = post(t, client, fake, url.Values{"api_key": {"key"}, "method": {"auth.getToken"}})
	assert.JSONEq(t, `{"token":"token-2"}`, body)

	for _, token := range []string{"token-1", "token-2"} {
		body = post(t, client, fake, url.Values{"api_key": {"key"}, "method": {"auth.getSession"}, "token": {token}})
		assert.JSONEq(t, `{"session":{"name":"nick","key":"session","subscriber":0}}`, body, token)
	}
}

// TestFakeFlow covers what the fake does for calls it takes:
//   - a sign-in once the user allows the token, which the fake counts.
//   - now playing.
//   - a failure on demand.
//   - scrobbles one at a time and in a batch, with the ignored codes it is given.
//   - the refusals of a wrong key and a wrong signature.
func TestFakeFlow(t *testing.T) {
	t.Parallel()

	fake := New(t, testAccount)
	client := fake.Client()

	body := post(t, client, fake, url.Values{"api_key": {"key"}, "method": {"auth.getToken"}})
	assert.JSONEq(t, `{"token":"token-1"}`, body)

	fake.Allow()
	assert.Zero(t, fake.Sessions(), "allowing the token hands out no session yet")

	body = post(t, client, fake, url.Values{"api_key": {"key"}, "method": {"auth.getSession"}, "token": {"token-1"}})
	assert.JSONEq(t, `{"session":{"name":"nick","key":"session","subscriber":0}}`, body)
	assert.Equal(t, 1, fake.Sessions())

	body = post(t, client, fake, url.Values{
		"api_key": {"key"}, "method": {"track.updateNowPlaying"}, "sk": {"session"}, "artist": {"A"},
		"track": {"T"}, "duration": {"60"},
	})
	assert.Contains(t, body, "nowplaying")

	fake.Fail(11)
	assert.Contains(t, post(t, client, fake, url.Values{
		"api_key": {"key"}, "method": {"track.updateNowPlaying"}, "sk": {"session"}, "artist": {"A"}, "track": {"T"},
	}), `"error":11`)

	body = post(t, client, fake, url.Values{
		"api_key": {"key"}, "method": {"track.scrobble"}, "sk": {"session"}, "artist[0]": {"A"}, "track[0]": {"T"},
		"timestamp[0]": {"5"},
	})
	assert.Contains(t, body, `"scrobble":{"ignoredMessage"`, "one scrobble comes back as an object")

	fake.Ignore(3)

	body = post(t, client, fake, url.Values{
		"api_key": {"key"}, "method": {"track.scrobble"}, "sk": {"session"}, "artist[0]": {"A"}, "track[0]": {"T"},
		"timestamp[0]": {"6"}, "artist[1]": {"B"}, "track[1]": {"U"}, "timestamp[1]": {"7"}, "album[1]": {"L"},
	})
	assert.Contains(t, body, `"scrobble":[`, "several come back as a list")
	assert.Contains(t, body, `"code":"3"`)

	assert.Equal(t, []Scrobble{{Artist: "A", Track: "T", Album: "", Timestamp: "", Duration: "60"}}, fake.Playing())
	assert.Equal(t, []Scrobble{
		{Artist: "A", Track: "T", Album: "", Timestamp: "5", Duration: ""},
		{Artist: "B", Track: "U", Album: "L", Timestamp: "7", Duration: ""},
	}, fake.Scrobbles())
	assert.Equal(t, []int{1, 2}, fake.Batches())

	assert.Contains(t, post(t, client, fake, url.Values{"api_key": {"wrong"}, "method": {"auth.getToken"}}),
		`"error":10`)

	unsigned := url.Values{"api_key": {"key"}, "method": {"auth.getToken"}, "api_sig": {"0"}, "format": {"json"}}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, fake.URL(), strings.NewReader(unsigned.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	require.NoError(t, err)

	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
	assert.Contains(t, string(raw), `"error":13`)
}
