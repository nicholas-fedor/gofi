// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/local/watch"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// TestRouterKeeps covers what lands while no program runs: it is kept in order, with only the
// latest scan progress and watch status, and handed to the next program as it attaches, which
// then takes what lands at once.
func TestRouterKeeps(t *testing.T) {
	t.Parallel()

	route := newRouter()
	status := watch.Status{Folders: nil, PollEvery: 0, Watching: true}

	route.deliver(stationsChangedMsg{})
	route.deliver(scanProgressMsg{percent: 10, running: true})
	route.deliver(libraryWatchMsg{status: status})
	route.deliver(scanProgressMsg{percent: 90, running: true})
	route.deliver(playlistsChangedMsg{})

	var sent []tea.Msg

	kept := route.attach(func(msg tea.Msg) { sent = append(sent, msg) })
	assert.Equal(t, []tea.Msg{
		stationsChangedMsg{},
		scanProgressMsg{percent: 90, running: true},
		libraryWatchMsg{status: status},
		playlistsChangedMsg{},
	}, kept)

	route.deliver(historyChangedMsg{})
	assert.Equal(t, []tea.Msg{historyChangedMsg{}}, sent)

	route.detach()
	route.deliver(favoritesChangedMsg{})
	assert.Equal(t, []tea.Msg{favoritesChangedMsg{}}, route.attach(func(tea.Msg) {}))
}

// TestRouterKeepsChangesOnce covers a long detach, such as gofi serve playing for days with no
// terminal attached: each kind of change is kept once however often it lands, a scan that
// changed nothing keeps an earlier scan's change, and the search of each source is kept once.
func TestRouterKeepsChangesOnce(t *testing.T) {
	t.Parallel()

	route := newRouter()

	for range 1000 {
		route.deliver(historyChangedMsg{})
		route.deliver(favoritesChangedMsg{})
	}

	route.deliver(libraryScannedMsg{err: nil, changed: true})
	route.deliver(libraryScannedMsg{err: nil, changed: false})
	route.deliver(sourcesview.SearchMsg{Err: nil, Key: "subsonic:1", On: true})
	route.deliver(sourcesview.SearchMsg{Err: nil, Key: "subsonic:2", On: true})
	route.deliver(sourcesview.SearchMsg{Err: nil, Key: "subsonic:1", On: false})

	assert.Equal(t, []tea.Msg{
		historyChangedMsg{},
		favoritesChangedMsg{},
		libraryScannedMsg{err: nil, changed: true},
		sourcesview.SearchMsg{Err: nil, Key: "subsonic:1", On: false},
		sourcesview.SearchMsg{Err: nil, Key: "subsonic:2", On: true},
	}, route.attach(func(tea.Msg) {}))
}

// TestRouterRoute covers the results of commands: a result is the program's own while the
// program that started it runs, goes to the program that runs now once it has ended, is kept
// while none runs, and a quit or nothing is dropped. A batch's commands are routed for the
// program that started the batch.
func TestRouterRoute(t *testing.T) {
	t.Parallel()

	route := newRouter()
	route.attach(func(tea.Msg) { assert.Fail(t, "the first program takes its own results") })

	toFirst := route.wrap(func() tea.Msg { return stationsChangedMsg{} })
	quitFirst := route.wrap(tea.Quit)
	batch := route.wrap(tea.Batch(func() tea.Msg { return historyChangedMsg{} }, func() tea.Msg { return nil }))

	assert.Equal(t, tea.Msg(stationsChangedMsg{}), toFirst())

	inner, ok := batch().(tea.BatchMsg)
	require.True(t, ok)
	require.Len(t, inner, 2)

	route.detach()

	assert.Nil(t, toFirst(), "a result after its program ended goes elsewhere")
	assert.Nil(t, quitFirst(), "a quit after its program ended is dropped")
	assert.Nil(t, inner[0]())
	assert.Nil(t, inner[1]())

	var sent []tea.Msg

	kept := route.attach(func(msg tea.Msg) { sent = append(sent, msg) })
	assert.Equal(t, []tea.Msg{stationsChangedMsg{}, historyChangedMsg{}}, kept)

	assert.Nil(t, toFirst())
	assert.Equal(t, []tea.Msg{stationsChangedMsg{}}, sent, "the program that runs now takes it")
	assert.Nil(t, route.wrap(nil))
}

// TestRouted covers the model as a routed program runs it: it starts, takes messages and draws
// as the model does.
func TestRouted(t *testing.T) {
	t.Parallel()

	_, opts := sessionOptions(t, zerolog.Nop())

	m, err := New(t.Context(), nil, opts)
	require.NoError(t, err)

	r := routed{model: m, route: newRouter()}
	r.route.attach(func(tea.Msg) {})

	assert.NotNil(t, r.Init())

	next, _ := r.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	assert.Equal(t, r, next)
	assert.Equal(t, 120, m.width)
	assert.Equal(t, m.View().Content, r.View().Content)
	m.opts.Appearance = "dark"
	assert.Nil(t, r.Init(), "a model that ran already warns of nothing again")
}
