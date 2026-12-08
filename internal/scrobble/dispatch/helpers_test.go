// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"bytes"
	"context"
	"net/http"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/playback"
	playqueue "github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/scrobble/queue"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// lockedBuffer is a log destination that goroutines may write to while the test reads it.
type lockedBuffer struct {
	// buf holds what was written.
	buf bytes.Buffer
	// mu guards the buffer.
	mu sync.Mutex
}

// rig is a dispatcher's world: a database, settings, secrets, fakes of both services and a
// log, with both services linked.
type rig struct {
	// deps is what the scrobbler gets.
	deps *Deps
	// players is the registry of the servers the test connects, where the scrobbler looks their
	// players up.
	players *source.Registry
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

// linkListenBrainz links ListenBrainz through [scrobble.Link] with a token, as a sign-in ListenBrainz took.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - token: the user token.
//   - user: the token's account.
//
// Returns:
//   - error: the secrets or database failure.
func linkListenBrainz(ctx context.Context, db *store.Store, creds secrets.Store, token secrets.Secret, user string) error {
	service, err := builtin.Named(scrobble.ListenBrainz)
	if err != nil {
		return err
	}

	return scrobble.Link(ctx, db, creds, service, &signin.Result{
		Secrets: map[string]secrets.Secret{service.Items()[0]: token},
		Extra:   nil, Name: "", URL: "", User: user, Software: "", Summary: "", Albums: 0,
	})
}

// linkLastfm links Last.fm through [scrobble.Link] with an API account and a session key, as a sign-in
// Last.fm took.
//
// Parameters:
//   - ctx: bounds the writes.
//   - db: the database.
//   - creds: the secrets store.
//   - key: the API key.
//   - secret: the shared secret.
//   - session: the session key.
//   - user: the session's account.
//
// Returns:
//   - error: the secrets or database failure.
func linkLastfm(
	ctx context.Context, db *store.Store, creds secrets.Store, key, secret, session secrets.Secret, user string,
) error {
	service, err := builtin.Named(scrobble.Lastfm)
	if err != nil {
		return err
	}

	items := service.Items()

	return scrobble.Link(ctx, db, creds, service, &signin.Result{
		Secrets: map[string]secrets.Secret{items[0]: key, items[1]: secret, items[2]: session},
		Extra:   nil, Name: "", URL: "", User: user, Software: "", Summary: "", Albums: 0,
	})
}

// builtin are ListenBrainz and Last.fm on their own API roots.
var builtin = scrobble.Services{listenbrainz.NewService(listenbrainz.DefaultURL), lastfm.NewService(lastfm.DefaultURL)}

// named returns ListenBrainz or Last.fm by name.
//
// Parameters:
//   - t: the test.
//   - name: the service's name.
//
// Returns:
//   - Service: the service.
func named(t *testing.T, name string) scrobble.Service {
	t.Helper()

	service, err := builtin.Named(name)
	require.NoError(t, err)

	return service
}

// newRig returns a world with both services linked to fakes. Its requests go to the fakes
// through in-memory clients, which lets the rig work in a synctest bubble. It must be made in the
// bubble. The fakes' servers come from fakes made outside it.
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

	require.NoError(t, linkListenBrainz(t.Context(), db, creds, secrets.New(lbToken), lbUser))
	require.NoError(t, linkLastfm(t.Context(), db, creds, secrets.New(fmAccount.Key), secrets.New(fmAccount.Secret),
		secrets.New(fmAccount.Session), fmAccount.User))

	// The fakes answer in memory, whichever of them a request names.
	client := &http.Client{Transport: routeTransport{lb: lb.Client(), fm: fm.Client(), lbURL: lb.URL()}}

	players := source.NewRegistry()

	return &rig{
		deps: &Deps{
			Store: db, Settings: cfg, HTTP: client, Log: &log, Players: players,
			Secrets:  secrets.NewHolder(creds, nil, nil),
			Services: scrobble.Services{listenbrainz.NewService(lb.URL()), lastfm.NewService(fm.URL())},
		},
		players: players, creds: creds, lb: lb, fm: fm, cfg: cfg, log: out,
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
func mustAdd(t *testing.T, q *queue.Queue, service string, ev *event, now time.Time) {
	t.Helper()

	_, err := q.Add(t.Context(), &queue.Entry{
		At: ev.at, Service: service, Artist: ev.track.Artist, Title: ev.track.Title, Album: ev.track.Album,
		Ref: ev.track.Ref, Length: ev.track.Length, ID: 0, Attempts: 0,
	}, now)
	require.NoError(t, err)
}

// queueEntry returns a queued play of angel.
//
// Parameters:
//   - service: where the play goes.
//   - at: when the play started.
//   - id: the play's row.
//   - attempts: how many submissions failed.
//
// Returns:
//   - queue.Entry: the play.
func queueEntry(service string, at time.Time, id int64, attempts int) queue.Entry {
	return queue.Entry{
		At: at, Service: service, Artist: angel.Artist, Title: angel.Title, Album: angel.Album, Ref: angel.Ref,
		Length: angel.Length, ID: id, Attempts: attempts,
	}
}

// counted returns a count event of track that started at.
//
// Parameters:
//   - track: the track.
//   - at: when the play started.
//
// Returns:
//   - event: the event.
func counted(track scrobble.Track, at time.Time) event {
	return event{at: at, track: track, stream: "", position: 0, entry: 0, kind: eventCounted}
}

// angel is a local track of known length with its tags.
var angel = scrobble.Track{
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
//   - playqueue.Entry: the entry.
func entry(id uint64, title string, length time.Duration) playqueue.Entry {
	return playqueue.Entry{ID: id, Item: playqueue.Item{
		Source: "local", Ref: "/music/" + title + ".flac", Title: title, Artist: "Massive Attack",
		Album: "Mezzanine", Format: audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0},
		Year: 1998, Duration: length,
	}}
}

// station returns a queue entry of a radio station.
//
// Parameters:
//   - id: the entry ID.
//
// Returns:
//   - playqueue.Entry: the entry.
func station(id uint64) playqueue.Entry {
	return playqueue.Entry{ID: id, Item: playqueue.Item{
		Source: "radio", Ref: "https://radio.example/stream", Title: "Groove Salad", Artist: "", Album: "",
		Format: audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}, Year: 0, Duration: 0,
	}}
}

// player feeds snapshots of a queue to a watch in a synctest bubble, as the controller would,
// and reads back the events.
type player struct {
	// states is the subscription the watch reads.
	states chan playback.State
	// box receives the watch's events.
	box *mailbox
	// st is the snapshot shown next.
	st playback.State
}

// second is the time between two snapshots of a playing track.
const second = time.Second

// newPlayer starts a watch of a queue in the test's bubble, stopped when the test ends.
//
// Parameters:
//   - t: the test, in a synctest bubble.
//   - queued: the queue.
//
// Returns:
//   - *player: the player, with nothing current.
func newPlayer(t *testing.T, queued ...playqueue.Entry) *player {
	t.Helper()

	p := &player{states: make(chan playback.State), box: newMailbox(), st: playback.State{Queue: queued, Volume: 1}}

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		watch(ctx, p.states, p.box)
		close(done)
	}()

	t.Cleanup(func() {
		cancel()
		<-done
	})

	return p
}

// events returns what happened since the last call, as each event's kind and track title.
//
// Returns:
//   - []string: the events, such as counted Angel.
func (p *player) events() []string {
	taken, _ := p.box.take()

	names := make([]string, 0, len(taken))
	for _, ev := range taken {
		names = append(names, map[eventKind]string{
			eventStarted: "started", eventCounted: "counted", eventStopped: "stopped",
		}[ev.kind]+" "+ev.track.Title)
	}

	return names
}

// pause pauses, and keeps showing the paused track for a time.
//
// Parameters:
//   - d: how long the pause lasts.
func (p *player) pause(d time.Duration) {
	p.st.Status = playback.StatusPaused
	p.show()

	for range d / second {
		time.Sleep(second)
		p.show()
	}
}

// play plays for d, with a snapshot after each tick. A track that was not playing shows as
// playing at once, as the controller publishes a snapshot when it resumes.
//
// Parameters:
//   - d: how long to play.
//   - tick: the time between snapshots.
func (p *player) play(d, tick time.Duration) {
	if p.st.Status != playback.StatusPlaying {
		p.st.Status = playback.StatusPlaying
		p.show()
	}

	for range d / tick {
		time.Sleep(tick)
		p.st.Position += tick
		p.show()
	}
}

// seek moves the position at once.
//
// Parameters:
//   - to: the new position.
func (p *player) seek(to time.Duration) {
	time.Sleep(10 * time.Millisecond)
	p.st.Position = to
	p.show()
}

// show sends the snapshot and waits for the watch to take it in.
func (p *player) show() {
	p.st.Version++
	p.states <- p.st

	synctest.Wait()
}

// start makes an entry current at its start, in status, as playing it or going to it does.
//
// Parameters:
//   - id: the entry ID.
//   - status: the transport status.
func (p *player) start(id uint64, status playback.Status) {
	p.st.Current, p.st.Position, p.st.Status, p.st.Duration = id, 0, status, 0
	p.show()
}
