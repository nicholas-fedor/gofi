// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"context"
	"os"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/godbus/dbus/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/bustest"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/desktop/bus"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/followers"
	playbackmocks "github.com/nicholas-fedor/gofi/internal/playback/mocks"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// fakeCovers is the art cache in the tests. Its find function returns the files of the covers it
// keeps, and its stored channel receives once it stores a cover.
type fakeCovers struct {
	// find returns the file of an album's cover.
	find func(from source.Origin, album string) (string, bool)
	// stored receives once a cover is stored.
	stored chan struct{}
}

// coverPath is where the fake finder says the art cache keeps the cover of Miles Davis's Kind
// of Blue.
const coverPath = "/cache/gofi/art/cover one.png"

// coverAlbum is the album ref whose cover the fake finder knows.
const coverAlbum = "Miles Davis\x1fKind of Blue"

// TestMain runs the tests away from the real home directory and the desktop's session bus.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// TestFollowSignals covers the signals clients receive as snapshots arrive.
//
// PropertiesChanged has the properties that changed and never the position. Seeked comes when the
// controller counts a seek. A snapshot that only moves the position sends no signal, and the next
// signal belongs to the snapshot after it.
func TestFollowSignals(t *testing.T) {
	t.Parallel()

	f := startPlayer(t, song(playback.StatusPaused, 10*time.Second))

	playing := song(playback.StatusPlaying, 10*time.Second)
	playing.Volume, playing.Shuffle, playing.Repeat = 0.75, true, queue.RepeatOne
	f.push(playing)

	sig := f.signal(t)
	assert.Equal(t, ifaceProps+".PropertiesChanged", sig.Name)
	require.Len(t, sig.Body, 3)
	assert.Equal(t, ifacePlayer, sig.Body[0])
	assert.Equal(t, map[string]dbus.Variant{
		"PlaybackStatus": dbus.MakeVariant("Playing"),
		"Volume":         dbus.MakeVariant(0.75),
		"Shuffle":        dbus.MakeVariant(true),
		"LoopStatus":     dbus.MakeVariant("Track"),
		"CanGoNext":      dbus.MakeVariant(true),
	}, sig.Body[1], "repeating the track gives Next an entry to play")
	assert.Equal(t, []string{}, sig.Body[2])

	assert.Equal(t, "Playing", f.get(t, ifacePlayer, "PlaybackStatus"), "reads follow the snapshots")

	paused := song(playback.StatusPaused, 10*time.Second)
	paused.Volume, paused.Shuffle, paused.Repeat = 0.75, true, queue.RepeatOne
	f.push(paused)
	f.signal(t)

	f.push(&playback.State{
		Err: nil, StreamTitle: "", Queue: paused.Queue, Stream: audio.Live{}, Version: 4, Current: 7,
		Position: 10 * time.Second, Duration: paused.Duration, Volume: 0.75, Status: playback.StatusPaused,
		Repeat: queue.RepeatOne, Shuffle: true,
	})

	jumped := *paused
	jumped.Position, jumped.Seeks = 4*time.Minute, paused.Seeks+1
	f.push(&jumped)

	sig = f.signal(t)
	assert.Equal(t, ifacePlayer+".Seeked", sig.Name)
	assert.Equal(t, []any{int64(240_000_000)}, sig.Body)
}

// TestFollowStoredCover covers a cover the art cache stores after the entry started. The entry is
// paused, so no snapshot comes, and clients still hear of the cover at once.
func TestFollowStoredCover(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	paused := withAlbum(coverAlbum)
	paused.Status = playback.StatusPaused

	f, ctx := newFixture(t, address, paused)

	var kept atomic.Bool

	covers := fakeCovers{
		find: func(_ source.Origin, album string) (string, bool) {
			return coverPath, kept.Load() && album == coverAlbum
		},
		stored: make(chan struct{}, 1),
	}
	conn := bustest.Dial(t, address)

	go func() {
		f.result = New(nil, f.ctrl, covers, localOrigins(), nil, nil, nopLog()).serve(ctx, conn, f.states)
		close(f.done)
	}()

	t.Cleanup(func() { _ = f.stop(t) })

	f.waitOwner(t, busName)

	// A change the player signals shows it follows the snapshots, so it already told the metadata
	// without the cover.
	louder := *paused
	louder.Volume = 0.9
	f.push(&louder)
	f.signal(t)

	kept.Store(true)
	covers.stored <- struct{}{}

	sig := f.signal(t)
	require.Equal(t, ifaceProps+".PropertiesChanged", sig.Name)
	require.Len(t, sig.Body, 3)

	changed, ok := sig.Body[1].(map[string]dbus.Variant)
	require.True(t, ok)

	meta, ok := changed[propMetadata].Value().(map[string]dbus.Variant)
	require.True(t, ok, "the metadata changed")
	assert.Equal(t, "file:///cache/gofi/art/cover%20one.png", meta[propArtURL].Value())
}

// TestFollowEditedSource covers a source edited to another server while its entry is paused, so no snapshot
// comes. Clients hear at once that the entry has no cover, since the one shown is from the server before.
func TestFollowEditedSource(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	paused := withAlbum(coverAlbum)
	paused.Status = playback.StatusPaused

	f, ctx := newFixture(t, address, paused)
	registry := localOrigins()
	covers := finder(new([]string), 0)
	conn := bustest.Dial(t, address)

	go func() {
		f.result = New(nil, f.ctrl, covers, registry, nil, nil, nopLog()).serve(ctx, conn, f.states)
		close(f.done)
	}()

	t.Cleanup(func() { _ = f.stop(t) })

	f.waitOwner(t, busName)

	// A change the player signals shows it follows the snapshots, so it already told the metadata with the
	// cover.
	louder := *paused
	louder.Volume = 0.9
	f.push(&louder)
	f.signal(t)

	registry.Put(&source.Connection{Key: source.LocalKey, Revision: 1})

	sig := f.signal(t)
	require.Equal(t, ifaceProps+".PropertiesChanged", sig.Name)
	require.Len(t, sig.Body, 3)

	changed, ok := sig.Body[1].(map[string]dbus.Variant)
	require.True(t, ok)

	meta, ok := changed[propMetadata].Value().(map[string]dbus.Variant)
	require.True(t, ok, "the metadata changed")
	assert.NotContains(t, meta, propArtURL)
	assert.Contains(t, meta, "xesam:title", "the rest of the metadata stays")
}

// TestServeReleasesName covers the end of a player. Once its context ends, serve returns and
// the bus name is free again.
func TestServeReleasesName(t *testing.T) {
	t.Parallel()

	f := startPlayer(t, song(playback.StatusPlaying, 0))

	require.NoError(t, f.stop(t))
	assert.False(t, hasOwner(t, f.client, busName))
}

// TestServeInstanceName covers a second gofi on one bus, whose player takes the instance name the
// spec allows and runs on without gofi's own name, which the first keeps. It also covers a third,
// for which no name is left.
func TestServeInstanceName(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))

	other := bustest.Dial(t, address)
	_, err := other.RequestName(busName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)

	_, err = other.RequestName(extensionName, dbus.NameFlagDoNotQueue)
	require.NoError(t, err)

	done := make(chan error, 1)

	go func() {
		done <- New(nil, f.ctrl, nil, nil, nil, nil, nopLog()).serve(ctx, bustest.Dial(t, address), f.states)
	}()

	instance := busName + ".instance" + strconv.Itoa(os.Getpid())
	f.waitOwner(t, instance)

	var ext map[string]dbus.Variant

	require.NoError(t, f.client.Object(instance, objectPath).
		CallWithContext(t.Context(), ifaceProps+".GetAll", 0, extensionName).Store(&ext))
	assert.Equal(t, uint32(1), ext[propVersion].Value(), "the extension serves without gofi's name")

	assert.True(t, hasOwner(t, f.client, busName) && hasOwner(t, f.client, instance), "both names are owned")

	f.cancel()
	require.NoError(t, <-done)
}

// TestServeLostBus covers a connection that closes under the player, such as when the bus daemon
// stops. serve returns an error, so that its supervisor connects again.
func TestServeLostBus(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))
	conn := bustest.Dial(t, address)
	controls := New(nil, f.ctrl, nil, nil, nil, nil, nopLog())
	done := make(chan error, 1)

	go func() { done <- controls.serve(ctx, conn, f.states) }()

	// A change the player signals shows it follows the snapshots, past claiming its name.
	f.push(song(playback.StatusPaused, 0))
	f.signal(t)
	require.NoError(t, conn.Close())

	select {
	case err := <-done:
		require.ErrorIs(t, err, bus.ErrLost)
	case <-time.After(waitTimeout):
		require.FailNow(t, "the player went on without its bus")
	}
}

// TestServeFailures covers a player that cannot start or has nothing to follow, on a subscription
// that closed at once and on a closed connection.
func TestServeFailures(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)

	t.Run("controller stopped", func(t *testing.T) {
		t.Parallel()

		states := make(chan playback.State)
		close(states)

		controls := New(nil, playbackmocks.NewMockTransport(t), nil, nil, nil, nil, nopLog())
		require.NoError(t, controls.serve(t.Context(), bustest.Dial(t, address), states))
	})

	t.Run("closed connection", func(t *testing.T) {
		t.Parallel()

		f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))

		conn := bustest.Dial(t, address)
		require.NoError(t, conn.Close())

		require.Error(t, New(nil, f.ctrl, nil, nil, nil, nil, nopLog()).serve(ctx, conn, f.states))
	})
}

// TestRun covers the whole player on the shared session connection, which serves until its context
// ends. After that the connection is still open, with the name released and the player taken off
// it. A later run serves on the same connection.
func TestRun(t *testing.T) {
	t.Parallel()

	address := bustest.Start(t)
	session := bus.NewSession(func(context.Context) (*dbus.Conn, error) { return dbus.Connect(address) })
	t.Cleanup(func() { _ = session.Close() })

	for run := range 2 {
		f, ctx := newFixture(t, address, song(playback.StatusPlaying, 0))
		controls := New(session, f.ctrl, nil, nil, nil, nil, nopLog())

		done := make(chan error, 1)

		go func() { done <- controls.Run(ctx, f.states) }()

		f.waitOwner(t, busName)
		f.waitOwner(t, extensionName)
		assert.Equal(t, "gofi", f.get(t, ifaceRoot, "Identity"), "run %d", run)

		f.cancel()

		select {
		case err := <-done:
			require.NoError(t, err)
		case <-time.After(waitTimeout):
			require.FailNow(t, "Run did not return")
		}

		conn, err := session.Conn(t.Context())
		require.NoError(t, err)
		assert.True(t, conn.Connected(), "the shared connection stays open")
		assert.False(t, hasOwner(t, f.client, busName), "the name is released")
		assert.False(t, hasOwner(t, f.client, extensionName), "gofi's name is released")

		var identity dbus.Variant

		err = conn.Object(conn.Names()[0], objectPath).
			CallWithContext(t.Context(), ifaceProps+".Get", 0, ifaceRoot, "Identity").Store(&identity)
		require.Error(t, err, "the player is off the connection")
	}
}

// TestRunNoBus covers a session without a bus, which Run reports as unreachable so that gofi runs
// on without media controls.
func TestRunNoBus(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+t.TempDir()+"/bus")

	session := bus.NewSession(bus.Connect)
	t.Cleanup(func() { _ = session.Close() })

	err := New(session, playbackmocks.NewMockTransport(t), nil, nil, nil, nil, nopLog()).Run(t.Context(), make(chan playback.State))
	require.ErrorIs(t, err, followers.ErrUnavailable)
}

// Path returns the file of an album's cover.
//
// Parameters:
//   - from: the origin of the album's source.
//   - album: the album's ref.
//
// Returns:
//   - string: the cover's path.
//   - bool: whether the cover is in a file.
func (c fakeCovers) Path(from source.Origin, album string) (string, bool) {
	return c.find(from, album)
}

// Stored returns the channel a test tells of a stored cover on.
//
// Returns:
//   - <-chan struct{}: stored.
func (c fakeCovers) Stored(context.Context) <-chan struct{} {
	return c.stored
}

// localOrigins returns the origins of the local files alone, at revision 0.
//
// Returns:
//   - *source.Registry: the origins.
func localOrigins() *source.Registry {
	registry := source.NewRegistry()
	registry.Put(&source.Connection{Key: source.LocalKey})

	return registry
}

// finder returns covers that know the file of one local album's cover, and record the albums they
// are asked about.
//
// Parameters:
//   - asked: receives each source and album asked about.
//   - revision: the revision of the local files the cover was kept at.
//
// Returns:
//   - fakeCovers: the covers, which never tell of a stored cover.
func finder(asked *[]string, revision int64) fakeCovers {
	return fakeCovers{find: func(from source.Origin, album string) (string, bool) {
		*asked = append(*asked, from.Key+"/"+album)

		return coverPath, from == (source.Origin{Key: source.LocalKey, Revision: revision}) && album == coverAlbum
	}, stored: nil}
}

// withAlbum returns the snapshot of one local song, playing from its start, with its entry's album
// ref set.
//
// Parameters:
//   - ref: the album ref.
//
// Returns:
//   - *playback.State: the snapshot.
func withAlbum(ref string) *playback.State {
	st := song(playback.StatusPlaying, 0)
	st.Queue[0].Item.AlbumRef = ref

	return st
}

// TestArtURL covers the cover's file URL. It is the escaped file URL of the file the finder returns
// for the current entry's album. The function returns no URL without a finder, a current entry, an
// album ref, a kept cover, or an absolute path.
func TestArtURL(t *testing.T) {
	t.Parallel()

	nothing := song(playback.StatusStopped, 0)
	nothing.Current = 0

	relative := fakeCovers{find: func(source.Origin, string) (string, bool) { return "cover.png", true }, stored: nil}

	// tests lists each snapshot and finder, and the URL they give.
	tests := []struct {
		// st is the snapshot.
		st *playback.State
		// find holds the covers, or is nil.
		find Covers
		// name names the case.
		name string
		// want is the URL, or "" for none.
		want string
		// ok is whether a URL comes back.
		ok bool
	}{
		{
			name: "kept cover", st: withAlbum(coverAlbum), find: finder(new([]string), 0),
			want: "file:///cache/gofi/art/cover%20one.png", ok: true,
		},
		{name: "no finder", st: withAlbum(coverAlbum), find: nil, want: "", ok: false},
		{name: "nothing current", st: nothing, find: finder(new([]string), 0), want: "", ok: false},
		{name: "no album ref", st: withAlbum(""), find: finder(new([]string), 0), want: "", ok: false},
		{name: "cover not kept", st: withAlbum("Miles Davis\x1fBitches Brew"), find: finder(new([]string), 0)},
		{name: "relative path", st: withAlbum(coverAlbum), find: relative, want: "", ok: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			link, ok := artURL(tt.st, tt.find, localOrigins())
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.want, link)
		})
	}
}

// TestArtURLEdited covers a source edited to another server. The cover kept from the server before has no
// URL, and the one kept at the source's own revision has. A source removed afterwards shows neither.
func TestArtURLEdited(t *testing.T) {
	t.Parallel()

	registry := source.NewRegistry()
	registry.Put(&source.Connection{Key: source.LocalKey, Revision: 1})

	before, current := finder(new([]string), 0), finder(new([]string), 1)

	_, ok := artURL(withAlbum(coverAlbum), before, registry)
	assert.False(t, ok, "the cover is from the server before")

	_, ok = artURL(withAlbum(coverAlbum), current, registry)
	assert.True(t, ok)

	registry.Remove(source.LocalKey)

	_, ok = artURL(withAlbum(coverAlbum), before, registry)
	assert.False(t, ok, "the server before does not come back")
}

// TestPlayerArt covers the properties clients read of the player:
//   - the metadata has the URL of the cover's file once the art cache keeps the cover.
//   - every other property stays as the snapshot gives it.
//   - an entry without a kept cover, such as a radio station, has metadata without one.
func TestPlayerArt(t *testing.T) {
	t.Parallel()

	var asked []string

	srv := &server{art: finder(&asked, 0), origins: localOrigins(), latest: atomic.Pointer[playback.State]{}}
	st := withAlbum(coverAlbum)
	srv.latest.Store(st)

	props, dbusErr := srv.props(ifacePlayer)
	require.Nil(t, dbusErr)

	meta, ok := props[propMetadata].Value().(map[string]dbus.Variant)
	require.True(t, ok)
	assert.Equal(t, "file:///cache/gofi/art/cover%20one.png", meta[propArtURL].Value())
	assert.Equal(t, "So What", meta["xesam:title"].Value(), "the rest of the metadata stays")
	assert.Equal(t, []string{"local/" + coverAlbum}, asked)

	plain := playerProps(st)
	delete(plain, propMetadata)
	delete(props, propMetadata)
	assert.Equal(t, plain, props, "the other properties stay as the snapshot gives them")

	radio := withAlbum("")
	radio.Queue[0].Item.Source = "radio"

	assert.Equal(t, playerProps(radio), srv.player(radio), "a station has no cover")
}
