// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	tuimocks "github.com/nicholas-fedor/gofi/internal/ui/tui/mocks"
)

// errDetailGone is the failure the fake loaders report for an album the source cannot list.
var errDetailGone = errors.New("album gone")

// detailAlbum returns the album the album detail board shows, as the local files list it.
func detailAlbum() sources.Album {
	return sources.Album{
		Source:   local.Name,
		Ref:      "mezzanine",
		Title:    "Mezzanine",
		Artist:   "Massive Attack",
		Genre:    "Trip hop",
		Year:     1998,
		Tracks:   11,
		Duration: mmss(63, 23),
	}
}

// detailTracks returns the tracks the album detail board lists, on one disc in 16-bit FLAC at
// 44.1 kHz, each with its position as its Ref, such as "mezzanine/06" for Dissolved Girl.
func detailTracks() []sources.Track {
	// rows lists the board's track titles and lengths, in album order.
	rows := []struct {
		title  string
		length time.Duration
	}{
		{"Angel", mmss(6, 18)},
		{"Risingson", mmss(4, 58)},
		{"Teardrop", mmss(5, 29)},
		{"Inertia Creeps", mmss(5, 56)},
		{"Exchange", mmss(4, 11)},
		{"Dissolved Girl", mmss(6, 5)},
		{"Man Next Door", mmss(5, 55)},
		{"Black Milk", mmss(6, 20)},
		{"Mezzanine", mmss(5, 54)},
		{"Group Four", mmss(8, 13)},
		{"(Exchange)", mmss(4, 12)},
	}

	tracks := make([]sources.Track, 0, len(rows))
	for i, row := range rows {
		tracks = append(tracks, sources.Track{
			Source:   local.Name,
			Ref:      fmt.Sprintf("mezzanine/%02d", i+1),
			Title:    row.title,
			Artist:   "Massive Attack",
			Album:    "Mezzanine",
			Genre:    "Trip hop",
			Format:   playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100},
			Year:     1998,
			Disc:     1,
			Number:   i + 1,
			Duration: row.length,
		})
	}

	return tracks
}

// detailCall returns a caller that runs each controller call at once under the test's context,
// and delivers its failure as an errMsg, as [Model.call] does.
func detailCall(t *testing.T) callFunc {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(t.Context())
			if err != nil {
				return errMsg{err: err}
			}

			return nil
		}
	}
}

// detailLoaded returns the album detail of the board's album with its tracks landed in
// generation 1, the cursor on the first track, and room for rows tracks.
func detailLoaded(t *testing.T, ctrl Controls, rows int) *albumDetailState {
	t.Helper()

	album := detailAlbum()
	s := newAlbumDetail(&album, ctrl, detailCall(t))

	cmd := s.load(t.Context(), 1, func(context.Context, string) ([]sources.Track, error) {
		return detailTracks(), nil
	})

	msg, ok := cmd().(albumTracksMsg)
	require.True(t, ok)
	require.True(t, s.land(&msg))

	s.rows = rows

	return s
}

// detailShiftA is the key press of A as a terminal reports it, with the shift modifier and the
// text.
func detailShiftA() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: 'a', ShiftedCode: 'A', Mod: tea.ModShift, Text: "A"}
}

// TestAlbumDetailLoadsUnderItsGeneration covers the loader asking for the album's own Ref under
// the context it is given, and land keeping only the answer for the open album in the latest
// generation.
func TestAlbumDetailLoadsUnderItsGeneration(t *testing.T) {
	t.Parallel()

	album := detailAlbum()
	s := newAlbumDetail(&album, tuimocks.NewMockControls(t), detailCall(t))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	var asked string

	cmd := s.load(ctx, 2, func(ctx context.Context, ref string) ([]sources.Track, error) {
		asked = ref

		return detailTracks(), ctx.Err()
	})

	msg, ok := cmd().(albumTracksMsg)
	require.True(t, ok)

	assert.Equal(t, "mezzanine", asked)
	require.ErrorIs(t, msg.err, context.Canceled, "the request runs under the generation's context")
	assert.Equal(t, local.Name, msg.key)
	assert.Equal(t, uint64(2), msg.gen)

	// tests lists answers that land or are dropped.
	tests := []struct {
		name string
		msg  albumTracksMsg
		want bool
	}{
		{"older generation", albumTracksMsg{err: nil, key: local.Name, ref: "mezzanine", tracks: nil, gen: 1}, false},
		{"other album", albumTracksMsg{err: nil, key: local.Name, ref: "dummy", tracks: nil, gen: 2}, false},
		{"other source", albumTracksMsg{err: nil, key: "navidrome:3", ref: "mezzanine", tracks: nil, gen: 2}, false},
		{"open album", albumTracksMsg{err: nil, key: local.Name, ref: "mezzanine", tracks: detailTracks(), gen: 2}, true},
	}

	for _, tt := range tests {
		assert.Equal(t, tt.want, s.land(&tt.msg), tt.name)
	}

	assert.True(t, s.loaded)
	assert.Len(t, s.tracks, 11)
}

// TestAlbumDetailLandsFailure covers a failed load keeping the view out of its loaded state with
// the error, and a new load clearing both for the next answer.
func TestAlbumDetailLandsFailure(t *testing.T) {
	t.Parallel()

	album := detailAlbum()
	s := newAlbumDetail(&album, tuimocks.NewMockControls(t), detailCall(t))

	fail := func(context.Context, string) ([]sources.Track, error) { return nil, errDetailGone }

	msg, ok := s.load(t.Context(), 1, fail)().(albumTracksMsg)
	require.True(t, ok)
	require.True(t, s.land(&msg))

	require.ErrorIs(t, s.err, errDetailGone)
	assert.False(t, s.loaded)

	s.load(t.Context(), 2, fail)

	require.NoError(t, s.err)
	assert.False(t, s.loaded)
	assert.Equal(t, uint64(2), s.gen)
}

// TestAlbumDetailKeysAct covers enter playing the album from the cursor's track, a adding that
// track, and A adding the whole album, typed or reported as shift+a.
func TestAlbumDetailKeysAct(t *testing.T) {
	t.Parallel()

	items := detailItems(detailTracks())

	// tests lists each acting key and the controller call it makes with the cursor on track 7.
	tests := []struct {
		name   string
		key    tea.KeyPressMsg
		expect func(ctrl *tuimocks.MockControls)
	}{
		{"enter plays from the cursor", tea.KeyPressMsg{Code: tea.KeyEnter}, func(ctrl *tuimocks.MockControls) {
			ctrl.EXPECT().Play(mock.Anything, items, 6).Return(nil).Once()
		}},
		{"a adds the track", keyRune('a'), func(ctrl *tuimocks.MockControls) {
			ctrl.EXPECT().Add(mock.Anything, items[6:7]).Return(nil).Once()
		}},
		{"A adds the album", detailShiftA(), func(ctrl *tuimocks.MockControls) {
			ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()
		}},
		{"shift+a adds the album", tea.KeyPressMsg{Code: 'a', Mod: tea.ModShift}, func(ctrl *tuimocks.MockControls) {
			ctrl.EXPECT().Add(mock.Anything, items).Return(nil).Once()
		}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			ctrl := tuimocks.NewMockControls(t)
			tt.expect(ctrl)

			s := detailLoaded(t, ctrl, 15)
			s.pos.cursor = 6

			cmd, ok := s.key(tt.key.String())
			require.True(t, ok)
			require.NotNil(t, cmd)
			assert.Nil(t, cmd())
		})
	}
}

// TestAlbumDetailPlayFailureReports covers a refused play coming back as an errMsg that wraps
// the controller's error.
func TestAlbumDetailPlayFailureReports(t *testing.T) {
	t.Parallel()

	ctrl := tuimocks.NewMockControls(t)
	ctrl.EXPECT().Play(mock.Anything, mock.Anything, 0).Return(errDetailGone).Once()

	cmd, ok := detailLoaded(t, ctrl, 15).key(enterKey)
	require.True(t, ok)

	msg, ok := cmd().(errMsg)
	require.True(t, ok)
	require.ErrorIs(t, msg.err, errDetailGone)
}

// TestAlbumDetailKeysWaitForTracks covers the acting keys doing nothing while the tracks load,
// so no controller call is made with an empty album.
func TestAlbumDetailKeysWaitForTracks(t *testing.T) {
	t.Parallel()

	album := detailAlbum()
	s := newAlbumDetail(&album, tuimocks.NewMockControls(t), detailCall(t))

	for _, key := range []tea.KeyPressMsg{{Code: tea.KeyEnter}, keyRune('a'), detailShiftA()} {
		cmd, ok := s.key(key.String())

		assert.True(t, ok, key.String())
		assert.Nil(t, cmd, key.String())
	}
}

// TestAlbumDetailBack covers esc asking the parent to go back to the album list.
func TestAlbumDetailBack(t *testing.T) {
	t.Parallel()

	cmd, ok := detailLoaded(t, tuimocks.NewMockControls(t), 15).key(escKey)
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Equal(t, albumBackMsg{}, cmd())
}

// TestAlbumDetailMovesCursor covers the list keys moving the cursor within the tracks and
// scrolling to keep it in view.
func TestAlbumDetailMovesCursor(t *testing.T) {
	t.Parallel()

	s := detailLoaded(t, tuimocks.NewMockControls(t), 4)

	// steps lists each key in turn and where the cursor and the first visible track end up.
	steps := []struct {
		key    tea.KeyPressMsg
		cursor int
		offset int
	}{
		{keyRune('j'), 1, 0},
		{tea.KeyPressMsg{Code: tea.KeyDown}, 2, 0},
		{tea.KeyPressMsg{Code: tea.KeyPgDown}, 6, 3},
		{keyRune('G'), 10, 7},
		{tea.KeyPressMsg{Code: tea.KeyDown}, 10, 7},
		{keyRune('k'), 9, 7},
		{tea.KeyPressMsg{Code: tea.KeyPgUp}, 5, 5},
		{keyRune('g'), 0, 0},
		{tea.KeyPressMsg{Code: tea.KeyUp}, 0, 0},
	}

	for _, step := range steps {
		cmd, ok := s.key(step.key.String())

		require.True(t, ok, step.key.String())
		assert.Nil(t, cmd)
		assert.Equal(t, list{cursor: step.cursor, offset: step.offset}, s.pos, step.key.String())
	}
}

// TestAlbumDetailPassesOtherKeys covers the keys the view leaves to the parent: the playback,
// tab, search and quit keys.
func TestAlbumDetailPassesOtherKeys(t *testing.T) {
	t.Parallel()

	s := detailLoaded(t, tuimocks.NewMockControls(t), 15)

	keys := []tea.KeyPressMsg{
		keyRune('s'), keyRune('n'), keyRune('p'), keyRune('q'), keyRune('2'), keyRune('/'),
		{Code: tea.KeySpace, Text: " "},
		{Code: tea.KeyLeft},
		{Code: tea.KeyRight},
		{Code: 'r', Mod: tea.ModCtrl},
	}

	for _, key := range keys {
		cmd, ok := s.key(key.String())

		assert.False(t, ok, key.String())
		assert.Nil(t, cmd, key.String())
	}

	assert.Equal(t, list{cursor: 0, offset: 0}, s.pos)
}

// TestAlbumDetailResize covers resize fitting the track rows to the panel height and scrolling
// the cursor back into view.
func TestAlbumDetailResize(t *testing.T) {
	t.Parallel()

	s := detailLoaded(t, tuimocks.NewMockControls(t), 15)
	s.pos.cursor = 10

	s.resize(17)

	assert.Equal(t, 3, s.rows)
	assert.Equal(t, list{cursor: 10, offset: 8}, s.pos)

	s.resize(29)

	assert.Equal(t, 15, s.rows)
	assert.Equal(t, list{cursor: 10, offset: 8}, s.pos, "a taller panel keeps the scroll position")
}

// TestTrackItems covers the queue items of an album keeping the tracks' order, sources and refs.
func TestTrackItems(t *testing.T) {
	t.Parallel()

	tracks := detailTracks()
	items := detailItems(tracks)

	require.Len(t, items, len(tracks))

	for i := range tracks {
		assert.Equal(t, tracks[i].Item(), items[i])
	}

	assert.Equal(t, playback.Item{
		Source: local.Name, Ref: "mezzanine/06", Title: "Dissolved Girl", Artist: "Massive Attack",
		Album: "Mezzanine", Format: playback.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100}, Year: 1998,
		Duration: mmss(6, 5),
	}, items[5])
}
