// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"path/filepath"

	"github.com/godbus/dbus/v5"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// propArtURL is the metadata entry that names the current entry's cover.
const propArtURL = "mpris:artUrl"

// player returns the properties of the org.mpris.MediaPlayer2.Player interface for a snapshot,
// with the file URL of the current entry's cover in its metadata once the art cache keeps it.
//
// Parameters:
//   - st: the snapshot.
//
// Returns:
//   - map[string]dbus.Variant: the properties by name.
func (s *server) player(st *playback.State) map[string]dbus.Variant {
	props := playerProps(st)

	link, ok := artURL(st, s.art)
	if !ok {
		return props
	}

	meta := metadata(st)

	meta[propArtURL] = dbus.MakeVariant(link)
	props[propMetadata] = dbus.MakeVariant(meta)

	return props
}

// artURL returns the file URL of the current entry's cover, from the file the art cache keeps
// it in. It is never a server's URL, which would carry the server's address or its credentials.
//
// Parameters:
//   - st: the snapshot.
//   - find: finds the file of an album's cover, or nil.
//
// Returns:
//   - string: the file URL.
//   - bool: whether the current entry's cover is kept in a file. It is also false without a
//     current entry, a finder or an album ref, as for a radio station.
func artURL(st *playback.State, find ArtFinder) (string, bool) {
	idx := st.Index()
	if find == nil || idx < 0 {
		return "", false
	}

	item := &st.Queue[idx].Item
	if item.AlbumRef == "" {
		return "", false
	}

	path, ok := find(item.Source, item.AlbumRef)
	if !ok || !filepath.IsAbs(path) {
		return "", false
	}

	return fileLink(path), true
}
