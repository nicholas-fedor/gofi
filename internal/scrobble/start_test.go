// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"bytes"
	"context"
	"sync"
	"testing"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// startDeps returns a scrobbler's dependencies over a fresh database with nothing linked, whose
// secrets holder holds no store and fails to open one with [secrets.ErrLocked].
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Deps: the dependencies.
//   - *lockedBuffer: the log.
func startDeps(t *testing.T) (*Deps, *lockedBuffer) {
	t.Helper()

	db := openStore(t)
	out := &lockedBuffer{buf: bytes.Buffer{}, mu: sync.Mutex{}}
	log := zerolog.New(out)
	locked := func(context.Context) (secrets.Store, error) { return nil, secrets.ErrLocked }

	return &Deps{
		Store: db, Settings: settings.New(db, settings.Builtin()), Secrets: secrets.NewHolder(nil, locked, nil),
		HTTP: nil, Players: source.NewRegistry(), Log: &log, Feed: NewFeed(), Services: Builtin(DefaultEndpoints()),
	}, out
}

// TestStart covers starting a scrobbler. It runs until the subscription closes and reports to
// the feed that nothing is linked. A scrobbler whose controller takes no subscribers logs why it
// stopped.
func TestStart(t *testing.T) {
	t.Parallel()

	deps, out := startDeps(t)
	ctrl := &controller{states: make(chan playback.State), err: nil}
	never := func(context.Context) (secrets.Store, error) {
		assert.Fail(t, "nothing linked asks for nothing")

		return nil, secrets.ErrNotOpen
	}

	run := Start(t.Context(), ctrl, deps, never)
	close(ctrl.states)
	run()

	select {
	case report := <-deps.Feed.Reports():
		require.Len(t, report.Services, 2)
		assert.False(t, report.Services[0].Linked || report.Services[1].Linked, "nothing is linked")
	default:
		require.Fail(t, "the scrobbler reported nothing")
	}

	assert.Empty(t, out.String())

	Start(t.Context(), &controller{states: nil, err: errSubscribe}, deps, never)()
	assert.Contains(t, out.String(), "scrobbling stopped")
}

// TestStartSecrets covers the secrets store at start with ListenBrainz linked. A store the holder
// opens without asking is left as it is. Otherwise the store openNow opens is kept in the holder.
// When that fails too, the scrobbler logs that it waits, and a store the holder takes later serves
// it.
func TestStartSecrets(t *testing.T) {
	t.Parallel()

	creds := secretstest.NewMemory()
	opens := func(context.Context) (secrets.Store, error) { return creds, nil }
	fails := func(context.Context) (secrets.Store, error) { return nil, secrets.ErrNotOpen }

	for _, tc := range []struct {
		// name names the case.
		name string
		// held is the store the holder holds at start, or nil.
		held secrets.Store
		// openNow opens the store when the holder cannot.
		openNow secrets.Opener
		// waits reports whether the scrobbler waits for the store.
		waits bool
	}{
		{name: "held", held: creds, openNow: fails, waits: false},
		{name: "opened now", held: nil, openNow: opens, waits: false},
		{name: "waits", held: nil, openNow: fails, waits: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			deps, out := startDeps(t)
			require.NoError(t, LinkListenBrainz(t.Context(), deps.Store, secretstest.NewMemory(), secrets.New(lbToken),
				lbUser))

			if tc.held != nil {
				deps.Secrets.Keep(tc.held)
			}

			unlock(t.Context(), deps, tc.openNow)

			if tc.waits {
				assert.Contains(t, out.String(), waitsForSecrets)
				assert.Contains(t, out.String(), secrets.ErrNotOpen.Error())

				_, err := deps.Secrets.Open(t.Context())
				require.ErrorIs(t, err, secrets.ErrLocked, "nothing asks again")

				deps.Secrets.Keep(creds)
			} else {
				assert.Empty(t, out.String())
			}

			held, err := deps.Secrets.Open(t.Context())
			require.NoError(t, err)
			assert.Same(t, creds, held)
		})
	}
}
