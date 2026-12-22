// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// testAccount is the API account and user the fake knows.
var testAccount = lastfmtest.Account{
	Key: "api-key-0123", Secret: "shared-secret-4567", User: "nick", Session: "session-key-89ab",
}

// newTestClient starts a fake and returns a client of it with the account's key and secret.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *apiClient: the client.
//   - *lastfmtest.Fake: the fake.
func newTestClient(t *testing.T) (*apiClient, *lastfmtest.Fake) {
	t.Helper()

	fake := lastfmtest.New(t, testAccount)

	client, err := newAPIClient(fake.URL(), secrets.New(testAccount.Key), secrets.New(testAccount.Secret),
		httpx.NewClient())
	require.NoError(t, err)

	return client, fake
}

// TestNew covers the addresses a client takes and refuses.
func TestNew(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"ftp://last.fm", "ws.audioscrobbler.com", "https://", ":bad"} {
		_, err := newAPIClient(address, secrets.Secret{}, secrets.Secret{}, httpx.NewClient())
		require.ErrorIs(t, err, errBadURL, address)
	}

	_, err := newAPIClient(DefaultURL, secrets.Secret{}, secrets.Secret{}, httpx.NewClient())
	require.NoError(t, err)
}

// TestSign covers the signature on Last.fm's own example, of the parameters sorted by name, each
// name followed by its value, and the secret last. The format parameter is left out. Names sort
// byte by byte, so artist[10] comes before artist[2].
func TestSign(t *testing.T) {
	t.Parallel()

	client := &apiClient{http: nil, base: nil, key: secrets.Secret{}, secret: secrets.New("mysecret")}
	params := url.Values{
		"api_key": {"xxxxxxxx"}, "method": {"auth.getSession"}, "token": {"yyyyyy"},
		"format": {"json"},
	}

	// md5("api_keyxxxxxxxxmethodauth.getSessiontokenyyyyyymysecret"), as md5sum gives it.
	assert.Equal(t, "f462da5c166769c6c6014860b36a02af", client.sign(params))
	assert.Equal(t, lastfmtest.Sign(params, "mysecret"), client.sign(params))

	batch := url.Values{"artist[2]": {"b"}, "artist[10]": {"a"}}
	assert.Equal(t, lastfmtest.Sign(batch, "mysecret"), client.sign(batch))
}

// TestAuthorizeURLNeverLogs covers the authorization link, which must include the API key. Every
// way of logging, printing, or encoding the link shows the redaction marker, with neither the key
// nor the request token. Only Reveal gives the address the user opens.
func TestAuthorizeURLNeverLogs(t *testing.T) {
	t.Parallel()

	// keyLink names the link in the log.
	const keyLink = "link"

	client, _ := newTestClient(t)

	link := client.authorizeURL("token-1")

	var out bytes.Buffer

	log := zerolog.New(&out)
	log.Info().Interface(keyLink, link).Any("again", link).Stringer("page", link).Msgf("open %v %s", link, link)
	slog.New(slog.NewJSONHandler(&out, nil)).InfoContext(t.Context(), "Open", slog.Any(keyLink, link))
	slog.New(slog.NewTextHandler(&out, nil)).InfoContext(t.Context(), "Open", slog.Any(keyLink, link))

	encoded, err := json.Marshal(map[string]secrets.Secret{keyLink: link})
	require.NoError(t, err)

	shown := out.String() + string(encoded) + fmt.Sprint(link) + fmt.Errorf("sign in: %v", link).Error()

	assert.NotContains(t, shown, testAccount.Key)
	assert.NotContains(t, shown, "token-1")
	assert.NotContains(t, shown, authURL)
	assert.Contains(t, shown, secrets.Redacted)
	assert.Contains(t, link.Reveal(), "api_key="+testAccount.Key, "the page needs the key to name the application")
}

// TestSignIn covers the desktop sign-in, step by step:
//   - a request token.
//   - the authorization page, whose address has the API key and the token.
//   - a session refused until the user allows the token.
//   - the session key and the account's name.
func TestSignIn(t *testing.T) {
	t.Parallel()

	client, fake := newTestClient(t)
	ctx := t.Context()

	token, err := client.token(ctx)
	require.NoError(t, err)
	link := client.authorizeURL(token)
	assert.Equal(t, "https://www.last.fm/api/auth/?api_key=api-key-0123&token="+token, link.Reveal())

	_, err = client.session(ctx, token)
	require.ErrorIs(t, err, ErrNotAllowed)

	fake.Allow()

	session, err := client.session(ctx, token)
	require.NoError(t, err)
	assert.Equal(t, "nick", session.User)
	assert.Equal(t, testAccount.Session, session.Key.Reveal())
}

// TestSignInRefused covers a wrong shared secret, whose signature Last.fm refuses, and a wrong API
// key, both of which a new login fixes.
func TestSignInRefused(t *testing.T) {
	t.Parallel()

	fake := lastfmtest.New(t, testAccount)

	for _, keys := range [][2]string{{testAccount.Key, "wrong"}, {"wrong", testAccount.Secret}} {
		client, err := newAPIClient(fake.URL(), secrets.New(keys[0]), secrets.New(keys[1]), httpx.NewClient())
		require.NoError(t, err)

		_, err = client.token(t.Context())
		require.ErrorIs(t, err, ErrSignIn)
		assert.NotContains(t, err.Error(), testAccount.Secret)
	}
}

// TestTrackCalls covers now playing and a batch of scrobbles. Each sends the track, its album, and
// its length in seconds, and the scrobbles their start times too. Each scrobble gets one ignored
// code, whether Last.fm answers with one outcome or a list.
func TestTrackCalls(t *testing.T) {
	t.Parallel()

	client, fake := newTestClient(t)
	ctx := t.Context()
	session := secrets.New(testAccount.Session)
	angel := trackPlay{
		At: time.Unix(1_790_000_000, 0), Artist: "Massive Attack", Title: "Angel",
		Album: "Mezzanine", Length: 379 * time.Second,
	}
	teardrop := trackPlay{
		At: time.Unix(1_790_000_400, 0), Artist: "Massive Attack", Title: "Teardrop",
		Album: "", Length: 0,
	}

	require.NoError(t, client.nowPlaying(ctx, session, &angel))
	assert.Equal(t, []lastfmtest.Scrobble{
		{Artist: "Massive Attack", Track: "Angel", Album: "Mezzanine", Timestamp: "", Duration: "379"},
	}, fake.Playing())

	codes, err := client.scrobble(ctx, session, []trackPlay{angel})
	require.NoError(t, err)
	assert.Equal(t, []int{0}, codes)

	fake.Ignore(0, ignoredTooOld)

	codes, err = client.scrobble(ctx, session, []trackPlay{teardrop, angel})
	require.NoError(t, err)
	assert.Equal(t, []int{0, ignoredTooOld}, codes)

	assert.Equal(t, []lastfmtest.Scrobble{
		{Artist: "Massive Attack", Track: "Angel", Album: "Mezzanine", Timestamp: "1790000000", Duration: "379"},
		{Artist: "Massive Attack", Track: "Teardrop", Album: "", Timestamp: "1790000400", Duration: ""},
	}, fake.Scrobbles())
}

// TestTrackErrors covers what a track call's failures match:
//   - a wrong session key needs a new login.
//   - an offline service and a rate limit may pass.
//   - refused parameters never will.
//
// The failures contain no credential.
func TestTrackErrors(t *testing.T) {
	t.Parallel()

	client, fake := newTestClient(t)
	ctx := t.Context()
	play := []trackPlay{{At: time.Unix(1_790_000_000, 0), Artist: "A", Title: "T", Album: "", Length: 0}}

	_, err := client.scrobble(ctx, secrets.New("wrong"), play)
	require.ErrorIs(t, err, ErrSignIn)

	for _, failure := range []struct {
		want error
		code int
	}{{errUnavailable, 11}, {errUnavailable, 29}, {errRejected, 6}, {ErrSignIn, 26}} {
		fake.Fail(failure.code)

		_, err = client.scrobble(ctx, secrets.New(testAccount.Session), play)
		require.ErrorIs(t, err, failure.want, "error %d", failure.code)

		for _, secret := range []string{testAccount.Key, testAccount.Secret, testAccount.Session} {
			assert.NotContains(t, err.Error(), secret)
		}
	}

	var apiErr *apiError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "Last.fm error 26: failing", apiErr.Error())
	assert.NotErrorIs(t, &apiError{Message: "", Code: 99}, ErrSignIn)
}

// TestDecodeErrors covers answers that are not Last.fm's:
//   - a server error.
//   - an unexpected status.
//   - a body that is not JSON.
//   - a scrobble answer without one outcome per scrobble.
func TestDecodeErrors(t *testing.T) {
	t.Parallel()

	answers := map[string]struct {
		body   string
		want   error
		status int
	}{
		"server error": {body: "<html>", want: errUnavailable, status: http.StatusBadGateway},
		"redirect":     {body: "", want: errBadResponse, status: http.StatusFound},
		"not JSON":     {body: "<html>", want: errBadResponse, status: http.StatusOK},
		"no outcome":   {body: `{"scrobbles":{"scrobble":[]}}`, want: errBadResponse, status: http.StatusOK},
		"bad code":     {body: `{"scrobbles":{"scrobble":{"ignoredMessage":{"code":"x"}}}}`, want: errBadResponse},
		"empty token":  {body: `{"token":""}`, want: errBadResponse, status: http.StatusOK},
	}

	for name, answer := range answers {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if answer.status != 0 {
					w.WriteHeader(answer.status)
				}

				_, _ = w.Write([]byte(answer.body))
			}))
			t.Cleanup(server.Close)

			client, err := newAPIClient(server.URL, secrets.New("k"), secrets.New("s"), httpx.NewClient())
			require.NoError(t, err)

			if name == "empty token" {
				_, err = client.token(t.Context())
			} else {
				_, err = client.scrobble(t.Context(), secrets.New("sk"), []trackPlay{{
					At: time.Unix(1, 0), Artist: "A", Title: "T", Album: "", Length: 0,
				}})
			}

			require.ErrorIs(t, err, answer.want)
		})
	}

	dead, err := newAPIClient("http://127.0.0.1:1/2.0/", secrets.New("k"), secrets.New("s"), httpx.NewClient())
	require.NoError(t, err)

	_, err = dead.session(t.Context(), "token")
	require.Error(t, err)
}

// redirectRefusal is how a guarded client words a redirect it refuses to follow.
const redirectRefusal = "refused a redirect that would take credentials to another server or to plain http"

// TestRedirectsKeepTheKeys covers a server that redirects every call to another server with a 307
// or a 308.
//
// Those send the form body with the API key, the signature, and the session key again, over plain
// http or from https to plain http. Each call fails with a refusal that gives both addresses. The
// other server hears nothing, and no error holds a key.
func TestRedirectsKeepTheKeys(t *testing.T) {
	t.Parallel()

	for _, status := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		for _, start := range []func(*testing.T, string, int) *httptest.Server{
			httpxtest.NewRedirect, httpxtest.NewTLSRedirect,
		} {
			rec := httpxtest.NewRecorder(t)
			origin := start(t, rec.URL(), status)

			client, err := newAPIClient(origin.URL+"/2.0/", secrets.New(testAccount.Key), secrets.New(testAccount.Secret),
				origin.Client())
			require.NoError(t, err)

			_, err = client.scrobble(t.Context(), secrets.New(testAccount.Session), []trackPlay{{
				At: time.Unix(1, 0), Artist: "A", Title: "T", Album: "", Length: 0,
			}})
			require.EqualError(t, err, fmt.Sprintf(
				`track.scrobble: Post "%[2]s/2.0/": %[3]s: %[1]s/2.0/ to %[2]s/2.0/`,
				origin.URL, rec.URL(), redirectRefusal,
			))

			for _, key := range []string{testAccount.Key, testAccount.Session} {
				assert.NotContains(t, err.Error(), key)
			}

			assert.Empty(t, rec.Requests(), "the other server hears nothing")

			// The same redirect without the guard sends the keys to the other server, which shows
			// that the test can fail.
			leaks := httpxtest.NewRecorder(t)
			leaky := start(t, leaks.URL(), status)

			unguarded, err := newAPIClient(leaky.URL+"/2.0/", secrets.New(testAccount.Key), secrets.New(testAccount.Secret),
				leaky.Client())
			require.NoError(t, err)

			unguarded.http = leaky.Client()
			_, _ = unguarded.scrobble(t.Context(), secrets.New(testAccount.Session), []trackPlay{{
				At: time.Unix(1, 0), Artist: "A", Title: "T", Album: "", Length: 0,
			}})
			assert.True(t, leaks.Carried(testAccount.Session))
		}
	}
}
