// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/queue"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
)

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// fakes starts both fake services. Tests that run in a synctest bubble start them outside it,
// since a server's goroutines there would keep time from moving.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *listenbrainztest.Fake: the fake ListenBrainz.
//   - *lastfmtest.Fake: the fake Last.fm.
func fakes(t *testing.T) (*listenbrainztest.Fake, *lastfmtest.Fake) {
	t.Helper()

	return listenbrainztest.New(t, lbToken, lbUser), lastfmtest.New(t, fmAccount)
}

// attempts returns the failed submissions of each play queued for service, oldest first.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - service: the service.
//
// Returns:
//   - []int: the counts.
func attempts(t *testing.T, r *rig, service string) []int {
	t.Helper()

	rows, err := r.deps.Store.Read().QueryContext(t.Context(),
		`SELECT attempts FROM scrobble_queue WHERE service = ? ORDER BY played_at`, service)
	require.NoError(t, err)

	defer rows.Close()

	var counts []int

	for rows.Next() {
		var count int
		require.NoError(t, rows.Scan(&count))

		counts = append(counts, count)
	}

	require.NoError(t, rows.Err())

	return counts
}

// startDispatcher runs a dispatcher of r until the test ends.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//
// Returns:
//   - *mailbox: the dispatcher's mailbox.
func startDispatcher(t *testing.T, r *rig) *mailbox {
	t.Helper()

	box := newMailbox()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		newDispatcher(r.deps).run(ctx, box)
		close(done)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	return box
}

// TestRetryBackoff covers a service that fails for a while. The play waits a minute after the
// first failure, then two, then four. It does not go out before any of those waits ends. It
// leaves the queue once it goes out.
func TestRetryBackoff(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, lb, fm)
		r.set(t, settings.LastfmKey, "false")
		lb.Fail(http.StatusServiceUnavailable, http.StatusServiceUnavailable, http.StatusServiceUnavailable)

		box := startDispatcher(t, r)
		box.post([]event{counted(angel, time.Now())})
		synctest.Wait()
		assert.Equal(t, []int{1}, attempts(t, r, scrobble.ListenBrainz))

		for i, wait := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
			time.Sleep(wait - time.Second)
			synctest.Wait()
			assert.Equal(t, []int{i + 1}, attempts(t, r, scrobble.ListenBrainz), "not before the wait of %s ends", wait)

			time.Sleep(time.Second)
			synctest.Wait()
		}

		assert.Empty(t, attempts(t, r, scrobble.ListenBrainz), "the fourth try went out")
		require.Len(t, lb.Submissions(), 1)
		assert.Equal(t, "single", lb.Submissions()[0].Type)
		assert.Equal(t, 1, strings.Count(r.log.String(), "scrobbling failed"), "a failing service is logged once")
	})
}

// TestWakeKeepsDueTime covers events that arrive while a play waits to try again. The play still
// goes out when its wait ends. An event does not restart the wait.
func TestWakeKeepsDueTime(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)

	synctest.Test(t, func(t *testing.T) {
		r := newRig(t, lb, fm)
		r.set(t, settings.LastfmKey, "false")
		lb.Fail(http.StatusServiceUnavailable)

		box := startDispatcher(t, r)
		box.post([]event{counted(angel, time.Now())})
		synctest.Wait()
		require.Equal(t, []int{1}, attempts(t, r, scrobble.ListenBrainz), "the play waits a minute")

		time.Sleep(30 * time.Second)
		box.post(nil)
		synctest.Wait()

		time.Sleep(30 * time.Second)
		synctest.Wait()
		assert.Empty(t, attempts(t, r, scrobble.ListenBrainz), "the play went out when its wait ended")
		assert.Len(t, lb.Submissions(), 1)
	})
}

// TestBatches covers a long queue going out to Last.fm in batches of 50, the most it takes.
func TestBatches(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.set(t, settings.ListenBrainzKey, "false")

	d := newDispatcher(r.deps)

	for i := range 120 {
		play := counted(angel, time.Now().Add(time.Duration(i-200)*time.Minute))
		d.enqueue(t.Context(), &play)
	}

	d.flush(t.Context())

	assert.Equal(t, []int{50, 50, 20}, fm.Batches())
	assert.Len(t, fm.Scrobbles(), 120)
	assert.Zero(t, r.queued(t, scrobble.Lastfm))
	assert.Empty(t, lb.Submissions(), "ListenBrainz is off")
}

// TestListenBrainzBatches covers a queue longer than a Last.fm batch going out to ListenBrainz in
// one submission, since one submission to ListenBrainz takes up to 1,000 listens.
func TestListenBrainzBatches(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.set(t, settings.LastfmKey, "false")

	d := newDispatcher(r.deps)

	for i := range 120 {
		play := counted(angel, time.Now().Add(time.Duration(i-200)*time.Minute))
		d.enqueue(t.Context(), &play)
	}

	d.flush(t.Context())

	submissions := lb.Submissions()
	require.Len(t, submissions, 1, "one submission takes every play")
	assert.Len(t, submissions[0].Listens, 120)
	assert.Zero(t, r.queued(t, scrobble.ListenBrainz))
	assert.Empty(t, fm.Scrobbles(), "Last.fm is off")
}

// TestExpiry covers a play older than 14 days, which is dropped and logged rather than sent.
func TestExpiry(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	d := newDispatcher(r.deps)
	old := counted(angel, time.Now().Add(-14*24*time.Hour-time.Hour))

	d.enqueue(t.Context(), &old)
	d.flush(t.Context())

	assert.Empty(t, fm.Scrobbles())
	assert.Empty(t, lb.Submissions())
	assert.Zero(t, r.queued(t, scrobble.Lastfm)+r.queued(t, scrobble.ListenBrainz))
	assert.Contains(t, r.log.String(), "dropped scrobbles older than 14 days")
}

// TestRefused covers plays a service refuses, each logged:
//   - Last.fm's ignored plays are dropped for their track or time.
//   - Last.fm's ignored plays wait for the daily limit.
//   - ListenBrainz's refused listens are dropped.
func TestRefused(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	d := newDispatcher(r.deps)

	fm.Ignore(lastfmtest.IgnoredTooOld, lastfmtest.IgnoredDailyLimit)
	lb.Fail(http.StatusBadRequest)

	d.handle(t.Context(), []event{counted(angel, time.Now().Add(-2*time.Hour)), counted(angel, time.Now())})

	assert.Empty(t, fm.Scrobbles())
	assert.Equal(t, []int{1}, attempts(t, r, scrobble.Lastfm), "the play over the daily limit waits")
	assert.Zero(t, r.queued(t, scrobble.ListenBrainz), "refused listens are dropped")
	assert.Equal(t, 2, strings.Count(r.log.String(), "dropped scrobbles the service refused"))
}

// TestSettingsOff covers turning a service off. Plays that count are not queued for it. Those
// queued before wait while it is off, and they go once it is on again. It is not told what plays
// now.
func TestSettingsOff(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	d := newDispatcher(r.deps)
	before := counted(angel, time.Now().Add(-time.Hour))

	mustAdd(t, d.queue, scrobble.ListenBrainz, &before, time.Now())
	r.set(t, settings.ListenBrainzKey, "false")

	started := counted(angel, time.Now())
	started.kind = eventStarted

	d.handle(t.Context(), []event{started, counted(angel, time.Now())})

	assert.Equal(t, 1, r.queued(t, scrobble.ListenBrainz), "the play from before waits, and no new one is queued")
	assert.Empty(t, lb.Submissions())
	assert.Len(t, fm.Playing(), 1)
	assert.Len(t, fm.Scrobbles(), 1)

	r.set(t, settings.ListenBrainzKey, "true")
	d.flush(t.Context())

	require.Len(t, lb.Submissions(), 1)
	assert.Zero(t, r.queued(t, scrobble.ListenBrainz))
}

// TestNotLinked covers services that are not linked, or whose credentials are missing. No play
// is queued for one that is not linked. Plays wait for missing credentials, and the log reports
// no failure.
func TestNotLinked(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	d := newDispatcher(r.deps)

	require.NoError(t, scrobble.Unlink(t.Context(), r.deps.Store, r.creds, named(t, scrobble.Lastfm)))
	require.NoError(t, r.creds.Delete(t.Context(), named(t, scrobble.ListenBrainz).Items()[0]))

	d.handle(t.Context(), []event{counted(angel, time.Now())})

	assert.Zero(t, r.queued(t, scrobble.Lastfm))
	assert.Equal(t, []int{1}, attempts(t, r, scrobble.ListenBrainz), "the play waits for the token")
	assert.NotContains(t, r.log.String(), "scrobbling failed", "a missing link is quiet")
}

// TestNowPlaying covers what the services hear as playing now:
//   - the start of a play, which each linked service hears of.
//   - a live stream's title, which only ListenBrainz hears of.
//   - the end of a play, which they do not hear of.
func TestNowPlaying(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	d := newDispatcher(r.deps)

	started := event{at: time.Now(), track: angel, stream: "", position: 0, entry: 0, kind: eventStarted}
	radio := event{at: time.Now(), kind: eventStarted, stream: "Bonobo - Kiara", position: 0, entry: 0, track: scrobble.Track{
		Source: "radio", Ref: "https://radio", Artist: "Bonobo", Title: "Kiara", Album: "", Length: 0, Radio: true,
	}}
	stopped := event{at: time.Now(), track: angel, stream: "", position: time.Minute, entry: 0, kind: eventStopped}

	d.handle(t.Context(), []event{started, radio, stopped})

	got := lb.Submissions()
	require.Len(t, got, 2)
	assert.Equal(t, "playing_now", got[0].Type)
	assert.Equal(t, "Angel", got[0].Listens[0].Title)
	assert.Equal(t, "Kiara", got[1].Listens[0].Title)
	assert.Equal(t, []lastfmtest.Scrobble{{
		Artist: "Massive Attack", Track: "Angel", Album: "Mezzanine", Timestamp: "", Duration: "379",
	}}, fm.Playing(), "Last.fm never hears of radio")
}

// TestSecretsUnavailable covers a secrets store that cannot be opened. The plays wait, and the
// failure is logged once.
func TestSecretsUnavailable(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.deps.Secrets = secrets.NewHolder(nil, func(context.Context) (secrets.Store, error) {
		return nil, secrets.ErrUnavailable
	}, nil)
	d := newDispatcher(r.deps)

	d.handle(t.Context(), []event{counted(angel, time.Now())})
	d.handle(t.Context(), []event{counted(angel, time.Now().Add(time.Minute))})

	assert.Equal(t, []int{1, 1}, attempts(t, r, scrobble.ListenBrainz))
	assert.Equal(t, []int{1, 1}, attempts(t, r, scrobble.Lastfm))
	assert.Equal(t, 2, strings.Count(r.log.String(), "scrobbling failed"), "once for each service")
	assert.Contains(t, r.log.String(), secrets.ErrUnavailable.Error())
}

// TestSecretsSwitched covers a secrets holder that takes another store while gofi runs, as the
// TUI's unlock of the secrets file does. The scrobbler reads the store the holder holds now, so the
// plays that waited for the credentials go out.
func TestSecretsSwitched(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	holder := secrets.NewHolder(secretstest.NewMemory(), nil, nil)
	r.deps.Secrets = holder
	d := newDispatcher(r.deps)

	d.handle(t.Context(), []event{counted(angel, time.Now())})
	require.Equal(t, 1, r.queued(t, scrobble.ListenBrainz), "the credentials are not in the store held")

	holder.Keep(r.creds)
	d.send(t.Context(), scrobble.ListenBrainz, time.Now().Add(time.Hour))

	assert.Zero(t, r.queued(t, scrobble.ListenBrainz), "the play went out with the store the holder holds now")
	assert.Len(t, lb.Submissions(), 1)
}

// TestSignInRefused covers a service that refuses the sign-in, as ListenBrainz does for a revoked
// token. The status says to sign in again. The plays remain in the queue, and gofi calls the
// service no more for as long as they wait. A new login sends them at the next flush.
func TestSignInRefused(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.set(t, settings.LastfmKey, "false")
	require.NoError(t, r.creds.Set(t.Context(), map[string]secrets.Secret{
		named(t, scrobble.ListenBrainz).Items()[0]: secrets.New("revoked-token"),
	}))

	d := newDispatcher(r.deps)

	d.handle(t.Context(), []event{counted(angel, time.Now())})
	require.Equal(t, 1, r.queued(t, scrobble.ListenBrainz), "the play waits")
	assert.Equal(t, 1, strings.Count(r.log.String(), "plays wait for a new sign-in"))

	statuses, err := scrobble.Statuses(t.Context(), r.deps.Store, r.deps.Services)
	require.NoError(t, err)
	assert.True(t, statuses[0].Refused, "the status says to sign in again")

	d.handle(t.Context(), []event{playEvent(eventStarted, 2, time.Now()), counted(angel, time.Now().Add(time.Minute))})
	d.send(t.Context(), scrobble.ListenBrainz, time.Now().Add(time.Hour))
	assert.Equal(t, 2, r.queued(t, scrobble.ListenBrainz))
	assert.Empty(t, lb.Submissions(), "nothing went to ListenBrainz")
	assert.Equal(t, 1, strings.Count(r.log.String(), "plays wait for a new sign-in"), "logged once")

	require.NoError(t, linkListenBrainz(t.Context(), r.deps.Store, r.creds, secrets.New(lbToken), lbUser))

	statuses, err = scrobble.Statuses(t.Context(), r.deps.Store, r.deps.Services)
	require.NoError(t, err)
	assert.False(t, statuses[0].Refused, "a new login clears it")

	d.flush(t.Context())
	assert.Zero(t, r.queued(t, scrobble.ListenBrainz), "the waiting plays went out")
	require.Len(t, lb.Submissions(), 1)
	assert.Len(t, lb.Submissions()[0].Listens, 2)
}

// TestSettingUnreadable covers a setting that cannot be read, which counts as off.
func TestSettingUnreadable(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.deps.Settings = brokenSettings{}
	d := newDispatcher(r.deps)

	d.handle(t.Context(), []event{counted(angel, time.Now())})

	assert.Zero(t, r.queued(t, scrobble.ListenBrainz)+r.queued(t, scrobble.Lastfm))
	assert.Contains(t, r.log.String(), "could not read whether scrobbling is on")
}

// TestFinish covers stopping with plays that counted but were not queued yet: they are queued
// before the dispatcher returns, though its context has ended.
func TestFinish(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	box := newMailbox()
	box.post([]event{
		counted(angel, time.Now()), {at: time.Now(), track: angel, stream: "", position: 0, entry: 0, kind: eventStarted},
	})

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	newDispatcher(r.deps).run(ctx, box)

	assert.Equal(t, 1, r.queued(t, scrobble.ListenBrainz))
	assert.Equal(t, 1, r.queued(t, scrobble.Lastfm))
	assert.Empty(t, lb.Submissions(), "nothing goes out once stopped")
}

// TestOffServiceWaits covers plays queued for a service that is off. They stay queued. The
// dispatcher looks at them again only after a minute, the wait before a first retry, rather than
// over and over. The test runs in real time, because a dispatcher that kept looking would never
// let the clock of a synctest bubble move. The test would then hang instead of failing.
func TestOffServiceWaits(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.set(t, settings.ListenBrainzKey, "false")

	reads := &countingSettings{next: r.deps.Settings, reads: atomic.Int64{}}
	r.deps.Settings = reads

	play := counted(angel, time.Now())
	mustAdd(t, queue.New(r.deps.Store), scrobble.ListenBrainz, &play, time.Now())

	startDispatcher(t, r)
	time.Sleep(200 * time.Millisecond)

	assert.Less(t, reads.reads.Load(), int64(10), "the dispatcher keeps looking at a play it cannot send")
	assert.Equal(t, 1, r.queued(t, scrobble.ListenBrainz))
	assert.Empty(t, lb.Submissions())
}

// countingSettings counts the setting reads it passes on.
type countingSettings struct {
	// next answers the reads.
	next settings.Reader
	// reads counts them.
	reads atomic.Int64
}

// Get counts a read and passes it on.
//
// Parameters:
//   - ctx: bounds the read.
//   - key: the setting.
//
// Returns:
//   - settings.Value: the setting's value.
//   - error: the read failure.
func (c *countingSettings) Get(ctx context.Context, key string) (settings.Value, error) {
	c.reads.Add(1)

	return c.next.Get(ctx, key)
}

// brokenSettings fails every read.
type brokenSettings struct{}

// errSettings is what brokenSettings returns.
var errSettings = errors.New("settings are broken")

// Get fails.
//
// Returns:
//   - settings.Value: the zero value.
//   - error: a settings failure.
func (brokenSettings) Get(context.Context, string) (settings.Value, error) {
	return settings.Value{}, errSettings
}

// TestLastfmSignInRefused covers Last.fm refusing the session as a play starts, which pauses it
// until a new login. Its status says to sign in again, and a play that counts later waits in the
// queue without a call to Last.fm.
func TestLastfmSignInRefused(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.set(t, settings.ListenBrainzKey, "false")
	session := named(t, scrobble.Lastfm).Items()[2]
	require.NoError(t, r.creds.Set(t.Context(), map[string]secrets.Secret{session: secrets.New("old")}))

	d := newDispatcher(r.deps)

	d.handle(t.Context(), []event{playEvent(eventStarted, 1, time.Now())})

	statuses, err := scrobble.Statuses(t.Context(), r.deps.Store, r.deps.Services)
	require.NoError(t, err)
	assert.True(t, statuses[1].Refused)

	d.handle(t.Context(), []event{counted(angel, time.Now())})
	assert.Equal(t, 1, r.queued(t, scrobble.Lastfm))
	assert.Empty(t, fm.Scrobbles())
	assert.Empty(t, fm.Playing())
}
