// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

// The keys gofi's built-in sources register under, which queue items name as their source. An
// account's source registers under the account's own key instead, such as "subsonic:3". That key
// never takes one of these.
const (
	// LocalKey is the key of the local music folders. A local item's ref is the file's absolute
	// path.
	LocalKey = "local"
	// RadioKey is the key of internet radio. A station's ref is its stream address.
	RadioKey = "radio"
	// PodcastKey is the key of podcasts. An episode's ref is its ID.
	PodcastKey = "podcast"
	// PlaylistsKey is the key of gofi's own playlists as a source, beside the sources that play
	// their entries.
	PlaylistsKey = "gofi"
)

// The labels of gofi's built-in sources, as gofi names their kinds.
const (
	// LocalLabel names the local music folders.
	LocalLabel = "Local"
	// RadioLabel names internet radio.
	RadioLabel = "Internet radio"
)
