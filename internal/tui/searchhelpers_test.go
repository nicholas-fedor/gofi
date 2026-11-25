// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	tuimocks "github.com/nicholas-fedor/gofi/internal/tui/assembly/mocks"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/library"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// searchFakes holds the browser and the searcher of each source a search model lists, by key.
type searchFakes struct {
	// browsers are the sources' browsers.
	browsers map[string]*fakeBrowser
	// searchers are the sources' searchers.
	searchers map[string]*library.Searcher
}

// searchModel builds an 80x24 model over the sources of the search boards, in display order: Local,
// Jellyfin and Navidrome in search, and Plex out of it. Each source lists 30 albums in every order
// a server offers. It finds nothing until a test sets its searcher's reply. The controller mock has
// no expectations.
func searchModel(t *testing.T) (*wiredModel, *tuimocks.MockControls, searchFakes) {
	t.Helper()

	themes, err := theme.Builtin()
	require.NoError(t, err)

	// entries lists each source with its name and whether it is in search.
	entries := []struct {
		// key is the source's key.
		key string
		// name is the source's display name.
		name string
		// inSearch is whether a search of every source asks it.
		inSearch bool
	}{
		{source.LocalKey, localName, true},
		{accounts.JellyfinKey, "Jellyfin", true},
		{library.SearchNavidromeKey, "Navidrome", true},
		{library.SearchPlexKey, "Plex", false},
	}

	fakes := searchFakes{browsers: map[string]*fakeBrowser{}, searchers: map[string]*library.Searcher{}}
	lineup := make([]source.Connection, 0, len(entries))

	for _, entry := range entries {
		browser := listingBrowser(entry.key, 30, 30)
		searcher := &library.Searcher{Reply: library.AnswerWith(0, catalog.Results{}, nil)}

		fakes.browsers[entry.key], fakes.searchers[entry.key] = browser, searcher
		lineup = append(lineup, source.Connection{
			Browser: browser, Searcher: searcher, Err: nil, Sorts: catalog.AlbumSorts(), Key: entry.key,
			Name: entry.name, Kind: "subsonic", Label: "Subsonic", Status: source.StatusUnchecked, InSearch: entry.inSearch,
		})
	}

	ctrl := tuimocks.NewMockControls(t)
	m := newWired(t, ctrl, &modelConfig{
		Listed: lineup, Log: zerolog.Nop(), Theme: "gofi", Appearance: "dark", Themes: themes,
	})

	drain(t, m, send(m, tea.WindowSizeMsg{Width: 80, Height: 24}))

	return m, ctrl, fakes
}

// send hands m one message and returns the command it starts, without running it.
func send(m *wiredModel, msg tea.Msg) tea.Cmd {
	_, cmd := m.Update(msg)

	return cmd
}

// keyCode builds the key press of a key with no text, such as enter or the arrows.
func keyCode(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code}
}

// statusOfSource returns the status of the source with key.
func statusOfSource(t *testing.T, m *wiredModel, key string) source.Status {
	t.Helper()

	src, ok := m.Follower.ByKey(key)
	require.True(t, ok)

	return src.Status
}
