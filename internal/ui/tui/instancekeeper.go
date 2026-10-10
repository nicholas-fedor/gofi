// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/stations"
)

// stationsChangedMsg tells the model that a gofi radio command changed the stations while the TUI
// runs.
type stationsChangedMsg struct{}

// instanceKeeper makes the changes the gofi source search, radio and library scan commands ask
// the running gofi for over its socket, through the admins the TUI's own views use, and tells the
// TUI of each one, so it shows at once. None of them touches a credential.
type instanceKeeper struct {
	// accounts puts the sources in search or leaves them out.
	accounts *accountAdmin
	// library holds the stations and scans the music folders.
	library *libraryAdmin
	// send hands a message to the TUI, such as [tea.Program.Send].
	send func(tea.Msg)
}

// The running gofi makes the changes its socket asks for.
var _ ipc.Keeper = (*instanceKeeper)(nil)

// AddStation adds a station with the details the user gave, which the Radio view lists at once.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//   - rawURL: the stream address.
//   - details: the genre and country the user gave, each "" when not given.
//
// Returns:
//   - stations.Station: the station added.
//   - error: a stations error such as [stations.ErrExists], or the write failure.
func (k *instanceKeeper) AddStation(
	ctx context.Context, name, rawURL string, details stations.Details,
) (stations.Station, error) {
	station, err := stations.AddDetailed(ctx, k.library.db, name, rawURL, details)
	if err != nil {
		return stations.Station{}, err //nolint:wrapcheck // stations errors already say what failed.
	}

	k.send(stationsChangedMsg{})

	return station, nil
}

// ImportStations adds the stations of a playlist, leaving out each whose name a station has,
// and the Radio view lists the ones added at once.
//
// Parameters:
//   - ctx: bounds the writes.
//   - entries: the playlist's stations.
//
// Returns:
//   - stations.Tally: how many were added and how many left out.
//   - error: a stations error such as [stations.ErrBadURL], or the write failure.
func (k *instanceKeeper) ImportStations(ctx context.Context, entries []stations.Entry) (stations.Tally, error) {
	tally, err := stations.AddAll(ctx, k.library.db, entries)
	if tally.Added > 0 {
		k.send(stationsChangedMsg{})
	}

	return tally, err //nolint:wrapcheck // stations errors already say what failed.
}

// RemoveStation removes a station, which leaves the Radio view at once.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//
// Returns:
//   - error: [stations.ErrNoStation], or the write failure.
func (k *instanceKeeper) RemoveStation(ctx context.Context, name string) error {
	err := stations.Remove(ctx, k.library.db, name)
	if err != nil {
		return err //nolint:wrapcheck // stations errors already say what failed.
	}

	k.send(stationsChangedMsg{})

	return nil
}

// ScanLibrary indexes the music folders, or the OS music folder when none are set, as gofi
// library scan does without a running gofi, and the Local card shows how far it has come. When
// the scan changed the index, the local files are counted and, while they are the active
// source, listed again, as after the first run's scan.
//
// Parameters:
//   - ctx: stops the scan.
//   - progress: receives how many audio files the scan has come to, and how many there are.
//
// Returns:
//   - library.Result: what the scan found.
//   - error: a scan running already, [library.ErrNoFolders], or the count or scan failure.
func (k *instanceKeeper) ScanLibrary(ctx context.Context, progress func(found, total int)) (library.Result, error) {
	res, err := k.library.scanFolders(ctx, newScanMeter(k.send, progress))
	if err != nil {
		return library.Result{}, err
	}

	k.send(libraryScannedMsg{err: nil, changed: changedIndex(&res)})

	return res, nil
}

// SetInSearch records whether a search of every source asks the music folders, for local in any
// case, or the server called name, and the search asks the new members from its next query, as
// after the Sources view's i. Nothing reaches a server or the secrets store.
//
// Parameters:
//   - ctx: bounds the lookup and the write.
//   - name: local, or the server's name.
//   - on: whether the source is in search.
//
// Returns:
//   - string: local, or the server's name.
//   - error: [accounts.ErrNoAccount], or the settings or database failure.
func (k *instanceKeeper) SetInSearch(ctx context.Context, name string, on bool) (string, error) {
	key, shown := local.Name, accounts.LocalName

	if !strings.EqualFold(name, accounts.LocalName) {
		acct, err := accounts.Find(ctx, k.library.db, name)
		if err != nil {
			return "", err //nolint:wrapcheck // accounts errors already say what failed.
		}

		key, shown = remote.Key(&acct), acct.Name
	}

	err := k.accounts.SetInSearch(ctx, key, on)
	if err != nil {
		return "", err
	}

	k.send(sourceSearchMsg{err: nil, key: key, on: on})

	return shown, nil
}

// reload lists the stations again once the view has listed them, such as after a gofi radio
// command changed them. A view that has not listed them yet lists them when it opens.
//
// Returns:
//   - tea.Cmd: the command that lists the stations, or nil.
func (s *radioState) reload() tea.Cmd {
	if !s.loaded {
		return nil
	}

	return s.load()
}
