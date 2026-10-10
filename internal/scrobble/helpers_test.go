// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm/lastfmtest"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// lockedBuffer is a log destination that goroutines may write to while the test reads it.
type lockedBuffer struct {
	// buf holds what was written.
	buf bytes.Buffer
	// mu guards buf.
	mu sync.Mutex
}

// rig is a dispatcher's world: a database, settings, secrets, fakes of both services and a
// log, with both services linked.
type rig struct {
	// deps is what the scrobbler gets.
	deps *Deps
	// creds is the secrets store.
	creds *secretstest.Memory
	// lb is the fake ListenBrainz.
	lb *listenbrainztest.Fake
	// fm is the fake Last.fm.
	fm *lastfmtest.Fake
	// cfg holds the settings.
	cfg *settings.Settings
	// log holds the log.
	log *lockedBuffer
}

// The credentials of the fake services, distinctive so a test can look for them anywhere.
const (
	// lbToken is the ListenBrainz token.
	lbToken = "lb-token-SECRET-1111"
	// lbUser is the ListenBrainz account.
	lbUser = "nick-lb"
)

// fmAccount is the Last.fm API account and user the fake knows.
var fmAccount = lastfmtest.Account{
	Key: "fm-key-SECRET-2222", Secret: "fm-secret-SECRET-3333", User: "nick-fm", Session: "fm-session-SECRET-4444",
}

// Write appends to the buffer.
//
// Parameters:
//   - p: the bytes.
//
// Returns:
//   - int: how many were written.
//   - error: always nil.
func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

// String returns what was written.
//
// Returns:
//   - string: the text.
func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// openStore opens a database in a fresh directory, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *store.Store: the database.
func openStore(t *testing.T) *store.Store {
	t.Helper()

	db, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)

	t.Cleanup(func() { _ = db.Close() })

	return db
}

// newRig returns a world with both services linked to fakes. In-memory clients reach the
// fakes, so the rig works in a synctest bubble, where it must be made, and the fakes' servers
// come from fakes made outside the bubble.
//
// Parameters:
//   - t: the test.
//   - lb: the fake ListenBrainz.
//   - fm: the fake Last.fm.
//
// Returns:
//   - *rig: the rig.
func newRig(t *testing.T, lb *listenbrainztest.Fake, fm *lastfmtest.Fake) *rig {
	t.Helper()

	db := openStore(t)
	creds := secretstest.NewMemory()
	cfg := settings.New(db, settings.Builtin())
	out := &lockedBuffer{buf: bytes.Buffer{}, mu: sync.Mutex{}}
	log := zerolog.New(out)

	require.NoError(t, LinkListenBrainz(t.Context(), db, creds, secrets.New(lbToken), lbUser))
	require.NoError(t, LinkLastfm(t.Context(), db, creds, secrets.New(fmAccount.Key), secrets.New(fmAccount.Secret),
		secrets.New(fmAccount.Session), fmAccount.User))

	// The fakes answer in memory, whichever of them a request names.
	client := &http.Client{Transport: routeTransport{lb: lb.Client(), fm: fm.Client(), lbURL: lb.URL()}}

	return &rig{
		deps: &Deps{
			Store: db, Settings: cfg, HTTP: client, Log: &log,
			Secrets:   func(context.Context) (secrets.Store, error) { return creds, nil },
			Endpoints: Endpoints{ListenBrainz: lb.URL(), Lastfm: fm.URL()},
		},
		creds: creds, lb: lb, fm: fm, cfg: cfg, log: out,
	}
}

// routeTransport hands each request to the in-memory client of the fake it names.
type routeTransport struct {
	// lb reaches the fake ListenBrainz.
	lb *http.Client
	// fm reaches the fake Last.fm.
	fm *http.Client
	// lbURL is the fake ListenBrainz's address.
	lbURL string
}

// RoundTrip sends req to the fake whose address it names.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the fake's response.
//   - error: the fake's failure.
func (r routeTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if "http://"+req.URL.Host == r.lbURL {
		return r.lb.Transport.RoundTrip(req)
	}

	return r.fm.Transport.RoundTrip(req)
}

// set changes a setting.
//
// Parameters:
//   - t: the test.
//   - key: the setting.
//   - value: its new value.
func (r *rig) set(t *testing.T, key, value string) {
	t.Helper()

	_, err := r.cfg.Set(t.Context(), key, []string{value})
	require.NoError(t, err)
}

// queued returns how many plays wait for service.
//
// Parameters:
//   - t: the test.
//   - service: the service.
//
// Returns:
//   - int: the count.
func (r *rig) queued(t *testing.T, service string) int {
	t.Helper()

	var count int
	require.NoError(t, r.deps.Store.Read().QueryRowContext(t.Context(),
		`SELECT count(*) FROM scrobble_queue WHERE service = ?`, service).Scan(&count))

	return count
}

// mustAdd queues a play for service, due at now, and fails the test when it cannot.
//
// Parameters:
//   - t: the test.
//   - q: the queue.
//   - service: where the play goes.
//   - ev: the play's count event.
//   - now: the current time.
func mustAdd(t *testing.T, q *queue, service string, ev *event, now time.Time) {
	t.Helper()

	_, err := q.add(t.Context(), service, ev, now)
	require.NoError(t, err)
}

// counted returns a count event of track that started at.
//
// Parameters:
//   - track: the track.
//   - at: when the play started.
//
// Returns:
//   - event: the event.
func counted(track Track, at time.Time) event {
	return event{at: at, track: track, stream: "", position: 0, entry: 0, kind: eventCounted}
}

// angel is a local track of known length with its tags.
var angel = Track{
	Source: "local", Ref: "/music/angel.flac", Artist: "Massive Attack", Title: "Angel", Album: "Mezzanine",
	Length: 6*time.Minute + 19*time.Second, Radio: false,
}

// entry returns a queue entry of a local track.
//
// Parameters:
//   - id: the entry ID.
//   - title: the title.
//   - length: the track's length, or 0 when unknown.
//
// Returns:
//   - playback.Entry: the entry.
func entry(id uint64, title string, length time.Duration) playback.Entry {
	return playback.Entry{ID: id, Item: playback.Item{
		Source: "local", Ref: "/music/" + title + ".flac", Title: title, Artist: "Massive Attack",
		Album: "Mezzanine", Format: playback.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0},
		Year: 1998, Duration: length,
	}}
}

// station returns a queue entry of a radio station.
//
// Parameters:
//   - id: the entry ID.
//
// Returns:
//   - playback.Entry: the entry.
func station(id uint64) playback.Entry {
	return playback.Entry{ID: id, Item: playback.Item{
		Source: "radio", Ref: "https://radio.example/stream", Title: "Groove Salad", Artist: "", Album: "",
		Format: playback.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}, Year: 0, Duration: 0,
	}}
}
