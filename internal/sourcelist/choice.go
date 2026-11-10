// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcelist

import "github.com/nicholas-fedor/gofi/internal/source"

// Choice is one source as the source menu and the sidebar list it.
type Choice struct {
	// Key is the key of the source, such as "local" or "subsonic:3".
	Key string
	// Name is the display name of the source.
	Name string
	// Host is the host name of a server, such as music.home.lan, or "" for the local files.
	Host string
	// Count is what the entry shows the source lists. In the sidebar, it is how many of the kind
	// the open view counts. In the source menu, it is how many albums, or how many playlists in
	// the Playlists view's menu. It is 0 while it is not known.
	Count int
	// Status is what the last call said about the source.
	Status source.Status
	// Counted reports whether Count is known.
	Counted bool
}

// ChoiceOf returns how the sidebar and the source menu list a source.
//
// Parameters:
//   - src: the source.
//   - total: reads the count the entry shows, by the source's key.
//
// Returns:
//   - Choice: the entry.
func ChoiceOf(src *source.Connection, total func(key string) (int, bool)) Choice {
	count, counted := total(src.Key)

	return Choice{
		Key: src.Key, Name: src.Name, Host: src.Host, Count: count, Status: src.Status, Counted: counted,
	}
}
