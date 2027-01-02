// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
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
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// navidrome is a fake Subsonic server that records each scrobble call and has one song, Angel.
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
		case r.URL.Path == "/rest/getSong" && query.Get("id") == navidromeSong:
			_, _ = io.WriteString(w, `{"subsonic-response":{"status":"ok","song":{"id":"song-1","title":"Angel"}}}`)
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
//   - []url.Values: the calls' IDs, submissions, and times.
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
		Kind: "subsonic", Name: "den", URL: fake.server.URL, User: "nick", Server: "navidrome", InSearch: true,
	}, auth.Fields())

	connect(t, r)

	_, err := r.players.Lookup(acct.Key())
	require.NoError(t, err, "the server plays")

	return acct, acct.Key()
}

// connect connects the sources as gofi does at startup, which replaces the players of an edited source. It
// sends the servers no request.
//
// Parameters:
//   - t: the test.
//   - r: the rig.
func connect(t *testing.T, r *rig) {
	t.Helper()

	open := func(context.Context) (secrets.Store, error) { return r.creds, nil }
	log := zerolog.Nop()
	connector := manager.NewConnector(map[string]accounts.Kind{accounts.KindSubsonic: subsonic.Kind{}})
	connector.Start(t.Context(), r.deps.Store, open, r.players, r.deps.HTTP, &log)
}

// TestServerReports covers a music server's own tracks.
//
// The server hears of a play that starts, and of the play that counts, with the time it started,
// after which the play leaves the queue. A local track goes to no server, and the stop of a play
// sends a Subsonic server nothing.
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

// TestServerNotConnected covers a server gofi has not connected.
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
	// errs holds the result of each report, in order, past the end of which a report succeeds.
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
	send := serverSender{server: server, library: 0}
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

// TestServerSenderLibrary covers the plays of a source that was edited to another library. A play streamed before
// the edit is dropped, and the server hears of neither its start nor its stop, even when it started later. A play
// streamed since is sent.
func TestServerSenderLibrary(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.December, 30, 12, 0, 0, 0, time.UTC)
	server := &reporter{errs: nil, refs: nil}
	send := serverSender{server: server, library: 2}

	track := scrobble.Track{
		Source: "subsonic:3", Ref: "before", Artist: "", Title: "T", Album: "", Length: 0, Radio: false,
	}
	before := scrobble.Play{At: at.Add(time.Minute), Track: track, Revision: 1}

	track.Ref = "after"
	after := scrobble.Play{At: at, Track: track, Revision: 2}

	outcomes, err := send.Submit(t.Context(), []scrobble.Play{before, after})
	require.NoError(t, err)
	assert.Equal(t, []scrobble.Outcome{scrobble.OutcomeDropped, scrobble.OutcomeSent}, outcomes)

	for _, play := range []scrobble.Play{before, after} {
		require.NoError(t, send.Playing(t.Context(), &play))
		require.NoError(t, send.stopped(t.Context(), &play, time.Minute))
	}

	assert.Equal(t, []string{"after", "after", "after"}, server.refs)
}

// TestServerEdited covers a source that is signed in to on another server as another user while a play waits.
//
// Until gofi connects to the new server, a play goes to the server it played from, which is the one before.
// Once it is connected, a play that waits from before the sign-in is dropped, since it is the first user's. A play
// that starts later from a stream of the first server is dropped too. A play from the new server goes to it.
func TestServerEdited(t *testing.T) {
	t.Parallel()

	lb, fm := fakes(t)
	r := newRig(t, lb, fm)
	r.deps.HTTP = httpx.NewClient()
	r.set(t, settings.ListenBrainzKey, "false")
	r.set(t, settings.LastfmKey, "false")

	first, second := newNavidrome(t), newNavidrome(t)
	acct, key := addNavidrome(t, r, first)
	song := scrobble.Track{Source: key, Ref: navidromeSong, Artist: "", Title: "Angel", Album: "", Length: 0, Radio: false}

	d := newDispatcher(r.deps)
	waiting := counted(song, time.Now().Add(-time.Hour))
	mustAdd(t, d.queue, key, &waiting, time.Now())

	auth := api.APIKeyAuth(secrets.New(navidromeKey))

	edited, err := accounts.RecordAgain(t.Context(), r.deps.Store, r.creds, subsonic.Kind{}, &acct, &signin.Result{
		Secrets: auth.Fields(), Extra: nil, Name: "", URL: second.server.URL,
		User: "ann", Software: "", Summary: "", Albums: 0,
	})
	require.NoError(t, err)

	sender, err := d.resolve.server(t.Context(), key)
	require.NoError(t, err)
	assert.Zero(t, sender.library, "the first server never goes with the new library's revision")

	d.playing(t.Context(), &event{at: waiting.at, track: song, position: 0, kind: eventStarted})
	assert.Len(t, first.scrobbles(), 1)

	connect(t, r)
	d.flush(t.Context())
	assert.Zero(t, r.queued(t, key))
	assert.Empty(t, second.scrobbles(), "the first user's play")

	d.handle(t.Context(), []event{counted(song, time.Now())})
	assert.Zero(t, r.queued(t, key))
	assert.Empty(t, second.scrobbles(), "a stream of the first server")

	played := counted(song, time.Now())
	played.revision = edited.Revision

	d.handle(t.Context(), []event{played})
	assert.Zero(t, r.queued(t, key))
	assert.Len(t, second.scrobbles(), 1)
	assert.Len(t, first.scrobbles(), 1)
}
