// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// keeperRig is an instance keeper over the admins of a test, and the messages it sent the TUI.
type keeperRig struct {
	// keeper is the keeper.
	keeper *instanceKeeper
	// sent are the messages it sent, in order.
	sent []tea.Msg
}

// newKeeperRig returns a keeper over the account admin of an admin fixture, which has the
// Navidrome and Jellyfin servers, and a library admin over the same database.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *keeperRig: the rig.
//   - *adminFixture: the fixture.
func newKeeperRig(t *testing.T) (*keeperRig, *adminFixture) {
	t.Helper()

	f := newAdminFixture(t)
	rig := &keeperRig{keeper: nil, sent: nil}
	rig.keeper = &instanceKeeper{
		accounts: f.admin,
		library:  newLibraryAdmin(f.db, f.cfg, nil),
		send:     func(msg tea.Msg) { rig.sent = append(rig.sent, msg) },
	}

	return rig, f
}

// TestKeeperSetInSearch covers putting the music folders, by local in any case, and a server, by
// its name, in search or leaving them out: each change tells the TUI the source's key, as the
// Sources view's i does, and a name no source has tells it nothing.
func TestKeeperSetInSearch(t *testing.T) {
	t.Parallel()

	rig, f := newKeeperRig(t)
	ctx := t.Context()

	shown, err := rig.keeper.SetInSearch(ctx, "LOCAL", false)
	require.NoError(t, err)
	assert.Equal(t, accounts.LocalName, shown)

	on, err := f.cfg.Bool(ctx, searchLocalKey)
	require.NoError(t, err)
	assert.False(t, on)

	shown, err = rig.keeper.SetInSearch(ctx, "Navidrome", false)
	require.NoError(t, err)
	assert.Equal(t, "Navidrome", shown)

	acct, err := accounts.Find(ctx, f.db, "Navidrome")
	require.NoError(t, err)
	assert.False(t, acct.InSearch)

	_, err = rig.keeper.SetInSearch(ctx, "plex", true)
	require.ErrorIs(t, err, accounts.ErrNoAccount)

	assert.Equal(t, []tea.Msg{
		sourcesview.SearchMsg{Err: nil, Key: sources.LocalKey, On: false},
		sourcesview.SearchMsg{Err: nil, Key: f.navidrome, On: false},
	}, rig.sent)
}

// TestKeeperStations covers adding a station with its details, importing a playlist with a
// name taken left out, and removing a station, each telling the TUI the stations changed, while
// an import that adds nothing and a refusal tell it nothing.
func TestKeeperStations(t *testing.T) {
	t.Parallel()

	rig, f := newKeeperRig(t)
	ctx := t.Context()

	station, err := rig.keeper.AddStation(ctx, " Groove Salad ", "https://ice.somafm.com/groovesalad-128-mp3",
		stations.Details{Genre: "Ambient", Country: "us"})
	require.NoError(t, err)
	assert.Equal(t, "Groove Salad", station.Name)
	assert.Equal(t, "US", station.Country)

	_, err = rig.keeper.AddStation(ctx, "Groove Salad", "https://ice.somafm.com/x", stations.Details{})
	require.ErrorIs(t, err, stations.ErrExists)

	entries := []stations.Entry{
		{Name: "Groove Salad", URL: "https://ice.somafm.com/groovesalad-256-mp3"},
		{Name: "Drone Zone", URL: "https://ice.somafm.com/dronezone-128-mp3"},
	}

	tally, err := rig.keeper.ImportStations(ctx, entries)
	require.NoError(t, err)
	assert.Equal(t, stations.Tally{Added: 1, Skipped: 1}, tally)

	tally, err = rig.keeper.ImportStations(ctx, entries)
	require.NoError(t, err)
	assert.Equal(t, stations.Tally{Added: 0, Skipped: 2}, tally)

	require.NoError(t, rig.keeper.RemoveStation(ctx, "Drone Zone"))
	require.ErrorIs(t, rig.keeper.RemoveStation(ctx, "Drone Zone"), stations.ErrNoStation)

	all, err := stations.List(ctx, f.db)
	require.NoError(t, err)
	require.Len(t, all, 1)

	assert.Equal(t, []tea.Msg{stationsChangedMsg{}, stationsChangedMsg{}, stationsChangedMsg{}}, rig.sent)
}

// TestKeeperScanLibrary covers a scan of the music folders with its progress counted against
// the files the count found, which the Local card shows from 0 to 100 percent before the TUI
// hears the scan changed the index. A second scan that finds nothing new tells the TUI nothing
// changed, and a scan that fails tells it nothing.
func TestKeeperScanLibrary(t *testing.T) {
	t.Parallel()

	setup, _, tree := setupFixture(t)
	ctx := t.Context()

	var sent []tea.Msg

	keeper := &instanceKeeper{accounts: nil, library: setup, send: func(msg tea.Msg) { sent = append(sent, msg) }}

	require.NoError(t, setup.KeepFolders(ctx, []string{tree}))

	var found, total int

	res, err := keeper.ScanLibrary(ctx, func(at, of int) { found, total = at, of })
	require.NoError(t, err)
	assert.Positive(t, res.Added)
	assert.Positive(t, total)
	assert.Equal(t, total, found, "the scan came to every file the count found")
	require.GreaterOrEqual(t, len(sent), 3)
	assert.Equal(t, scanProgressMsg{percent: 0, running: true}, sent[0])
	assert.Equal(t, scanProgressMsg{percent: fullPercent, running: false}, sent[len(sent)-2])
	assert.Equal(t, libraryScannedMsg{err: nil, changed: true}, sent[len(sent)-1])

	sent = nil

	_, err = keeper.ScanLibrary(ctx, func(int, int) {})
	require.NoError(t, err)
	assert.Equal(t, libraryScannedMsg{err: nil, changed: false}, sent[len(sent)-1], "the files are indexed already")

	require.True(t, setup.scanning.take())

	sent = nil

	_, err = keeper.ScanLibrary(ctx, func(int, int) {})
	require.ErrorIs(t, err, errScanning)
	assert.Empty(t, sent)
}

// TestRadioReload covers the Radio view listing the stations again after a gofi radio command
// changed them, once it has listed them, and leaving the list to its first opening otherwise.
func TestRadioReload(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)

	_, cmd := m.Update(stationsChangedMsg{})
	assert.Nil(t, cmd, "a Radio view that never listed its stations lists them when it opens")

	drain(t, m, m.view.radio.Load())

	_, cmd = m.Update(stationsChangedMsg{})
	require.NotNil(t, cmd)

	_, ok := m.view.radio.Update(cmd())
	assert.True(t, ok, "the view lists the stations again")
}
