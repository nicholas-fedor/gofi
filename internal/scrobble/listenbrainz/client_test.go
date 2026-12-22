// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// The fake's account.
const (
	// testToken is the token the fake accepts.
	testToken = "lb-token-0123456789"
	// testUser is the token's account.
	testUser = "nick"
)

// angel is the listen the tests submit.
var angel = trackPlay{
	At: time.Unix(1_790_000_000, 0), Artist: "Massive Attack", Title: "Angel", Album: "Mezzanine",
	Length: 6*time.Minute + 19*time.Second,
}

// newTestClient starts a fake and returns a client of it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *apiClient: the client.
//   - *listenbrainztest.Fake: the fake.
func newTestClient(t *testing.T) (*apiClient, *listenbrainztest.Fake) {
	t.Helper()

	fake := listenbrainztest.New(t, testToken, testUser)

	client, err := newAPIClient(fake.URL()+"/", httpx.NewClient())
	require.NoError(t, err)

	return client, fake
}

// TestNew covers the addresses a client takes and refuses.
func TestNew(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"ftp://lb", "lb.example", "http://", ":bad"} {
		_, err := newAPIClient(address, httpx.NewClient())
		require.ErrorIs(t, err, errBadURL, address)
	}

	client, err := newAPIClient(DefaultURL, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "https://api.listenbrainz.org", client.base.String())
}

// TestValidate covers a token that works, whose check returns its account's name, and one that does
// not.
func TestValidate(t *testing.T) {
	t.Parallel()

	client, _ := newTestClient(t)

	user, err := client.validate(t.Context(), secrets.New(testToken))
	require.NoError(t, err)
	assert.Equal(t, testUser, user)

	_, err = client.validate(t.Context(), secrets.New("wrong"))
	require.ErrorIs(t, err, ErrBadToken)
}

// TestSubmit covers what each listen type sends:
//   - playing now, without a time.
//   - one listen with the listen type "single", with the time it started.
//   - several as an import.
//
// Each names gofi as the player and gives the track's length.
func TestSubmit(t *testing.T) {
	t.Parallel()

	client, fake := newTestClient(t)
	ctx := t.Context()
	token := secrets.New(testToken)
	teardrop := trackPlay{
		At: time.Unix(1_790_000_400, 0), Artist: "Massive Attack", Title: "Teardrop", Album: "",
		Length: 0,
	}

	require.NoError(t, client.playingNow(ctx, token, &angel))
	require.NoError(t, client.submit(ctx, token, []trackPlay{angel}))
	require.NoError(t, client.submit(ctx, token, []trackPlay{angel, teardrop}))

	got := fake.Submissions()
	require.Len(t, got, 3)

	assert.Equal(t, listenbrainztest.Submission{Type: "playing_now", Listens: []listenbrainztest.Listen{{
		Artist: "Massive Attack", Title: "Angel", Album: "Mezzanine", Player: "gofi", At: 0, LengthMS: 379000,
	}}}, got[0], "playing now leaves out the time")
	assert.Equal(t, "single", got[1].Type)
	assert.Equal(t, int64(1_790_000_000), got[1].Listens[0].At)
	assert.Equal(t, "import", got[2].Type)
	require.Len(t, got[2].Listens, 2)
	assert.Equal(t, listenbrainztest.Listen{
		Artist: "Massive Attack", Title: "Teardrop", Album: "", Player: "gofi", At: 1_790_000_400, LengthMS: 0,
	}, got[2].Listens[1])
}

// TestWithinBounds covers the bounds ListenBrainz documents for one listen.
//
// A listen keeps within them up to each bound and breaks them one past it, for its JSON's size and
// its length.
func TestWithinBounds(t *testing.T) {
	t.Parallel()

	// sized returns angel with a title that brings its JSON to size bytes.
	sized := func(size int) trackPlay {
		one := angel
		// A listen consists of strings and numbers alone, so it always encodes.
		raw, _ := json.Marshal(wire(&one))

		one.Title += strings.Repeat("a", size-len(raw))

		return one
	}

	tests := []struct {
		listen trackPlay
		name   string
		want   bool
	}{
		{name: "a listen", listen: angel, want: true},
		{name: "the largest listen", listen: sized(maxListenSize), want: true},
		{name: "a byte too large", listen: sized(maxListenSize + 1), want: false},
		{
			name: "the longest length", want: true,
			listen: trackPlay{
				At: angel.At, Artist: "Air", Title: "Kelly", Album: "",
				Length: maxDurationMS * time.Millisecond,
			},
		},
		{
			name: "a millisecond too long", want: false,
			listen: trackPlay{
				At: angel.At, Artist: "Air", Title: "Kelly", Album: "",
				Length: (maxDurationMS + 1) * time.Millisecond,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, withinBounds(&tt.listen))
		})
	}
}

// TestSubmitErrors covers the failures a submission maps to:
//   - a refused token.
//   - refused listens.
//   - a busy or failing server.
//   - an unexpected status.
//   - a server that cannot be reached.
//
// The failures do not contain the token.
func TestSubmitErrors(t *testing.T) {
	t.Parallel()

	client, fake := newTestClient(t)
	ctx := t.Context()

	err := client.submit(ctx, secrets.New("wrong"), []trackPlay{angel})
	require.ErrorIs(t, err, ErrBadToken)

	for status, want := range map[int]error{
		http.StatusBadRequest:          errRejected,
		http.StatusTooManyRequests:     errUnavailable,
		http.StatusServiceUnavailable:  errUnavailable,
		http.StatusTeapot:              errBadResponse,
		http.StatusInternalServerError: errUnavailable,
	} {
		fake.Fail(status)

		err = client.submit(ctx, secrets.New(testToken), []trackPlay{angel})
		require.ErrorIs(t, err, want, "HTTP %d", status)
		assert.NotContains(t, err.Error(), testToken)
	}

	assert.Empty(t, fake.Submissions(), "a failed submission records nothing")

	dead, err := newAPIClient("http://127.0.0.1:1", httpx.NewClient())
	require.NoError(t, err)

	err = dead.playingNow(ctx, secrets.New(testToken), &angel)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)

	_, err = dead.validate(ctx, secrets.New(testToken))
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)
}

// redirectRefusal is how a guarded client words a redirect it refuses to follow.
const redirectRefusal = "refused a redirect that would take credentials to another server or to plain http"

// TestRedirectsKeepTheToken covers a server that redirects every request.
//
// That goes to another server over plain http or from https to plain http, and the body goes along.
// A check of the token and a submission each fail with a refusal that gives both addresses. The
// other server hears nothing, and no error holds the token.
func TestRedirectsKeepTheToken(t *testing.T) {
	t.Parallel()

	for _, start := range []func(*testing.T, string, int) *httptest.Server{
		httpxtest.NewRedirect, httpxtest.NewTLSRedirect,
	} {
		rec := httpxtest.NewRecorder(t)
		origin := start(t, rec.URL(), http.StatusTemporaryRedirect)

		client, err := newAPIClient(origin.URL, origin.Client())
		require.NoError(t, err)

		_, err = client.validate(t.Context(), secrets.New(testToken))
		require.EqualError(t, err, fmt.Sprintf(
			`validate-token: Get "%[2]s/1/validate-token": %[3]s: %[1]s/1/validate-token to %[2]s/1/validate-token`,
			origin.URL, rec.URL(), redirectRefusal,
		))
		assert.NotContains(t, err.Error(), testToken)

		err = client.submit(t.Context(), secrets.New(testToken), []trackPlay{angel})
		require.EqualError(t, err, fmt.Sprintf(
			`submit-listens: Post "%[2]s/1/submit-listens": %[3]s: %[1]s/1/submit-listens to %[2]s/1/submit-listens`,
			origin.URL, rec.URL(), redirectRefusal,
		))
		assert.NotContains(t, err.Error(), testToken)

		assert.Empty(t, rec.Requests(), "the other server hears nothing")

		// The same redirect without the guard sends the token to the other server, which shows that
		// the test can fail.
		leaks := httpxtest.NewRecorder(t)
		leaky := start(t, leaks.URL(), http.StatusTemporaryRedirect)

		unguarded, err := newAPIClient(leaky.URL, leaky.Client())
		require.NoError(t, err)

		unguarded.http = leaky.Client()
		_, _ = unguarded.validate(t.Context(), secrets.New(testToken))
		assert.True(t, leaks.Carried(testToken))
	}
}
