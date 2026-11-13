// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	albumsview "github.com/nicholas-fedor/gofi/internal/tui/panel/albums"
	panelview "github.com/nicholas-fedor/gofi/internal/tui/panel/view"
	"github.com/nicholas-fedor/gofi/internal/tui/screen/live"
)

// TestSettingsChanged covers the model following the settings. A theme the screen does not show
// repaints the whole TUI, and the one it shows changes nothing. While the Settings view previews a
// theme, the preview stays, with the new theme the one esc puts back.
func TestSettingsChanged(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	require.Equal(t, "gofi-dark", m.palette.Theme.ID)

	_, cmd := m.Update(live.SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
	assert.Equal(t, "nord", m.palette.Theme.ID, "the whole TUI repaints")
	assert.Equal(t, theme.Pick{Name: "nord", Mode: theme.ModeDark}, theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance})
	assert.Nil(t, cmd)

	m.Update(live.SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
	assert.Equal(t, "nord", m.palette.Theme.ID, "the theme on screen stays")

	press(t, m, keyRune(','))
	press(t, m, keyCode(tea.KeyDown))

	preview := m.palette.Theme.ID
	require.NotEqual(t, "nord", preview)

	m.Update(live.SettingsMsg{Pick: theme.Pick{Name: "gofi", Mode: theme.ModeDark}})
	assert.Equal(t, preview, m.palette.Theme.ID, "the preview stays")

	press(t, m, keyCode(tea.KeyEscape))
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "esc puts back the theme the settings hold")
	assert.Equal(t, theme.Pick{Name: "gofi", Mode: theme.ModeDark}, theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance})
}

// TestSettingsChangedOverTheFirstRun covers a change while the first run previews a theme: the
// preview stays, and the new theme is the one Skip puts back.
func TestSettingsChangedOverTheFirstRun(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	require.NotNil(t, rig.model.view.welcome)

	shown := rig.model.palette.Theme.ID

	rig.model.Update(live.SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
	assert.Equal(t, shown, rig.model.palette.Theme.ID)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, "nord", rig.model.opts.Theme, "Skip puts back the theme the settings hold")
	assert.Equal(t, theme.ModeDark, rig.model.opts.Appearance)
}

// TestSettingsChangedReadsSources covers the Sources view, while it is the open tab, reading its
// details again after a change, since they show the music folders.
func TestSettingsChangedReadsSources(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.model.openTab(panelview.TabSources)

	_, cmd := rig.model.Update(live.SettingsMsg{Pick: theme.Pick{Name: "gofi", Mode: theme.ModeDark}})
	require.NotNil(t, cmd)

	_, ok := rig.model.view.sources.Update(cmd())
	assert.True(t, ok, "the view reads its details again")
}

// TestRadioReload covers the Radio view listing the stations again after a gofi radio command
// changed them, once it has listed them, and leaving the list to its first opening otherwise.
func TestRadioReload(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)

	_, cmd := m.Update(ask.ChangedMsg{Kind: changes.KindStations})
	assert.Nil(t, cmd, "a Radio view that never listed its stations lists them when it opens")

	drain(t, m, m.view.radio.Load())

	_, cmd = m.Update(ask.ChangedMsg{Kind: changes.KindStations})
	require.NotNil(t, cmd)

	_, ok := m.view.radio.Update(cmd())
	assert.True(t, ok, "the view lists the stations again")
}

// notInSearchWord is how a card says a search of every source leaves its source out.
const notInSearchWord = "not in search"

// TestLocalSearchInModel covers the model following search.local after a change made elsewhere,
// such as through gofi config set. The music folders leave search and join it again. The search's
// members and the Local card on the Sources view show that at once. The server's place in search
// stays as it was.
func TestLocalSearchInModel(t *testing.T) {
	t.Parallel()

	m, _ := sourcesModel(t)

	pressAndLoad(t, m, tabPress(panelview.TabSources))
	require.NotContains(t, plainFrame(m), notInSearchWord)

	_, cmd := m.Update(ask.LocalSearchMsg{On: false})
	assert.Nil(t, cmd)

	src, ok := m.follower.ByKey(source.LocalKey)
	require.True(t, ok)
	assert.False(t, src.InSearch)
	assert.False(t, m.lineup.Participants()[0].InSearch, "the search leaves the music folders out")
	assert.True(t, m.lineup.Participants()[1].InSearch, "the server stays in search")
	assert.Contains(t, plainFrame(m), notInSearchWord, "the Local card says so")

	m.Update(ask.LocalSearchMsg{On: false})
	assert.False(t, m.lineup.Participants()[0].InSearch, "the same value changes nothing")

	m.Update(ask.LocalSearchMsg{On: true})
	assert.True(t, m.lineup.Participants()[0].InSearch, "the music folders join search again")
	assert.NotContains(t, plainFrame(m), notInSearchWord)
}

// TestNewFollowsRegistry covers a TUI that follows the source registry. A source added through the
// running gofi, such as by gofi source add, shows without a restart. A removed active source makes
// the next one active and lists it, with every album: an artist of the removed source filters
// nothing.
func TestNewFollowsRegistry(t *testing.T) {
	t.Parallel()

	_, opts := sessionOptions(t, zerolog.Nop())

	registry, ok := opts.Sources.(*source.Registry)
	require.True(t, ok)

	m, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	<-m.listings

	registry.Put(&source.Connection{
		Key: "subsonic:9", Name: "Den", Kind: "subsonic", Label: "Subsonic", Status: source.StatusUnchecked, InSearch: true,
	})

	m.liveMsg(ask.ListedMsg{Listing: <-m.listings})

	_, ok = m.follower.ByKey("subsonic:9")
	assert.True(t, ok, "a source added elsewhere shows")

	m.view.albums.Filter(albumsview.Artist{Ref: "Air", Name: "Air"})
	registry.Remove(source.LocalKey)

	cmd, handled := m.liveMsg(ask.ListedMsg{Listing: <-m.listings})
	assert.True(t, handled)
	assert.NotNil(t, cmd, "the new active source lists")
	assert.Empty(t, m.view.albums.Artist().Ref, "the removed source's artist filters nothing")

	active, ok := m.lineup.Active()
	require.True(t, ok)
	assert.Equal(t, "subsonic:9", active.Key)
}

// TestLiveSearchChange covers a source a gofi source command put in search reaching the Sources
// view, which marks the source as the lineup lists it.
func TestLiveSearchChange(t *testing.T) {
	t.Parallel()

	m, _ := browsingModel(t, listingBrowser(source.LocalKey, 3, 3))
	m.follower.MarkInSearch(source.LocalKey, false)

	_, took := m.liveMsg(live.SearchMsg{Key: source.LocalKey, On: true})
	require.True(t, took)

	src, ok := m.follower.ByKey(source.LocalKey)
	require.True(t, ok)
	assert.True(t, src.InSearch)
}
