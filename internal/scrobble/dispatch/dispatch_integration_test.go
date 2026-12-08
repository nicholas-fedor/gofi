// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/listenbrainztest"
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/scrobble/dispatch"
	"github.com/nicholas-fedor/gofi/internal/scrobble/lastfm"
	"github.com/nicholas-fedor/gofi/internal/scrobble/listenbrainz"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/secrets/secretstest"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// subscription is a controller whose snapshots the test sends.
type subscription chan playback.State

// syncBuffer is a log destination that goroutines may write to while the test reads it.
type syncBuffer struct {
	// buf holds what was written.
	buf bytes.Buffer
	// mu guards the buffer.
	mu sync.Mutex
}

// routes hands requests for the fakes to them in memory, and refuses every other host as an
// unreachable server does.
type routes map[string]http.RoundTripper

// The credentials of the test, distinctive so they can be looked for anywhere.
const (
	// leakToken is the ListenBrainz token.
	leakToken = "lbtoken-LEAK-a1b2c3"
	// leakServerKey is the music server's API key, which Subsonic calls carry in their query.
	leakServerKey = "ndkey-LEAK-d4e5f6"
)

// leakAccount is the Last.fm API account and user.
var leakAccount = lastfmtest.Account{
	Key: "fmkey-LEAK-g7h8", Secret: "fmsecret-LEAK-i9j0", User: "nick", Session: "fmsession-LEAK-k1l2",
}

// errRefused is how the unreachable server fails.
var errRefused = errors.New("connection refused")

// Subscribe returns the channel.
//
// Returns:
//   - <-chan playback.State: the snapshots.
//   - error: always nil.
func (s subscription) Subscribe(context.Context) (<-chan playback.State, error) {
	return s, nil
}

// Write appends to the buffer.
//
// Parameters:
//   - p: the bytes.
//
// Returns:
//   - int: how many were written.
//   - error: always nil.
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

// String returns what was written.
//
// Returns:
//   - string: the text.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}

// RoundTrip sends req to the fake whose host it names, or refuses it.
//
// Parameters:
//   - req: the request.
//
// Returns:
//   - *http.Response: the fake's response.
//   - error: a refused connection for any other host.
func (r routes) RoundTrip(req *http.Request) (*http.Response, error) {
	next, ok := r[req.URL.Host]
	if !ok {
		return nil, errRefused
	}

	return next.RoundTrip(req)
}

// host returns the host of an address.
//
// Parameters:
//   - address: the address, such as http://127.0.0.1:4242/2.0/.
//
// Returns:
//   - string: the host and port.
func host(address string) string {
	rest := strings.TrimPrefix(address, "http://")
	before, _, _ := strings.Cut(rest, "/")

	return before
}

// play plays an entry from its start for d, a snapshot each second.
//
// Parameters:
//   - states: the subscription.
//   - queued: the queue.
//   - id: the entry ID.
//   - d: how long it plays.
func play(states subscription, queued []queue.Entry, id uint64, d time.Duration) {
	st := playback.State{Queue: queued, Current: id, Status: playback.StatusPlaying, Volume: 1}

	for range d / time.Second {
		states <- st

		time.Sleep(time.Second)

		st.Position += time.Second
	}

	states <- st
}

// link links a service through its sign-in, taking each step until the last, such as the page a
// Last.fm sign-in shows first.
//
// Parameters:
//   - t: the test.
//   - db: the database.
//   - creds: the secrets store.
//   - services: the services.
//   - client: reaches the fakes.
//   - name: the service's name.
//   - method: the sign-in method.
//   - given: the method's secret fields.
func link(
	t *testing.T, db *store.Store, creds secrets.Store, services scrobble.Services, client *http.Client,
	name, method string, given map[string]secrets.Secret,
) {
	t.Helper()

	service, err := services.Named(name)
	require.NoError(t, err)

	flow, err := service.Begin(t.Context(), method, &signin.Inputs{Text: nil, Secrets: given}, client)
	require.NoError(t, err)

	defer func() { _ = flow.Close() }()

	for {
		step, nextErr := flow.Next(t.Context())
		require.NoError(t, nextErr)

		if done, ok := step.(signin.Done); ok {
			require.NoError(t, scrobble.Link(t.Context(), db, creds, service, &done.Result))

			return
		}
	}
}

// TestSecretsNeverLeak covers the credentials of a run in which each service fails at least
// once:
//   - ListenBrainz is busy.
//   - Last.fm refuses the session.
//   - the music server cannot be reached by a URL whose query holds its API key.
//
// The credentials appear nowhere in the database files, the write-ahead log among them. They
// appear nowhere in the log, the status or the report the TUI shows. The plays and the failures
// do appear.
func TestSecretsNeverLeak(t *testing.T) {
	t.Parallel()

	lb := listenbrainztest.New(t, leakToken, "nick")
	fm := lastfmtest.New(t, leakAccount)

	synctest.Test(t, func(t *testing.T) {
		ctx := t.Context()
		dir := t.TempDir()

		db, err := store.Open(ctx, filepath.Join(dir, "gofi.db"), store.Options{Migrations: nil})
		require.NoError(t, err)

		t.Cleanup(func() { _ = db.Close() })

		creds := secretstest.NewMemory()
		client := &http.Client{Transport: routes{host(lb.URL()): lb.Client().Transport, host(fm.URL()): fm.Client().Transport}}
		services := scrobble.Services{listenbrainz.NewService(lb.URL()), lastfm.NewService(fm.URL())}

		fm.AllowAll()
		link(t, db, creds, services, client, scrobble.ListenBrainz, scrobble.MethodToken,
			map[string]secrets.Secret{scrobble.FieldToken: secrets.New(leakToken)})
		link(t, db, creds, services, client, scrobble.Lastfm, scrobble.MethodAPIAccount, map[string]secrets.Secret{
			scrobble.FieldAPIKey: secrets.New(leakAccount.Key), scrobble.FieldSharedSecret: secrets.New(leakAccount.Secret),
		})

		auth := api.APIKeyAuth(secrets.New(leakServerKey))
		acct := accountstest.Add(t, db, creds, &accounts.Account{
			Kind: accounts.KindSubsonic, Name: "den", URL: "http://navidrome.invalid", Server: "navidrome",
			InSearch: true,
		}, auth.Fields())

		// The server connects without a request, as gofi connects its sources at startup. Its
		// reports then fail against an address that cannot be reached.
		players := source.NewRegistry()
		open := func(context.Context) (secrets.Store, error) { return creds, nil }
		nop := zerolog.Nop()
		connector := manager.NewConnector(map[string]accounts.Kind{accounts.KindSubsonic: subsonic.Kind{}})
		connector.Start(ctx, db, open, players, client, &nop)

		_, err = players.Lookup(acct.Key())
		require.NoError(t, err, "the server plays")

		lb.Fail(http.StatusServiceUnavailable)
		fm.Fail(9, 9)

		out := &syncBuffer{buf: bytes.Buffer{}, mu: sync.Mutex{}}
		log := zerolog.New(out)
		states := make(subscription)
		done := make(chan struct{})
		var (
			reported scrobble.Report
			mu       sync.Mutex
		)

		keep := func(report scrobble.Report) {
			mu.Lock()
			defer mu.Unlock()

			reported = report
		}

		// The holder already has the store, which the scrobbler gets without unlocking one.
		run := dispatch.Start(ctx, states, &dispatch.Deps{
			Store: db, Settings: settings.New(db, settings.Builtin()), Log: &log, Players: players,
			Secrets:  secrets.NewHolder(creds, nil, nil),
			HTTP:     client,
			Services: services, Report: keep,
		}, nil)

		go func() {
			run()
			close(done)
		}()

		queued := []queue.Entry{
			{ID: 1, Item: queue.Item{
				Source: acct.Key(), Ref: "song-1", Title: "Angel", Artist: "Massive Attack",
				Album: "Mezzanine", Duration: 40 * time.Second,
			}},
			{ID: 2, Item: queue.Item{
				Source: "local", Ref: "/music/teardrop.flac", Title: "Teardrop",
				Artist: "Massive Attack", Album: "Mezzanine", Duration: 40 * time.Second,
			}},
		}

		play(states, queued, 1, 35*time.Second)
		play(states, queued, 2, 35*time.Second)
		synctest.Wait()
		close(states)
		<-done

		statuses, err := scrobble.Statuses(ctx, db, services)
		require.NoError(t, err)

		files, err := filepath.Glob(filepath.Join(dir, "gofi.db*"))
		require.NoError(t, err)

		var stored []byte

		for _, file := range files {
			data, readErr := os.ReadFile(file)
			require.NoError(t, readErr)

			stored = append(stored, data...)
		}

		logged := out.String()
		mu.Lock()
		report := reported
		mu.Unlock()

		assert.Contains(t, string(stored), "Teardrop", "the database files hold the queued plays")
		assert.Contains(t, logged, "scrobbling failed", "the failures were logged")
		assert.NotContains(t, logged, "scrobbling stopped", "the scrobbler ran until its plays ended")
		assert.Contains(t, logged, "navidrome.invalid", "the server's failure names its address")
		assert.Positive(t, statuses[1].Queued, "the plays Last.fm refused wait")
		assert.Equal(t, statuses[1].Queued, report.Services[1].Queued, "the report counts the plays that wait")

		for _, secret := range []string{
			leakToken, leakServerKey, leakAccount.Key, leakAccount.Secret, leakAccount.Session,
		} {
			assert.NotContains(t, string(stored), secret, "a credential in the database files")
			assert.NotContains(t, logged, secret, "a credential in the log")
			assert.NotContains(t, fmt.Sprintf("%+v", statuses), secret, "a credential in the status")
			assert.NotContains(t, fmt.Sprintf("%+v", report), secret, "a credential in the report")
		}
	})
}
