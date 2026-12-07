// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrollbar

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
)

// To is the window a press or a drag on a scrollbar asks its list to show.
type To struct {
	// ID names the list, as its [Bar] did.
	ID any
	// First is the first row to show.
	First int
	// Visible is how many rows show.
	Visible int
	// Moving reports whether a drag still moves the thumb. The list then shows the window and
	// waits to load the rows it misses until the thumb rests, as [To.Load] decides.
	Moving bool
}

// Y is the pointer's place down the screen, finer than a row where the terminal reports the
// pointer in pixels.
type Y struct {
	// Pos is the place, in parts of a row, counted from the top of the screen.
	Pos int
	// Parts is how many parts a row holds: the cell's height in pixels, or 1 where the terminal
	// reports whole cells.
	Parts int
}

// Drag follows a press on a scrollbar until its release. A press on the thumb grabs it where it
// was pressed. A press elsewhere on the track jumps, so the thumb is centered under the pointer and
// grabbed there. Moving the pointer then keeps the grabbed point under it, as finely as the
// terminal reports the pointer.
type Drag struct {
	// zone is the bar as the press found it.
	zone Zone
	// track is the bar's cells.
	track layout.Rect
	// grab is the point of the thumb under the pointer, in parts of a row from the thumb's top.
	grab int
	// parts is how many parts a row held as the drag started.
	parts int
	// first is the first row of the window the drag last showed.
	first int
	// on reports whether a drag is under way.
	on bool
}

// Load returns what loads the rows the window misses, unless a drag still moves the thumb. A fast
// drag then asks for none of the rows it passes over, only for the window where the thumb rests.
//
// Parameters:
//   - load: returns the list's loads for its window.
//
// Returns:
//   - tea.Cmd: the loads, or nil while the thumb moves.
func (t To) Load(load func() tea.Cmd) tea.Cmd {
	if t.Moving {
		return nil
	}

	return load()
}

// End ends the drag, as the release of the button does.
func (d *Drag) End() {
	*d = Drag{}
}

// Move follows the pointer while a drag is under way.
//
// Parameters:
//   - y: the pointer's place.
//
// Returns:
//   - To: the window to show.
//   - bool: whether a drag is under way and the window it shows changed.
func (d *Drag) Move(y Y) (To, bool) {
	if !d.on {
		return To{ID: nil, First: 0, Visible: 0, Moving: false}, false
	}

	to := d.to(y.Pos)
	if to.First == d.first {
		return To{ID: nil, First: 0, Visible: 0, Moving: false}, false
	}

	d.first, to.Moving = to.First, true

	return to, true
}

// On reports whether a drag is under way.
//
// Returns:
//   - bool: whether it is.
func (d *Drag) On() bool {
	return d.on
}

// Rest returns the window the drag shows, for the list to load once the thumb rests.
//
// Returns:
//   - To: the window, with the thumb at rest.
func (d *Drag) Rest() To {
	return To{ID: d.zone.ID, First: d.first, Visible: d.zone.Visible, Moving: false}
}

// Start starts a drag with a press on a scrollbar.
//
// Parameters:
//   - zone: the zone pressed, whose tag is a [Zone].
//   - at: the pointer's place.
//
// Returns:
//   - To: the window to show, which a press on the thumb leaves as it is.
//   - bool: whether the zone is a scrollbar's.
func (d *Drag) Start(zone *canvas.Zone, at Y) (To, bool) {
	bar, ok := zone.Tag.(Zone)
	if !ok {
		return To{ID: nil, First: 0, Visible: 0, Moving: false}, false
	}

	parts := max(at.Parts, 1)
	track := zone.Cells
	top, length := thumb(track.Height, bar.First, bar.Visible, bar.Total)

	grab := at.Pos - (track.Row+top)*parts
	if grab >= 0 && grab < length*parts {
		*d = Drag{zone: bar, track: track, grab: grab, parts: parts, first: bar.First, on: true}

		return To{ID: bar.ID, First: bar.First, Visible: bar.Visible, Moving: false}, true
	}

	*d = Drag{zone: bar, track: track, grab: length * parts / layout.Halves, parts: parts, first: bar.First, on: true}

	to := d.to(at.Pos)

	d.first = to.First

	return to, true
}

// to returns the window that shows with the grabbed point of the thumb at a place.
//
// Parameters:
//   - pos: the pointer's place, in parts of a row.
//
// Returns:
//   - To: the window.
func (d *Drag) to(pos int) To {
	first := firstAt(&d.zone, d.track.Height, pos-d.track.Row*d.parts-d.grab, d.parts)

	return To{ID: d.zone.ID, First: first, Visible: d.zone.Visible, Moving: false}
}
