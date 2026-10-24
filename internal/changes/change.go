// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package changes

import "github.com/nicholas-fedor/gofi/internal/sources/local/watch"

// Kind is what changed.
type Kind int

// Change is one change made outside the TUI. Its Kind says which of its fields hold a value.
type Change struct {
	// Key is the source a command put in search or took out, for [KindSearch].
	Key string
	// Watch is how the running gofi keeps the music folders current, for [KindWatch].
	Watch watch.Status
	// Kind is what changed.
	Kind Kind
	// Percent is how far a whole scan of the music folders has come, from 0 to 100, for
	// [KindProgress].
	Percent int
	// Running reports whether the scan runs, for [KindProgress]. The last change of a scan says
	// it ended.
	Running bool
	// Changed reports whether the scan added, changed or removed a track, for [KindScanned].
	Changed bool
	// On reports whether a search of every source asks the source, for [KindSearch].
	On bool
}

// What a change is.
const (
	// KindFavorites is a gofi favorite command changing the favorites.
	KindFavorites Kind = iota + 1
	// KindHistory is a play recorded, or a gofi history command changing the plays.
	KindHistory
	// KindPlaylists is a gofi playlist command changing gofi's own playlists.
	KindPlaylists
	// KindStations is a gofi radio command changing the stations.
	KindStations
	// KindProgress is how far a whole scan of the music folders has come.
	KindProgress
	// KindScanned is a scan of the music folders ending.
	KindScanned
	// KindSearch is a gofi source command putting a source in search or taking it out.
	KindSearch
	// KindWatch is how the running gofi keeps the music folders current.
	KindWatch
)
