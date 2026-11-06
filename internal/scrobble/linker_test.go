// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// testLinker returns the linker of a fresh database whose sign-ins reach a fake ListenBrainz and a
// fake Last.fm. The credentials go to creds. When creds is nil, the linker has no secrets store
// at all.
//
// Parameters:
//   - t: the test.
//   - creds: the secrets store, or nil.
//
// Returns:
//   - *Linker: the linker, whose Last.fm sign-ins ask every 10ms.
//   - *lastfmtest.Fake: the fake Last.fm.
func testLinker(t *testing.T, creds secrets.Store) (*Linker, *lastfmtest.Fake) {
	t.Helper()

	lb := listenbrainztest.New(t, lbToken, lbUser)
	fm := lastfmtest.New(t, fmAccount)
	services := Services{listenBrainzService{root: lb.URL()}, lastfmService{root: fm.URL(), poll: linkPoll}}

	return NewLinker(openStore(t), secrets.NewHolder(creds, nil, nil), services, http.DefaultClient), fm
}

// tokenInputs returns the inputs of a ListenBrainz user token.
//
// Parameters:
//   - token: the token.
//
// Returns:
//   - *signin.Inputs: the inputs.
func tokenInputs(token string) *signin.Inputs {
	return &signin.Inputs{Text: nil, Secrets: map[string]secrets.Secret{FieldToken: secrets.New(token)}}
}

// linkToken links ListenBrainz through the linker with a token.
//
// Parameters:
//   - t: the test.
//   - linker: the linker.
//   - token: the token.
//
// Returns:
//   - string: the linked account.
//   - error: the sign-in's or the store's failure.
func linkToken(t *testing.T, linker *Linker, token string) (string, error) {
	t.Helper()

	flow, err := linker.Begin(t.Context(), ListenBrainz, MethodToken, tokenInputs(token))
	require.NoError(t, err)

	return linker.Link(t.Context(), ListenBrainz, flow)
}

// TestLinkerListenBrainz covers linking ListenBrainz while gofi runs:
//   - a token ListenBrainz refuses stores nothing.
//   - the one it takes is stored in the secrets store and names its account in the links.
//   - unlinking removes it again.
func TestLinkerListenBrainz(t *testing.T) {
	t.Parallel()

	creds := secretstest.NewMemory()
	linker, _ := testLinker(t, creds)

	_, err := linkToken(t, linker, "wrong-token-SECRET")
	require.ErrorIs(t, err, listenbrainz.ErrBadToken)
	assert.Empty(t, creds.Items())

	user, err := linkToken(t, linker, lbToken)
	require.NoError(t, err)
	assert.Equal(t, lbUser, user)
	assert.Len(t, creds.Items(), 1)

	statuses, err := linker.ScrobbleStatuses(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Status{
		Setting: settings.ListenBrainz, Service: ListenBrainz, User: lbUser, Queued: 0, Linked: true, Refused: false,
	}, statuses[0])

	require.NoError(t, linker.UnlinkScrobble(t.Context(), ListenBrainz))
	assert.Empty(t, creds.Items())

	statuses, err = linker.ScrobbleStatuses(t.Context())
	require.NoError(t, err)
	assert.False(t, statuses[0].Linked)
}

// TestLinkerLastfm covers linking Last.fm while gofi runs:
//   - the start hands out the page.
//   - the link waits until the user allows gofi.
//   - the sign-in is stored with the API account and the session key.
func TestLinkerLastfm(t *testing.T) {
	t.Parallel()

	creds := secretstest.NewMemory()
	linker, fm := testLinker(t, creds)

	flow, err := linker.Begin(t.Context(), Lastfm, MethodAPIAccount, accountInputs(fmAccount.Key, fmAccount.Secret))
	require.NoError(t, err)

	_, err = flow.Next(t.Context())
	require.NoError(t, err)

	go func() {
		time.Sleep(5 * linkPoll)
		fm.Allow()
	}()

	user, err := linker.Link(t.Context(), Lastfm, flow)
	require.NoError(t, err)
	assert.Equal(t, fmAccount.User, user)
	assert.Len(t, creds.Items(), 3, "the API key, the shared secret and the session key")

	statuses, err := linker.ScrobbleStatuses(t.Context())
	require.NoError(t, err)
	assert.Equal(t, Status{
		Setting: settings.Lastfm, Service: Lastfm, User: fmAccount.User, Queued: 0, Linked: true, Refused: false,
	}, statuses[1])
}

// TestLinkerFailures covers these failures:
//   - a service gofi does not know.
//   - the sign-ins without a secrets store, which store nothing.
//   - a wait canceled before the user allowed gofi.
//   - a refused API account.
func TestLinkerFailures(t *testing.T) {
	t.Parallel()

	linker, _ := testLinker(t, nil)

	_, err := linker.Begin(t.Context(), "spotify", MethodToken, tokenInputs(lbToken))
	require.ErrorIs(t, err, ErrUnknownService)

	_, err = linker.Link(t.Context(), "spotify", signin.Once(nil))
	require.ErrorIs(t, err, ErrUnknownService)

	_, err = linkToken(t, linker, lbToken)
	require.ErrorIs(t, err, secrets.ErrNotOpen)
	require.ErrorIs(t, linker.UnlinkScrobble(t.Context(), Lastfm), secrets.ErrNotOpen)
	require.ErrorIs(t, linker.UnlinkScrobble(t.Context(), "spotify"), ErrUnknownService)

	_, err = linker.Begin(t.Context(), Lastfm, MethodAPIAccount, accountInputs("wrong-key-SECRET", fmAccount.Secret))
	require.Error(t, err)

	withStore, _ := testLinker(t, secretstest.NewMemory())

	flow, err := withStore.Begin(t.Context(), Lastfm, MethodAPIAccount, accountInputs(fmAccount.Key, fmAccount.Secret))
	require.NoError(t, err)

	_, err = flow.Next(t.Context())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = withStore.Link(ctx, Lastfm, flow)
	require.ErrorIs(t, err, context.Canceled)
}
