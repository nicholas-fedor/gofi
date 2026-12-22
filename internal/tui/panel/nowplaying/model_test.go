// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package nowplaying

import (
	"context"
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/output"
	"github.com/nicholas-fedor/gofi/internal/dirs/dirstest"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// fixedReports is a reporter with one fixed report.
type fixedReports struct {
	// report is what every read returns.
	report scrobble.Report
}

// The fake takes the place of the scrobbler.
var _ Reporter = fixedReports{report: scrobble.Report{Stream: "", Services: nil, Entry: 0}}

// Report returns the report.
//
// Returns:
//   - scrobble.Report: the report.
func (f fixedReports) Report() scrobble.Report {
	return f.report
}

// TestMain runs the tests away from the real home directory, since the tests that run the whole TUI
// open a session under it.
func TestMain(m *testing.M) {
	os.Exit(dirstest.RunIsolated(m))
}

// partOf returns the Now playing view over st, whose double-clicks go to player at once under the
// test's context.
//
// Parameters:
//   - t: the test.
//   - st: the playback state.
//   - player: the player the double-clicks go to.
//
// Returns:
//   - *State: the view.
func partOf(t *testing.T, st *playback.State, player view.Player) *State {
	t.Helper()

	return New(&view.Runtime{
		Ctx: t.Context(), Run: nil, Player: player, Lineup: nil, Favorites: nil,
		Call: func(fn func(ctx context.Context) error) tea.Cmd {
			return func() tea.Msg { return fn(t.Context()) }
		},
		Load: nil, State: func() *playback.State { return st }, Gone: nil, Now: nil,
	}, Deps{
		Reports:     fixedReports{report: scrobble.Report{Stream: "", Services: nil, Entry: 7}},
		ServiceName: serviceName, SourceName: func(key string) string { return "named " + key },
	})
}

// TestPart covers the view as a part of the TUI:
//   - it shows once shown and hides once closed, and a nil view does not show.
//   - the row the shared keys act on is what plays, and there is none while nothing does.
//   - each snapshot's output is kept, but for one that reports none.
//   - it opens, fits, and types nothing, and shows no menu.
func TestPart(t *testing.T) {
	t.Parallel()

	var none *State

	assert.False(t, none.Showing())
	none.Close()

	st := designtest.NowPlayingState()
	s := partOf(t, &st, nil)

	s.Show()
	assert.True(t, s.Showing())
	s.Close()
	assert.False(t, s.Showing())

	assert.Empty(t, s.Marked(nil), "the view shows no favorite's mark")
	assert.Equal(t, []string{viewTitle}, s.Crumbs())

	item, _ := st.NowPlaying()
	assert.Equal(t, []artwork.Want{
		{Source: item.Source, Album: item.AlbumRef, BG: theme.Background, Size: artwork.TileSize{Cols: 32, Rows: 16}},
	}, s.Art(layout.MainPanel(120, 36)))
	assert.Equal(t, []artwork.Want{
		{Source: item.Source, Album: item.AlbumRef, BG: theme.Background, Size: artwork.TileSize{Cols: 28, Rows: 14}},
	}, s.Art(layout.MainPanel(80, 24)), "a shorter panel asks for a smaller square cover")
	assert.Nil(t, s.Art(layout.Rect{}), "a panel with no room shows no cover")
	assert.Equal(t, []artwork.Want{{BG: theme.Background, Size: artwork.TileSize{Cols: 32, Rows: 16}}},
		partOf(t, &playback.State{}, nil).Art(layout.MainPanel(120, 36)), "nothing current shows the note")

	row, ok := s.Focused()
	require.True(t, ok)
	assert.Equal(t, favorites.KindTrack, row.Kind)
	require.NotNil(t, row.Item)

	_, ok = partOf(t, &playback.State{Volume: 1}, nil).Focused()
	assert.False(t, ok, "nothing plays")

	device := designtest.NowPlayingOutput

	followed := st
	followed.Output = device

	_, ok = s.Update(view.PlaybackMsg{State: &followed})
	assert.True(t, ok)
	assert.Equal(t, device, s.Output)

	_, _ = s.Update(view.PlaybackMsg{State: &playback.State{Volume: 1}})
	assert.Equal(t, device, s.Output, "a snapshot without an output keeps the one known")

	_, ok = s.Update(tea.KeyPressMsg{})
	assert.False(t, ok)

	assert.Nil(t, s.Open())
	assert.Nil(t, s.Resize(layout.Rect{Col: 0, Row: 0, Width: 80, Height: 20}))
	assert.False(t, s.Menu())
	assert.False(t, s.Typing())
	assert.Equal(t, output.Device{}, New(s.rt, Deps{}).Output)
}

// TestHelp covers the view's keys in the help overlay. Those are v, which switches between the
// details and the lyrics, and the keys that scroll lyrics that are not synced.
func TestHelp(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	s := partOf(t, &st, nil)

	assert.Equal(t, keymap.Group{Title: "NOW PLAYING", Entries: []keymap.Entry{
		{Caps: "v", Text: "details / lyrics", Keys: []string{keymap.ViewToggle}},
		{
			Caps: "↑↓ j k", Text: "scroll lyrics",
			Keys: []string{keymap.Up, keymap.Down, keymap.ListDown, keymap.ListUp},
		},
	}}, s.Help())
}

// TestPartPointer covers the pointer. A double-click on an up next entry plays it, and the rest of
// the view takes no click, double-click, or wheel.
func TestPartPointer(t *testing.T) {
	t.Parallel()

	player := viewmocks.NewMockPlayer(t)
	player.EXPECT().Jump(mock.Anything, uint64(9)).Return(nil).Once()

	st := designtest.NowPlayingState()
	s := partOf(t, &st, player)

	cmd, ok := s.DoubleClick(upNextZone{ID: 9})
	require.True(t, ok)
	require.NotNil(t, cmd)
	assert.Nil(t, cmd())

	_, ok = s.DoubleClick(nil)
	assert.False(t, ok)

	_, ok = s.Click(upNextZone{ID: 9})
	assert.False(t, ok)

	_, ok = s.Scroll(upNextZone{ID: 9}, "down")
	assert.False(t, ok)
}

// TestPartLook covers the source's name and the scrobbler's report the view draws for what plays,
// and neither while nothing does.
func TestPartLook(t *testing.T) {
	t.Parallel()

	st := designtest.NowPlayingState()
	s := partOf(t, &st, nil)
	pal := designtest.Palette(t)
	item, _ := st.NowPlaying()

	look := s.lookOf(&st, nil, tile(layout.MainPanel(120, 36)), pal)
	assert.Equal(t, "named "+item.Source, look.Source)
	require.NotNil(t, look.Scrobble)
	assert.Equal(t, uint64(7), look.Scrobble.Entry)
	assert.Nil(t, look.Cover, "no covers draw")

	idle := s.lookOf(&playback.State{Volume: 1}, nil, tile(layout.MainPanel(120, 36)), pal)
	assert.Empty(t, idle.Source)
	assert.Nil(t, idle.Scrobble)
}
