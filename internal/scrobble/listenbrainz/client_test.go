// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources/httpx"
)

// The fake's account.
const (
	// testToken is the token the fake accepts.
	testToken = "lb-token-0123456789"
	// testUser is the token's account.
	testUser = "nick"
)

// angel is the listen the tests submit.
var angel = Listen{
	At: time.Unix(1_790_000_000, 0), Artist: "Massive Attack", Title: "Angel", Album: "Mezzanine",
	Length: 6*time.Minute + 19*time.Second,
}

// newTestClient starts a fake and returns a client of it.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Client: the client.
//   - *listenbrainztest.Fake: the fake.
func newTestClient(t *testing.T) (*Client, *listenbrainztest.Fake) {
	t.Helper()

	fake := listenbrainztest.New(t, testToken, testUser)

	client, err := New(fake.URL()+"/", httpx.NewClient())
	require.NoError(t, err)

	return client, fake
}

// TestNew covers the addresses a client takes and refuses.
func TestNew(t *testing.T) {
	t.Parallel()

	for _, address := range []string{"ftp://lb", "lb.example", "http://", ":bad"} {
		_, err := New(address, httpx.NewClient())
		require.ErrorIs(t, err, ErrBadURL, address)
	}

	client, err := New(DefaultURL, httpx.NewClient())
	require.NoError(t, err)
	assert.Equal(t, "https://api.listenbrainz.org", client.base.String())
}

// TestValidate covers a token that works, which names its account, and one that does not.
func TestValidate(t *testing.T) {
	t.Parallel()

	client, _ := newTestClient(t)

	user, err := client.Validate(t.Context(), secrets.New(testToken))
	require.NoError(t, err)
	assert.Equal(t, testUser, user)

	_, err = client.Validate(t.Context(), secrets.New("wrong"))
	require.ErrorIs(t, err, ErrBadToken)
}

// TestSubmit covers what each listen type sends: playing now without a time, one listen as a
// single listen with the time it started, and several as an import, each naming gofi as the
// player and the track's length.
func TestSubmit(t *testing.T) {
	t.Parallel()

	client, fake := newTestClient(t)
	ctx := t.Context()
	token := secrets.New(testToken)
	teardrop := Listen{
		At: time.Unix(1_790_000_400, 0), Artist: "Massive Attack", Title: "Teardrop", Album: "",
		Length: 0,
	}

	require.NoError(t, client.PlayingNow(ctx, token, &angel))
	require.NoError(t, client.Submit(ctx, token, []Listen{angel}))
	require.NoError(t, client.Submit(ctx, token, []Listen{angel, teardrop}))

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

// TestSubmitErrors covers the failures a submission maps to: a refused token, refused
// listens, a busy or failing server, an unexpected status, and a server that cannot be reached,
// none of which carries the token.
func TestSubmitErrors(t *testing.T) {
	t.Parallel()

	client, fake := newTestClient(t)
	ctx := t.Context()

	err := client.Submit(ctx, secrets.New("wrong"), []Listen{angel})
	require.ErrorIs(t, err, ErrBadToken)

	for status, want := range map[int]error{
		http.StatusBadRequest:          ErrRejected,
		http.StatusTooManyRequests:     ErrUnavailable,
		http.StatusServiceUnavailable:  ErrUnavailable,
		http.StatusTeapot:              ErrBadResponse,
		http.StatusInternalServerError: ErrUnavailable,
	} {
		fake.Fail(status)

		err = client.Submit(ctx, secrets.New(testToken), []Listen{angel})
		require.ErrorIs(t, err, want, "HTTP %d", status)
		assert.NotContains(t, err.Error(), testToken)
	}

	assert.Empty(t, fake.Submissions(), "a failed submission records nothing")

	dead, err := New("http://127.0.0.1:1", httpx.NewClient())
	require.NoError(t, err)

	err = dead.PlayingNow(ctx, secrets.New(testToken), &angel)
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)

	_, err = dead.Validate(ctx, secrets.New(testToken))
	require.Error(t, err)
	assert.NotContains(t, err.Error(), testToken)
}
