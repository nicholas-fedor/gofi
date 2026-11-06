// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build linux

package mpris

import (
	"time"

	"github.com/godbus/dbus/v5"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// anchor is the position the extension last gave clients and when it held, which they move on
// from while the entry advances.
type anchor struct {
	// at is when the position held.
	at time.Time
	// position is the position then.
	position time.Duration
	// entry is the entry it belongs to.
	entry uint64
	// seeks is the controller's count of seeks then.
	seeks uint64
	// advancing reports whether the position moved on from it.
	advancing bool
}

// The extension's properties, which the Plasma widget reads beside MPRIS.
const (
	// propVersion is the extension's version.
	propVersion = "Version"
	// propUpNextTitles are the titles of the entries up next.
	propUpNextTitles = "UpNextTitles"
	// propUpNextArtists are their artists, in the same order.
	propUpNextArtists = "UpNextArtists"
	// propAdvancing reports whether the position moves on from its anchor.
	propAdvancing = "Advancing"
	// propAnchorPosition is the anchor's position in microseconds.
	propAnchorPosition = "AnchorPosition"
	// propAnchorTime is when the anchor held, in microseconds since the Unix epoch.
	propAnchorTime = "AnchorTime"
	// propSource is the display name of the current entry's source, or "".
	propSource = "Source"
)

// The extension's limits.
const (
	// extensionVersion is the version of the extension's properties.
	extensionVersion uint32 = 1
	// upNextLength is how many entries up next the extension lists, as the widget shows them.
	upNextLength = 3
	// anchorDrift is how far the position may stray from where the anchor puts it before the
	// extension gives clients a new anchor.
	anchorDrift = 1500 * time.Millisecond
)

// extension returns the extension's properties for st: the current entry's source by name, the
// entries up next, and where the position stands and whether it moves on, as the anchor gives
// it.
//
// Parameters:
//   - st: the snapshot.
//   - at: the anchor.
//   - names: names the sources, or nil to name none.
//
// Returns:
//   - map[string]dbus.Variant: the properties by name.
func extension(st *playback.State, at *anchor, names Names) map[string]dbus.Variant {
	source := ""
	if item, ok := st.NowPlaying(); ok && names != nil {
		source = names.Name(item.Source)
	}

	following := st.UpNext()
	titles := make([]string, 0, upNextLength)
	artists := make([]string, 0, upNextLength)

	for i := range min(len(following), upNextLength) {
		titles = append(titles, following[i].Item.Title)
		artists = append(artists, following[i].Item.Artist)
	}

	return map[string]dbus.Variant{
		propVersion:        dbus.MakeVariant(extensionVersion),
		propUpNextTitles:   dbus.MakeVariant(titles),
		propUpNextArtists:  dbus.MakeVariant(artists),
		propAdvancing:      dbus.MakeVariant(at.advancing),
		propAnchorPosition: dbus.MakeVariant(at.position.Microseconds()),
		propAnchorTime:     dbus.MakeVariant(at.at.UnixMicro()),
		propSource:         dbus.MakeVariant(source),
	}
}

// anchored returns the anchor for st at now. It keeps the one before while st is where that one
// puts it. It moves on a new entry, a counted seek, a change between advancing and standing
// still, or a position more than 1.5 seconds from where the anchor puts it.
//
// Parameters:
//   - before: the anchor before, or nil for none.
//   - st: the snapshot.
//   - now: when st arrived.
//
// Returns:
//   - *anchor: the anchor.
func anchored(before *anchor, st *playback.State, now time.Time) *anchor {
	advancing := st.Heard() && !st.Reconnecting
	next := &anchor{at: now, position: st.Position, entry: st.Current, seeks: st.Seeks, advancing: advancing}

	if before == nil || before.entry != next.entry || before.seeks != next.seeks || before.advancing != advancing {
		return next
	}

	expected := before.position
	if before.advancing {
		expected += now.Sub(before.at)
	}

	if gap := st.Position - expected; gap > anchorDrift || gap < -anchorDrift {
		return next
	}

	return before
}
