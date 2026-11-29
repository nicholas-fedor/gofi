// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"bytes"
	"context"
	"errors"
	"strconv"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	playqueue "github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// controller is a playback controller whose snapshots the test sends.
type controller struct {
	// states is the subscription, which the test closes to stop the scrobbler.
	states chan playback.State
	// err is what Subscribe fails with, or nil.
	err error
}

// errSubscribe is the failure of a controller that takes no subscribers.
var errSubscribe = errors.New("controller closed")

// Subscribe returns the test's channel.
//
// Returns:
//   - <-chan playback.State: the snapshots, or nil with err.
//   - error: err.
func (c *controller) Subscribe(context.Context) (<-chan playback.State, error) {
	if c.err != nil {
		return nil, c.err
	}

	return c.states, nil
}

// TestRunSubscribeFails covers a controller that takes no subscribers.
func TestRunSubscribeFails(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)

	err := run(t.Context(), &controller{states: nil, err: errSubscribe}, r.deps)
	require.ErrorIs(t, err, errSubscribe)
}

// TestRun covers a play from start to end through the scrobbler. Both services hear of it as
// playing now. It counts after 30 s of a 40 s track, and both record it at the time it started.
// Closing the subscription stops the scrobbler.
func TestRun(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, lb, fm)
		ctrl := &controller{states: make(chan playback.State), err: nil}
		done := make(chan error, 1)

		go func() { done <- run(t.Context(), ctrl, r.deps) }()

		started := time.Now()
		st := playback.State{
			Queue: []playqueue.Entry{entry(1, "Teardrop", 40*time.Second)}, Current: 1,
			Status: playback.StatusPlaying, Volume: 1,
		}

		for range 31 {
			ctrl.states <- st

			time.Sleep(time.Second)

			st.Position += time.Second
		}

		synctest.Wait()
		close(ctrl.states)
		require.NoError(t, <-done)

		got := lb.Submissions()
		require.Len(t, got, 2)
		assert.Equal(t, "playing_now", got[0].Type)
		assert.Equal(t, "single", got[1].Type)
		assert.Equal(t, started.Unix(), got[1].Listens[0].At, "the listen keeps when it started")

		require.Len(t, fm.Playing(), 1)
		require.Len(t, fm.Scrobbles(), 1)
		assert.Equal(t, strconv.FormatInt(started.Unix(), 10), fm.Scrobbles()[0].Timestamp)
		assert.Zero(t, r.queued(t, scrobble.ListenBrainz)+r.queued(t, scrobble.Lastfm))
	})
}

// TestRunCanceled covers canceling the scrobbler, which returns while the subscription stays
// open.
func TestRunCanceled(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	ctx, cancel := context.WithCancel(t.Context())
	ctrl := &controller{states: make(chan playback.State), err: nil}
	done := make(chan error, 1)

	go func() { done <- run(ctx, ctrl, r.deps) }()

	cancel()
	require.NoError(t, <-done)
}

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
		HTTP: nil, Players: source.NewRegistry(), Log: &log, Report: nil, Services: builtin,
	}, out
}

// TestStart covers starting a scrobbler. It runs until the subscription closes and reports that
// nothing is linked. A scrobbler whose controller takes no subscribers logs why it
// stopped.
func TestStart(t *testing.T) {
	t.Parallel()

	deps, out := startDeps(t)
	got := &reports{got: nil, mu: sync.Mutex{}}
	deps.Report = got.add
	ctrl := &controller{states: make(chan playback.State), err: nil}
	never := func(context.Context) (secrets.Store, error) {
		assert.Fail(t, "nothing linked asks for nothing")

		return nil, secrets.ErrNotOpen
	}

	run := Start(t.Context(), ctrl, deps, never)
	close(ctrl.states)
	run()

	report := got.latest(t)
	require.Len(t, report.Services, 2)
	assert.False(t, report.Services[0].Linked || report.Services[1].Linked, "nothing is linked")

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
			require.NoError(t, linkListenBrainz(t.Context(), deps.Store, secretstest.NewMemory(), secrets.New(lbToken),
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

// TestDepsSetting covers the setting that turns each service on and off: a scrobbling service's
// own, and the servers' for a music server's source key.
func TestDepsSetting(t *testing.T) {
	t.Parallel()

	deps := &Deps{Services: builtin}

	assert.Equal(t, settings.ListenBrainz, deps.setting(scrobble.ListenBrainz))
	assert.Equal(t, settings.Lastfm, deps.setting(scrobble.Lastfm))
	assert.Equal(t, settings.ScrobbleServers, deps.setting("subsonic:3"))
}

// TestDepsBatch covers the most plays one read of the queue takes for each service.
//
// A scrobbling service's read takes as many as one submission to it takes. A music server's
// source key takes the servers' batch.
func TestDepsBatch(t *testing.T) {
	t.Parallel()

	deps := &Deps{Services: builtin}

	assert.Equal(t, 1000, deps.batch(scrobble.ListenBrainz))
	assert.Equal(t, 50, deps.batch(scrobble.Lastfm))
	assert.Equal(t, serverBatch, deps.batch("subsonic:3"))
}

// TestDepsTargets covers where a play goes. A YouTube video's goes to ListenBrainz and Last.fm, as
// any track with an artist and a title does, and to no server, so no play waits for one. A
// server's track goes to its server too. A title on a stream goes to ListenBrainz alone.
func TestDepsTargets(t *testing.T) {
	t.Parallel()

	deps := &Deps{Services: builtin}
	video := scrobble.Track{
		Source: "youtube:7", Ref: "nTR4o5Qy9dk", Artist: "The Coastals", Title: "Night Drive", Album: "",
		Length: 0, Radio: false,
	}
	served := scrobble.Track{Source: "subsonic:3", Ref: "7", Artist: "", Title: "Song", Album: "", Length: 0, Radio: false}
	stream := scrobble.Track{
		Source: "radio", Ref: "https://radio", Artist: "Bonobo", Title: "Kiara", Album: "", Length: 0,
		Radio: true,
	}

	assert.Equal(t, []string{scrobble.ListenBrainz, scrobble.Lastfm}, deps.targets(&video))
	assert.Equal(t, []string{"subsonic:3"}, deps.targets(&served), "no artist, so no scrobbling service")
	assert.Equal(t, []string{scrobble.ListenBrainz}, deps.targets(&stream))
	assert.Equal(t, []string{scrobble.ListenBrainz}, deps.taking(&stream))
}
