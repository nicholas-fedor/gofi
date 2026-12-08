// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/store"
)

// newSettings opens an empty store in a temporary folder. It returns Settings over a small
// registry with one setting of each kind, along with the store, which is closed when the test
// ends.
func newSettings(t *testing.T) (*Settings, *store.Store) {
	t.Helper()

	st, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "gofi.db"), store.Options{})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, st.Close()) })

	return New(st, testRegistry()), st
}

// TestBool covers [Settings.Bool] reading a boolean setting's default, a stored value and the
// default again after a reset. It also covers it refusing a setting of another kind or an
// unknown key.
func TestBool(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	s, _ := newSettings(t)

	on, err := Get(ctx, s, Key[bool]{name: "ui.mouse"})
	require.NoError(t, err)
	assert.True(t, on)

	_, err = s.Set(ctx, "ui.mouse", []string{"false"})
	require.NoError(t, err)

	on, err = Get(ctx, s, Key[bool]{name: "ui.mouse"})
	require.NoError(t, err)
	assert.False(t, on)

	require.NoError(t, s.Reset(ctx, "ui.mouse"))

	on, err = Get(ctx, s, Key[bool]{name: "ui.mouse"})
	require.NoError(t, err)
	assert.True(t, on)

	_, err = Get(ctx, s, Key[bool]{name: "audio.rate"})
	require.ErrorIs(t, err, errWrongKind)

	_, err = Get(ctx, s, Key[bool]{name: "nope"})
	require.ErrorIs(t, err, ErrUnknownKey)
}

// TestBuiltinSearchLocal covers the built-in search.local setting, which keeps the music
// folders in search until it is turned off.
func TestBuiltinSearchLocal(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	_, st := newSettings(t)
	s := New(st, Builtin())

	def, err := Builtin().Lookup("search.local")
	require.NoError(t, err)
	assert.Equal(t, kindBool, def.Kind)
	assert.NotEmpty(t, def.Doc)

	on, err := Get(ctx, s, Key[bool]{name: "search.local"})
	require.NoError(t, err)
	assert.True(t, on, "the music folders start in search")

	_, err = s.Set(ctx, "search.local", []string{"false"})
	require.NoError(t, err)

	on, err = Get(ctx, s, Key[bool]{name: "search.local"})
	require.NoError(t, err)
	assert.False(t, on)
}

// TestBuiltinMouse covers the built-in ui.mouse setting, which keeps the mouse in gofi until it is
// turned off. It takes effect when gofi starts.
func TestBuiltinMouse(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	_, st := newSettings(t)
	s := New(st, Builtin())

	def, err := Builtin().Lookup("ui.mouse")
	require.NoError(t, err)
	assert.Equal(t, kindBool, def.Kind)
	assert.True(t, def.Restart, "the mouse mode is set when gofi starts")
	assert.NotEmpty(t, def.Doc)

	on, err := Get(ctx, s, Key[bool]{name: "ui.mouse"})
	require.NoError(t, err)
	assert.True(t, on, "gofi takes the mouse by default")

	_, err = s.Set(ctx, "ui.mouse", []string{"false"})
	require.NoError(t, err)

	on, err = Get(ctx, s, Key[bool]{name: "ui.mouse"})
	require.NoError(t, err)
	assert.False(t, on)
}

// TestBuiltinFirstRun covers the built-in ui.first_run setting, which shows the first run until
// Skip or Start turns it off. A reset brings it back. A change takes effect after a restart,
// because gofi reads it only as it starts to decide whether the first run shows.
func TestBuiltinFirstRun(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	_, st := newSettings(t)
	s := New(st, Builtin())

	def, err := Builtin().Lookup("ui.first_run")
	require.NoError(t, err)
	assert.Equal(t, kindBool, def.Kind)
	assert.True(t, def.Restart, "the first run shows, or not, as gofi starts")
	assert.NotEmpty(t, def.Doc)

	on, err := Get(ctx, s, Key[bool]{name: "ui.first_run"})
	require.NoError(t, err)
	assert.True(t, on, "the first run shows by default")

	_, err = s.Set(ctx, "ui.first_run", []string{"false"})
	require.NoError(t, err)

	on, err = Get(ctx, s, Key[bool]{name: "ui.first_run"})
	require.NoError(t, err)
	assert.False(t, on)

	require.NoError(t, s.Reset(ctx, "ui.first_run"))

	on, err = Get(ctx, s, Key[bool]{name: "ui.first_run"})
	require.NoError(t, err)
	assert.True(t, on, "a reset brings the first run back")
}

// TestBuiltinNotificationsEnabled covers the built-in notifications.enabled setting, which shows
// desktop notifications until it is turned off. It takes effect without a restart, because the
// notifications read it before each one.
func TestBuiltinNotificationsEnabled(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	_, st := newSettings(t)
	s := New(st, Builtin())

	def, err := Builtin().Lookup("notifications.enabled")
	require.NoError(t, err)
	assert.Equal(t, kindBool, def.Kind)
	assert.NotEmpty(t, def.Doc)
	assert.False(t, def.Restart)

	on, err := Get(ctx, s, Key[bool]{name: "notifications.enabled"})
	require.NoError(t, err)
	assert.True(t, on, "notifications start on")

	_, err = s.Set(ctx, "notifications.enabled", []string{"false"})
	require.NoError(t, err)

	on, err = Get(ctx, s, Key[bool]{name: "notifications.enabled"})
	require.NoError(t, err)
	assert.False(t, on)
}

// TestBuiltinLibraryWatch covers the built-in settings of the watch of the music folders. The watch
// starts on, and a folder gofi cannot watch is checked every 15 minutes. Both take effect without a
// restart, because the running gofi follows them as they change.
func TestBuiltinLibraryWatch(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	_, st := newSettings(t)
	s := New(st, Builtin())

	watch, err := Builtin().Lookup("local.watch")
	require.NoError(t, err)
	assert.Equal(t, kindBool, watch.Kind)
	assert.False(t, watch.Restart)

	poll, err := Builtin().Lookup("local.poll_minutes")
	require.NoError(t, err)
	assert.Equal(t, kindInt, poll.Kind)
	assert.Equal(t, &bounds{Min: 1, Max: 1440}, poll.Bounds)
	assert.False(t, poll.Restart)

	on, err := Get(ctx, s, Key[bool]{name: "local.watch"})
	require.NoError(t, err)
	assert.True(t, on, "the watch starts on")

	minutes, err := Get(ctx, s, Key[int]{name: "local.poll_minutes"})
	require.NoError(t, err)
	assert.Equal(t, 15, minutes)

	_, err = s.Set(ctx, "local.poll_minutes", []string{"5"})
	require.NoError(t, err)

	minutes, err = Get(ctx, s, Key[int]{name: "local.poll_minutes"})
	require.NoError(t, err)
	assert.Equal(t, 5, minutes)
}

// TestBuiltinScrobble covers the built-in scrobbling settings: each is a boolean that starts on
// and takes effect without a restart, because the scrobbler reads it before each submission.
func TestBuiltinScrobble(t *testing.T) {
	t.Parallel()

	for _, key := range []string{"scrobble.listenbrainz", "scrobble.lastfm", "scrobble.servers"} {
		t.Run(key, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()
			_, st := newSettings(t)
			s := New(st, Builtin())

			def, err := Builtin().Lookup(key)
			require.NoError(t, err)
			assert.Equal(t, kindBool, def.Kind)
			assert.NotEmpty(t, def.Doc)
			assert.False(t, def.Restart)

			on, err := Get(ctx, s, Key[bool]{name: key})
			require.NoError(t, err)
			assert.True(t, on, "scrobbling starts on")

			_, err = s.Set(ctx, key, []string{"false"})
			require.NoError(t, err)

			on, err = Get(ctx, s, Key[bool]{name: key})
			require.NoError(t, err)
			assert.False(t, on)
		})
	}
}

// TestDisplay covers Value.Display:
//   - it lists paths one per line.
//   - it shows unparsable paths text as is.
//   - it shows other kinds unchanged.
func TestDisplay(t *testing.T) {
	t.Parallel()

	paths := Value{Def: Def{Kind: kindPaths}, Text: `["/a","/b"]`}
	assert.Equal(t, "/a\n/b", paths.Display())

	broken := Value{Def: Def{Kind: kindPaths}, Text: "oops"}
	assert.Equal(t, "oops", broken.Display())

	plain := Value{Def: Def{Kind: kindInt}, Text: "5"}
	assert.Equal(t, "5", plain.Display())
}

// TestDefaultValues covers the built-in settings at their defaults, as the Settings view shows
// them until the settings are read, with each setting's choices and range.
func TestDefaultValues(t *testing.T) {
	t.Parallel()

	values := DefaultValues()

	assert.Len(t, values, len(Builtin().Defs()))
	assert.Equal(t, "auto", values.Text(SampleRateKey))
	assert.True(t, values[SampleRateKey].Default)
	assert.Equal(t, []string{"off", "track", "album", "auto"}, values[ReplayGainKey].Def.Choices)
	assert.True(t, values.On(ReplayGainClipKey))
	assert.InDelta(t, 15.0, values.Number(LocalPollKey), 0)
	assert.Empty(t, values.Folders())

	lo, hi := values.Bounds(ReplayGainPreampKey)
	assert.InDelta(t, -15.0, lo, 0)
	assert.InDelta(t, 15.0, hi, 0)

	lo, hi = values.Bounds(ReplayGainKey)
	assert.Zero(t, lo, "a setting with no range")
	assert.Zero(t, hi)
}

// TestSettingValuesOdd covers the values the getters cannot read: a number that is no number,
// a folder list that is no list, and a setting that is not among the values.
func TestSettingValuesOdd(t *testing.T) {
	t.Parallel()

	values := DefaultValues()
	broken := values[ReplayGainPreampKey]
	broken.Text = "loud"
	values[ReplayGainPreampKey] = broken

	folders := values[LocalPathsKey]
	folders.Text = "{"
	values[LocalPathsKey] = folders

	assert.Zero(t, values.Number(ReplayGainPreampKey))
	assert.Nil(t, values.Folders())
	assert.Empty(t, values.Text("no.such"))
	assert.False(t, values.On("no.such"))
}

// TestWithoutFolder covers leaving one folder out of the music folders, in their order, without
// changing the list it was given.
func TestWithoutFolder(t *testing.T) {
	t.Parallel()

	folders := []string{"/a", "/b", "/c"}

	assert.Equal(t, []string{"/a", "/c"}, WithoutFolder(folders, "/b"))
	assert.Equal(t, []string{"/a", "/b", "/c"}, folders)
	assert.Equal(t, folders, WithoutFolder(folders, "/d"))
}

// TestWriteQueue covers the writes of one setting going one at a time. The first goes at once,
// and a change made while it is in flight waits in place of the one that waited before it. The
// change that waited goes once the first is done, and the setting is free once the last is done.
// Another setting's writes go at once beside it.
func TestWriteQueue(t *testing.T) {
	t.Parallel()

	queue := NewWriteQueue()
	assert.False(t, queue.Busy(ReplayGainPreampKey))

	assert.True(t, queue.Start(ReplayGainPreampKey, []string{"0.5"}), "the first write goes at once")
	assert.True(t, queue.Busy(ReplayGainPreampKey))

	args := []string{"1"}
	assert.False(t, queue.Start(ReplayGainPreampKey, args), "the second change waits")
	assert.False(t, queue.Start(ReplayGainPreampKey, []string{"1.5"}), "and the third takes its place")
	assert.True(t, queue.Start(ReplayGainKey, []string{"track"}), "another setting goes at once")

	waiting := []string{"album"}
	assert.False(t, queue.Start(ReplayGainKey, waiting))

	waiting[0] = "off"

	next, waited := queue.Done(ReplayGainPreampKey)
	assert.True(t, waited)
	assert.Equal(t, []string{"1.5"}, next, "the last change goes next")
	assert.True(t, queue.Busy(ReplayGainPreampKey), "the change that waited is in flight")

	next, waited = queue.Done(ReplayGainPreampKey)
	assert.False(t, waited)
	assert.Nil(t, next)
	assert.False(t, queue.Busy(ReplayGainPreampKey))

	next, waited = queue.Done(ReplayGainKey)
	assert.True(t, waited)
	assert.Equal(t, []string{"album"}, next, "the queue keeps its own copy of a waiting change")
}
