// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
)

// snapshot is what the widget shows, as the Snapshot property holds it in JSON. It carries no
// ref, link or error text of a source, only what the widget draws.
//
//nolint:tagliatelle // The plasmoid reads these names.
type snapshot struct {
	// Track is what plays, or nil while nothing is current.
	Track *track `json:"track"`
	// Status is stopped, playing or paused.
	Status string `json:"status"`
	// Repeat is off, all or one.
	Repeat string `json:"repeat"`
	// UpNext are the entries that play after the current one, at most [upNextLength].
	UpNext []entry `json:"upNext"`
	// Version is the snapshot format's version, which the plasmoid checks.
	Version int `json:"v"`
	// PositionMs is the current entry's elapsed time at AtMs, in milliseconds.
	PositionMs int64 `json:"positionMs"`
	// DurationMs is the current entry's length in milliseconds, or 0 when unknown.
	DurationMs int64 `json:"durationMs"`
	// AtMs is when PositionMs held, in milliseconds since the Unix epoch.
	AtMs int64 `json:"atMs"`
	// Volume is the output gain from 0 to 1.
	Volume float64 `json:"volume"`
	// Advancing reports whether the position moves on from AtMs: the entry is heard and its
	// stream is not redialing.
	Advancing bool `json:"advancing"`
	// Loading reports whether the current entry is opening.
	Loading bool `json:"loading"`
	// Shuffle reports whether shuffle mode is on.
	Shuffle bool `json:"shuffle"`
	// CanOpen reports whether Open opens the TUI, which only gofi serve does.
	CanOpen bool `json:"canOpen"`
	// CanQuit reports whether Quit stops gofi, which only gofi serve does.
	CanQuit bool `json:"canQuit"`
}

// track is the current entry as the widget shows it.
type track struct {
	// Title is the title, or what a live stream says is on air.
	Title string `json:"title"`
	// Artist is the artist, or a live stream's station.
	Artist string `json:"artist"`
	// Album is the album, or "".
	Album string `json:"album"`
	// Source is the source's display name, such as Navidrome.
	Source string `json:"source"`
	// ArtURL is the file URL of the cover, or "" when no file holds it.
	ArtURL string `json:"artUrl"`
	// Year is the release year, or 0 when unknown.
	Year int `json:"year"`
}

// entry is an entry of Up next.
type entry struct {
	// Title is the title.
	Title string `json:"title"`
	// Artist is the artist, or "".
	Artist string `json:"artist"`
}

// The snapshot format.
const (
	// snapshotVersion is the version of the snapshot format.
	snapshotVersion = 1
	// upNextLength is how many entries Up next holds, as the widget's board shows them.
	upNextLength = 3
)

// snapshotOf describes a playback snapshot for the widget.
//
// Parameters:
//   - st: the playback snapshot.
//   - art: finds the cover's file, or nil.
//   - at: when st held.
//   - serve: whether gofi runs as gofi serve, which the widget can open and quit.
//
// Returns:
//   - snapshot: the widget's snapshot.
func snapshotOf(st *playback.State, art ArtFinder, at time.Time, serve bool) snapshot {
	snap := snapshot{
		Track: nil, Status: st.Status.String(), Repeat: st.Repeat.String(), UpNext: []entry{},
		Version: snapshotVersion, PositionMs: st.Position.Milliseconds(), DurationMs: 0, AtMs: at.UnixMilli(),
		Volume: st.Volume, Advancing: st.Heard() && !st.Reconnecting, Loading: st.Loading, Shuffle: st.Shuffle,
		CanOpen: serve, CanQuit: serve,
	}

	if item, ok := st.NowPlaying(); ok {
		snap.Track = &track{
			Title: item.Title, Artist: item.Artist, Album: item.Album, Source: accounts.SourceLabel(item.Source),
			ArtURL: artURL(&item, art), Year: item.Year,
		}
		snap.DurationMs = cmp.Or(st.Duration, item.Duration).Milliseconds()
	}

	following := st.UpNext()

	for i := range min(len(following), upNextLength) {
		item := &following[i].Item

		snap.UpNext = append(snap.UpNext, entry{Title: item.Title, Artist: item.Artist})
	}

	return snap
}

// encode returns the snapshot in JSON.
//
// Returns:
//   - string: the JSON.
//   - error: the encoding failure.
func (s *snapshot) encode() (string, error) {
	raw, err := json.Marshal(s)
	if err != nil {
		return "", fmt.Errorf("encode the widget's snapshot: %w", err)
	}

	return string(raw), nil
}

// artURL returns the file URL of an item's cover.
//
// Parameters:
//   - item: the item.
//   - art: finds the cover's file, or nil.
//
// Returns:
//   - string: the URL, or "" when no file holds the cover.
func artURL(item *playback.Item, art ArtFinder) string {
	if art == nil || item.AlbumRef == "" {
		return ""
	}

	path, ok := art(item.Source, item.AlbumRef)
	if !ok || !filepath.IsAbs(path) {
		return ""
	}

	link := url.URL{
		Scheme: "file", Opaque: "", User: nil, Host: "", Path: filepath.ToSlash(path), RawPath: "", OmitHost: false,
		ForceQuery: false, RawQuery: "", Fragment: "", RawFragment: "",
	}

	return link.String()
}
