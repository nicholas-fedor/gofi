// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package dispatch

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/accountstest"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// navidrome is a fake Subsonic server that records each scrobble call and has one song.
type navidrome struct {
	// server is the HTTP server.
	server *httptest.Server
	// calls lists the query of each scrobble call, in order.
	calls []url.Values
	// mu guards calls.
	mu sync.Mutex
}

// Fake Subsonic server details.
const (
	// navidromeKey is the API key the fake takes.
	navidromeKey = "nd-key-SECRET-5555"
	// navidromeSong is the ID of the fake's one song.
	navidromeSong = "song-1"
)

// newNavidrome starts the fake, closed when the test ends.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *navidrome: the fake.
func newNavidrome(t *testing.T) *navidrome {
	t.Helper()

	fake := &navidrome{server: nil, calls: nil, mu: sync.Mutex{}}

	fake.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()

		switch {
		case query.Get("apiKey") != navidromeKey:
			_, _ = io.WriteString(w, `{"subsonic-response":{"status":"failed","error":{"code":40,"message":"Wrong"}}}`)
		case r.URL.Path != "/rest/scrobble":
			http.NotFound(w, r)
		case query.Get("id") != navidromeSong:
			fake.record(query)
			_, _ = io.WriteString(w, `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"Not found"}}}`)
		default:
			fake.record(query)
			_, _ = io.WriteString(w, `{"subsonic-response":{"status":"ok","version":"1.16.1"}}`)
		}
	}))
	t.Cleanup(fake.server.Close)

	return fake
}

// record keeps a scrobble call's query.
//
// Parameters:
//   - query: the query.
func (n *navidrome) record(query url.Values) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.calls = append(n.calls, url.Values{"id": query["id"], "submission": query["submission"], "time": query["time"]})
}

// scrobbles returns the recorded scrobble calls.
//
// Returns:
//   - []url.Values: the calls' IDs, submissions and times.
func (n *navidrome) scrobbles() []url.Values {
	n.mu.Lock()
	defer n.mu.Unlock()

	return append([]url.Values(nil), n.calls...)
}

// addNavidrome adds the fake as a source and returns its source key. The source is connected as
// gofi connects its sources at startup.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
//   - fake: the fake.
//
// Returns:
//   - accounts.Account: the source.
//   - string: its key.
func addNavidrome(t *testing.T, r *rig, fake *navidrome) (accounts.Account, string) {
	t.Helper()

	auth := api.APIKeyAuth(secrets.New(navidromeKey))

	acct := accountstest.Add(t, r.deps.Store, r.creds, &accounts.Account{
		Kind: "subsonic", Name: "den", URL: fake.server.URL, Server: "navidrome", InSearch: true,
	}, auth.Fields())

	// The server connects without a request, as gofi connects its sources at startup.
	open := func(context.Context) (secrets.Store, error) { return r.creds, nil }
	log := zerolog.Nop()
	connector := manager.NewConnector(map[string]accounts.Kind{accounts.KindSubsonic: subsonic.Kind{}})
	connector.Start(t.Context(), r.deps.Store, open, r.players, r.deps.HTTP, &log)

	_, err := r.players.Lookup(acct.Key())
	require.NoError(t, err, "the server plays")

	return acct, acct.Key()
}

// TestServerReports covers a music server's own tracks. The server hears of a play that starts.
// Then it hears of the play that counts, with the time it started, and the play leaves the
// queue. A local track goes to no server. The stop of a play sends a Subsonic server nothing.
func TestServerReports(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.deps.HTTP = httpx.NewClient()
	r.set(t, settings.ListenBrainzKey, "false")
	r.set(t, settings.LastfmKey, "false")

	fake := newNavidrome(t)
	_, key := addNavidrome(t, r, fake)
	song := scrobble.Track{
		Source: key, Ref: navidromeSong, Artist: "Massive Attack", Title: "Angel", Album: "",
		Length: time.Minute, Radio: false,
	}
	at := time.Now().Add(-time.Hour).Truncate(time.Second)

	d := newDispatcher(r.deps)
	d.handle(t.Context(), []event{
		{at: at, track: song, position: 0, kind: eventStarted},
		counted(song, at),
		{at: at, track: song, position: time.Minute, kind: eventStopped},
		counted(angel, at),
	})

	assert.Equal(t, []url.Values{
		{"id": {navidromeSong}, "submission": {"false"}, "time": nil},
		{"id": {navidromeSong}, "submission": {"true"}, "time": {strconv.FormatInt(at.UnixMilli(), 10)}},
	}, fake.scrobbles())
	assert.Zero(t, r.queued(t, key))
}

// TestServerGone covers plays that cannot be sent to their server. The plays of an unknown track
// and of a removed server are dropped and logged. Turning the servers off stops plays from being
// queued for them.
func TestServerGone(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.deps.HTTP = httpx.NewClient()
	r.set(t, settings.ListenBrainzKey, "false")
	r.set(t, settings.LastfmKey, "false")

	fake := newNavidrome(t)
	acct, key := addNavidrome(t, r, fake)
	missing := scrobble.Track{Source: key, Ref: "song-9", Artist: "", Title: "Gone", Album: "", Length: 0, Radio: false}

	d := newDispatcher(r.deps)
	d.handle(t.Context(), []event{counted(missing, time.Now())})
	assert.Zero(t, r.queued(t, key), "the server does not have the track")

	require.NoError(t, accounts.Remove(t.Context(), r.deps.Store, r.creds, &acct))

	play := counted(missing, time.Now())
	mustAdd(t, d.queue, key, &play, time.Now())
	d.flush(t.Context())
	assert.Zero(t, r.queued(t, key), "a removed server's plays are dropped")
	assert.Equal(t, 2, strings.Count(r.log.String(), "dropped scrobbles the service refused"))

	r.set(t, settings.ScrobbleServersKey, "false")
	d.handle(t.Context(), []event{counted(missing, time.Now())})
	assert.Zero(t, r.queued(t, key))
}

// TestServerNotConnected covers a server gofi has not connected, as one that was down at startup:
// its plays wait for it.
func TestServerNotConnected(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.deps.HTTP = httpx.NewClient()
	r.set(t, settings.ListenBrainzKey, "false")
	r.set(t, settings.LastfmKey, "false")

	fake := newNavidrome(t)
	_, key := addNavidrome(t, r, fake)

	r.deps.Players = source.NewRegistry()

	song := scrobble.Track{Source: key, Ref: navidromeSong, Artist: "", Title: "Angel", Album: "", Length: 0, Radio: false}
	newDispatcher(r.deps).handle(t.Context(), []event{counted(song, time.Now())})

	assert.Equal(t, []int{1}, attempts(t, r, key))
	assert.Empty(t, fake.scrobbles())
	assert.Contains(t, r.log.String(), "scrobbling failed")
}

// reporter is a music server whose play reports fail with the errors it is given, one per
// report, and that records the refs it was told of.
type reporter struct {
	// errs holds the result of each report, in order. A report past the end succeeds.
	errs []error
	// refs holds the refs reported, in order.
	refs []string
}

// errDown is a server's failure to answer.
var errDown = errors.New("server down")

// ReportPlayed records a play.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - error: the next error, or nil.
func (r *reporter) ReportPlayed(_ context.Context, play *source.Play) error {
	return r.next(play)
}

// ReportPlaying records a start.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - error: the next error, or nil.
func (r *reporter) ReportPlaying(_ context.Context, play *source.Play) error {
	return r.next(play)
}

// ReportStopped records a stop.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - error: the next error, or nil.
func (r *reporter) ReportStopped(_ context.Context, play *source.Play) error {
	return r.next(play)
}

// next records a report and returns its result.
//
// Parameters:
//   - play: the play.
//
// Returns:
//   - error: the next error, or nil.
func (r *reporter) next(play *source.Play) error {
	r.refs = append(r.refs, play.Ref)

	if len(r.errs) == 0 {
		return nil
	}

	err := r.errs[0]
	r.errs = r.errs[1:]

	return err
}

// TestServerSender covers a batch of plays to a server. A track it does not have is dropped. The
// first other failure ends the batch and stands for the plays left.
func TestServerSender(t *testing.T) {
	t.Parallel()

	server := &reporter{errs: []error{nil, fmt.Errorf("%w: gone", source.ErrUnknownTrack), errDown}, refs: nil}
	send := serverSender{server: server}
	plays := make([]scrobble.Play, 4)

	for i := range plays {
		plays[i] = scrobble.Play{At: time.Now(), Track: scrobble.Track{
			Source: "subsonic:3", Ref: strconv.Itoa(i), Artist: "", Title: "T",
			Album: "", Length: 0, Radio: false,
		}}
	}

	outcomes, err := send.Submit(t.Context(), plays)
	require.ErrorIs(t, err, errDown)
	assert.Equal(t, []scrobble.Outcome{scrobble.OutcomeSent, scrobble.OutcomeDropped}, outcomes)
	assert.Equal(t, []string{"0", "1", "2"}, server.refs, "the batch ends at the failure")

	require.NoError(t, send.Playing(t.Context(), &plays[0]))
	require.NoError(t, send.stopped(t.Context(), &plays[0], time.Minute))
}
