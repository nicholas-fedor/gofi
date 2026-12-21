// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package frame

import (
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	artworkmocks "github.com/nicholas-fedor/gofi/internal/tui/components/artwork/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/components/table"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/help"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/toast"
	"github.com/nicholas-fedor/gofi/internal/tui/panel"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	panelmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/tabs"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/player/transport"
	"github.com/nicholas-fedor/gofi/internal/tui/sidebar"
	"github.com/nicholas-fedor/gofi/internal/tui/upnext"
)

// TestValuesArt covers each frame drawing through the screen's covers, as the full and compact
// boards show them. The players get the covers' control icons, and the open view gets the covers.
func TestValuesArt(t *testing.T) {
	t.Parallel()

	art := loadingArt(t)
	albums := viewmocks.NewMockView(t)
	regions := regionsOf(t, art, albums)
	st := designtest.State()
	pal := designtest.Palette(t)

	var covers panelview.Covers

	albums.EXPECT().Crumbs().Return([]string{"Albums"}).Maybe()
	albums.EXPECT().Draw(mock.Anything, mock.Anything, mock.Anything, mock.Anything).Run(
		func(_ *canvas.Canvas, _ *layout.Rect, frame *panelview.Frame, _ *style.Palette) {
			covers = frame.Covers
		},
	)

	vals := regions.Values(&st, pal)
	assert.Same(t, art.Icons(), vals.Playing.Icons, "the players draw the covers' control icons")

	drawMain(vals, pal)
	assert.Same(t, art, covers, "the open view draws the covers")
}

// TestLoadArt covers the covers a frame loads, which in the full and compact layouts are the tiles
// the open view shows in the main panel's area.
//
// A mini layout loads none, and neither does a TUI whose covers load nothing.
func TestLoadArt(t *testing.T) {
	t.Parallel()

	st := designtest.State()
	th := designtest.Palette(t).Theme
	area := layout.MainPanel(120, 36)

	albums := viewmocks.NewMockView(t)
	albums.EXPECT().Art(area).Return(nil).Once()
	albums.EXPECT().Art(layout.MainPanel(80, 24)).Return(nil).Once()

	regions := regionsOf(t, loadingArt(t), albums)

	assert.Nil(t, regions.LoadArt(120, 36, &st, th), "no tile has a cover to load")
	assert.Nil(t, regions.LoadArt(80, 24, &st, th), "the compact layout asks the view for its tiles")
	assert.Nil(t, regions.LoadArt(60, 12, &st, th), "a mini layout asks the view for no tile")

	nop := zerolog.Nop()
	unloaded := regionsOf(t, artwork.New(t.Context(), nil, "auto", &nop), viewmocks.NewMockView(t))

	assert.Nil(t, unloaded.LoadArt(120, 36, &st, th), "covers that load nothing ask the view for no tile")
}

// loadingArt returns covers that load through a loader, which no test calls since the terminal
// reports no color depth.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *artwork.Artwork: the covers.
func loadingArt(t *testing.T) *artwork.Artwork {
	t.Helper()

	nop := zerolog.Nop()

	return artwork.New(t.Context(), artworkmocks.NewMockCoverLoader(t), "auto", &nop)
}

// regionsOf returns the regions of a screen whose main panel has the Albums tab open with a view,
// and no other view, source, dialog, or toast.
//
// Parameters:
//   - t: the test.
//   - art: the covers.
//   - albums: the Albums tab's view.
//
// Returns:
//   - *Regions: the regions, with the main panel in focus.
func regionsOf(t *testing.T, art *artwork.Artwork, albums panelview.View) *Regions {
	t.Helper()

	search := viewmocks.NewMockSearch(t)
	search.EXPECT().Showing().Return(false).Maybe()
	search.EXPECT().Box().Return(panelview.SearchBox{}).Maybe()

	nowPlaying := viewmocks.NewMockNowPlaying(t)
	nowPlaying.EXPECT().Showing().Return(false).Maybe()

	addTo := panelmocks.NewMockAddTo(t)
	addTo.EXPECT().Showing().Return(false).Maybe()

	entries := make([]tabs.Entry, 0, len(panelview.AllTabs()))
	for _, each := range panelview.AllTabs() {
		entry := tabs.Entry{View: nil, Tab: panelview.Tab{Title: "Tab", Number: each}}
		if each == panelview.TabAlbums {
			entry.View = albums
		}

		entries = append(entries, entry)
	}

	stack := &toast.Stack{}
	follower := sourcelist.NewFollower(nil)

	// The regions' TUI keeps no playlists of its own, and the sidebar then lists no built-in lists.
	lists := panelmocks.NewMockLists(t)
	lists.EXPECT().KeepsOwn().Return(false).Maybe()

	main := panel.New(t.Context(), &panel.Deps{
		Search: search, NowPlaying: nowPlaying, NewSettings: func() panelview.Settings { return nil },
		Toasts: stack, AddTo: addTo, Lists: lists, Sources: active.NewSources(t.Context(), follower),
		Follower: follower, Beneath: func() bool { return false }, Entries: entries, Open: panelview.TabAlbums,
	})

	return New(&Deps{
		Panel: main, UpNext: upnext.New(table.NewQueueCursor(nil, nil, nil), nil, nil),
		Dialogs: dialog.NewHost(&dialog.HostDeps{
			Runtime: nil, Toasts: nil, CloseSettings: func() {}, Repaint: func() {},
			Specs: func() []dialog.Spec { return nil },
		}),
		Toasts: stack, Art: art, Help: &help.State{Open: false}, Side: &sidebar.Cursor{}, Follower: follower,
		End: new(transport.EndTime), Clock: time.Now,
	})
}

// drawMain draws a frame's main panel on a canvas of the 120x36 window.
//
// Parameters:
//   - vals: what the frame shows.
//   - pal: the styles to draw with.
func drawMain(vals *Values, pal *style.Palette) {
	area := layout.MainPanel(120, 36)

	vals.Main(canvas.New(120, 36, pal.Base), &area, pal)
}

// TestSleepNote covers the header's note of the sleep timer. It gives the time left, the last
// seconds as a minute, or the end of the track, each with the moon alone to fall back on. A timer
// that is off gives none.
func TestSleepNote(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.December, 4, 22, 0, 0, 0, time.UTC)

	assert.Equal(t, []string{"☾ 24 min", "☾"}, sleepNote(sleep.In(now, 24*time.Minute), now))
	assert.Equal(t, []string{"☾ 1 min", "☾"}, sleepNote(sleep.In(now, 10*time.Second), now))
	assert.Equal(t, []string{"☾ end of track", "☾"}, sleepNote(sleep.Timer{At: time.Time{}, TrackEnd: true}, now))
	assert.Nil(t, sleepNote(sleep.Timer{}, now))
}
