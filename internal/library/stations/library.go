// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stations

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
)

// Library keeps the radio stations, for the running gofi's TUI and commands and for a command
// that runs without it. It adds, changes, removes and imports them, and tells of each change. It
// reads the playlists an import names. It lists the stations.
type Library struct {
	// db is the open store, which holds the stations.
	db *store.Store
	// changed hears of each change the library makes.
	changed func()
}

// maxPlaylist is the most bytes read of a playlist file, far more than a list of stations takes.
const maxPlaylist = 1 << 20

// NewLibrary returns the library of the stations db holds.
//
// Parameters:
//   - db: the open store.
//
// Returns:
//   - *Library: the library.
func NewLibrary(db *store.Store) *Library {
	return &Library{db: db, changed: func() {}}
}

// AddStation records a station with the details known of it, and tells of the change. The
// details left out stay unknown until the station's stream reports them.
//
// Parameters:
//   - ctx: bounds the write.
//   - name: the station name.
//   - rawURL: the stream address.
//   - details: what is known of the station, such as the genre and the country the user gave.
//
// Returns:
//   - Station: the station added.
//   - error: [ErrBadName], [ErrBadURL], [ErrBadGenre], [ErrBadCountry], [ErrBadDetails],
//     [ErrExists], or the write failure.
func (l *Library) AddStation(ctx context.Context, name, rawURL string, details Details) (Station, error) {
	station, err := l.add(ctx, name, rawURL, details)
	if err != nil {
		return Station{}, err
	}

	l.changed()

	return station, nil
}

// Find returns the station the user keeps with an ID, as a play or a favorite names it. It looks
// the station up through [FindID].
//
// Parameters:
//   - ctx: bounds the query.
//   - ref: the station's ID.
//
// Returns:
//   - Station: the station.
//   - error: [ErrGone], or another [FindID] failure.
func (l *Library) Find(ctx context.Context, ref string) (Station, error) {
	return FindID(ctx, l.db, ref)
}

// Keep returns the station the user added with a stream address. When the stations do not hold
// it, Keep adds it first, as it does for a station found in a directory and made a favorite.
//
// Parameters:
//   - ctx: bounds the lookups and the add.
//   - entry: the station's name and stream address.
//   - details: what a directory lists of the station.
//
// Returns:
//   - Station: the station.
//   - error: [ErrExists] for a name another station has, or the lookup or add failure.
func (l *Library) Keep(ctx context.Context, entry *Entry, details Details) (Station, error) {
	station, err := FindURL(ctx, l.db, entry.URL)

	switch {
	case err == nil:
		return station, nil
	case !errors.Is(err, ErrNotAdded):
		return Station{}, fmt.Errorf("find station: %w", err)
	default:
	}

	station, err = l.AddStation(ctx, entry.Name, entry.URL, details)
	if err != nil {
		return Station{}, fmt.Errorf("add station: %w", err)
	}

	return station, nil
}

// OnChange names what hears of each change the library makes, such as the TUI, which lists the
// stations again. It is set before the library is used. A library given none tells nothing.
//
// Parameters:
//   - changed: hears of each change.
func (l *Library) OnChange(changed func()) {
	l.changed = changed
}

// ReadPlaylist reads the stations of a playlist file, as gofi radio import does. A path that
// starts with ~ starts in the home directory, and a relative one in the working directory.
//
// Parameters:
//   - ctx: ends the read before it starts once canceled.
//   - path: the playlist's path, such as ~/Music/radio/stations.m3u.
//
// Returns:
//   - []Entry: the stations, in playlist order.
//   - error: [ErrNoEntries], a missing file as [os.ErrNotExist] reports it, or the read failure.
func (l *Library) ReadPlaylist(ctx context.Context, path string) ([]Entry, error) {
	err := ctx.Err()
	if err != nil {
		return nil, fmt.Errorf("read the playlist: %w", err)
	}

	full, err := settings.ExpandPath(strings.TrimSpace(path))
	if err != nil {
		return nil, fmt.Errorf("find the playlist: %w", err)
	}

	file, err := os.Open(full)
	if err != nil {
		return nil, fmt.Errorf("open the playlist: %w", err)
	}

	defer func() { _ = file.Close() }()

	return ReadPlaylist(io.LimitReader(file, maxPlaylist))
}

// Station returns the queue item for the radio station with name.
//
// Parameters:
//   - ctx: bounds the query.
//   - name: the station name.
//
// Returns:
//   - playback.Item: the station, played from its stream URL, with the codec and bitrate known
//     of its stream, as the Radio view plays it.
//   - error: [ErrNoStation], or the query failure.
func (l *Library) Station(ctx context.Context, name string) (playback.Item, error) {
	station, err := Find(ctx, l.db, name)
	if err != nil {
		return playback.Item{}, err
	}

	return Item(station.Name, station.URL, station.Codec, station.Kbps), nil
}

// Stations returns every station by name through [List]. Each has the details the user gave or
// the station's stream reported. A detail neither one gave stays blank.
//
// Parameters:
//   - ctx: bounds the query.
//
// Returns:
//   - []Station: the stations.
//   - error: the query failure.
func (l *Library) Stations(ctx context.Context) ([]Station, error) {
	return List(ctx, l.db)
}
