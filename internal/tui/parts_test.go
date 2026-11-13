// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/audio/ffmpeg"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/radio"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	viewmocks "github.com/nicholas-fedor/gofi/internal/tui/panel/view/mocks"
)

// pingMsg is a message only the test's part takes.
type pingMsg struct{}

// TestParts covers the tabs' registered parts. Registering one makes it its tab's part. A resize
// fits each part to the main panel. A message goes to the parts in turn until one takes it, and
// none takes one that is no part's.
func TestParts(t *testing.T) {
	t.Parallel()

	part := viewmocks.NewMockView(t)
	vw := view{tabs: tabSpecs()}
	area := layout.Rect{Col: 24, Row: 2, Width: 96, Height: 29}

	vw.register(panelview.TabRadio, part)
	assert.Equal(t, part, vw.spec(panelview.TabRadio).part)

	part.EXPECT().Resize(area).Return(nil).Once()
	assert.Nil(t, vw.resizeParts(area))

	part.EXPECT().Update(pingMsg{}).Return(nil, true).Once()
	part.EXPECT().Update(mock.Anything).Return(nil, false).Once()

	_, took := vw.partsMsg(pingMsg{})
	assert.True(t, took)

	_, took = vw.partsMsg(tea.KeyPressMsg{})
	assert.False(t, took)
}

// TestPartMenuKeys covers the keys while the open tab's part shows a menu. The menu takes them
// ahead of the global keys, so the playback keys do nothing, and leaves the quit keys to them. A
// source chosen in the Tracks view's menu becomes the active one, and the view lists it.
func TestPartMenuKeys(t *testing.T) {
	t.Parallel()

	m, _ := menuModel(t)

	drain(t, m, send(m, keyRune('3')))
	drain(t, m, send(m, ctrlKey('s')))
	require.NotNil(t, m.view.menuPart())
	assert.True(t, m.view.menuOpen())

	assert.Nil(t, press(t, m, keyRune('n')), "the menu takes the playback keys")
	assert.Nil(t, press(t, m, keyCode(tea.KeyTab)), "and the focus keys")

	drain(t, m, send(m, keyCode(tea.KeyDown)))
	drain(t, m, send(m, keyCode(tea.KeyEnter)))

	assert.Nil(t, m.view.menuPart())

	active, ok := m.lineup.Active()
	require.True(t, ok)
	assert.Equal(t, "server:1", active.Key)
	assert.Equal(t, "server 1", m.view.tracks.Source())

	drain(t, m, send(m, ctrlKey('s')))
	assert.Equal(t, tea.QuitMsg{}, press(t, m, keyRune('q')))
}

// TestPartMenuPointer covers the pointer while the open tab's part shows a menu. The part takes
// every click and wheel step: the wheel moves the menu's cursor, a click on an entry chooses it,
// and a click elsewhere only closes the menu.
func TestPartMenuPointer(t *testing.T) {
	t.Parallel()

	r := rigOver(t, 120, 36, &library.TracksBrowser{
		Browser: listingBrowser(source.LocalKey, 30, 30), Err: nil, Listing: library.BoardTracks(), Queries: nil,
		Total: library.TracksTotal,
	}, nil)

	r.clickText(t, "♪ Tracks", 0)
	r.clickText(t, "Local ▾", 0)
	require.NotNil(t, r.m.view.menuPart())

	col, row := r.cellOf(t, "Reckoner", 0)
	r.click(t, col, row)
	assert.Nil(t, r.m.view.menuPart(), "a click elsewhere closes the menu")
	assert.Zero(t, r.m.view.tracks.Cursor(), "and does nothing else")

	r.clickText(t, "Local ▾", 0)

	names := r.m.follower.All()
	require.Greater(t, len(names), 1)

	col, row = r.cellOf(t, names[1].Name, fullTop)
	r.wheel(t, col, row, tea.MouseWheelDown)
	r.click(t, col, row)

	assert.Nil(t, r.m.view.menuPart())

	active, ok := r.m.lineup.Active()
	require.True(t, ok)
	assert.Equal(t, names[1].Key, active.Key)
}

// TestActivateSource covers a view's ask for another active source: by its key, or by a step
// through the sources. A step of none, and the source that is active already, change nothing.
func TestActivateSource(t *testing.T) {
	t.Parallel()

	m, _ := menuModel(t)
	_, gen := m.lineup.Generation()

	assert.Nil(t, m.activateSource(panelview.ActivateSourceMsg{Key: "", Step: 0}))
	assert.Nil(t, m.activateSource(panelview.ActivateSourceMsg{Key: source.LocalKey, Step: 0}))

	_, same := m.lineup.Generation()
	assert.Equal(t, gen, same)

	drain(t, m, m.activateSource(panelview.ActivateSourceMsg{Key: "server:2", Step: 0}))

	active, _ := m.lineup.Active()
	assert.Equal(t, "server:2", active.Key)

	drain(t, m, m.activateSource(panelview.ActivateSourceMsg{Key: "", Step: -1}))

	active, _ = m.lineup.Active()
	assert.Equal(t, "server:1", active.Key)
}

// TestPartsFollow covers each part receiving every playback snapshot.
func TestPartsFollow(t *testing.T) {
	t.Parallel()

	part := viewmocks.NewMockView(t)
	vw := view{tabs: tabSpecs()}
	st := playback.State{}

	vw.register(panelview.TabRadio, part)
	part.EXPECT().Update(panelview.PlaybackMsg{State: &st}).Return(nil, true).Once()

	assert.Nil(t, vw.partsAll(panelview.PlaybackMsg{State: &st}))
}

// TestTypingPart covers the part that takes the keys while a field of it has the focus: the open
// tab's part, in a layout that draws the main panel, while it types. Another tab, a layout
// without the main panel and a part that does not type leave the keys to the TUI.
func TestTypingPart(t *testing.T) {
	t.Parallel()

	part := viewmocks.NewMockView(t)
	vw := view{tabs: tabSpecs(), tab: panelview.TabRadio}

	vw.register(panelview.TabRadio, part)
	part.EXPECT().Typing().Return(true).Once()
	assert.Equal(t, part, vw.typingPart(layout.Full))
	assert.Nil(t, vw.typingPart(layout.Mini), "a layout without the main panel types nowhere")

	vw.tab = panelview.TabQueue
	assert.Nil(t, vw.typingPart(layout.Full), "the open tab's part alone takes the keys")

	vw.tab = panelview.TabRadio
	part.EXPECT().Typing().Return(false).Once()
	assert.Nil(t, vw.typingPart(layout.Full))
}

// TestRadioDeps covers what the Radio view lists from. Each station's decoder follows its codec and
// whether ffmpeg is installed. A TUI without favorites or a station editor hands the view none.
func TestRadioDeps(t *testing.T) {
	t.Parallel()

	m, _ := newTestModel(t, "dark")
	m.opts.Favorites, m.opts.Radio.Stations, m.opts.FFmpeg = nil, nil, nil

	deps := m.radioDeps()
	assert.Nil(t, deps.Favorites)
	assert.Nil(t, deps.Adder)
	assert.Equal(t, ffmpeg.SupportNeedsFFmpeg, deps.Decoder("AAC"))
	assert.Equal(t, ffmpeg.SupportNative, deps.Decoder("MP3"))

	m.opts.FFmpeg = &ffmpeg.Decoder{}
	m.opts.Radio.Stations = radio.NewStations()
	m.opts.Favorites = favorites.NewLibrary(nil)

	deps = m.radioDeps()
	assert.NotNil(t, deps.Favorites)
	assert.NotNil(t, deps.Adder)
	assert.Equal(t, ffmpeg.SupportFFmpeg, deps.Decoder("AAC"), "ffmpeg decodes AAC once it is installed")
}
