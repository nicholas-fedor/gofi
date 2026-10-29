// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package widget

// publisher decides which snapshots the widget hears of. The controller publishes as the
// position moves. The widget moves its own progress bar on from the last position it heard. So
// a snapshot goes out only when something besides the position changed. It also goes out when
// the position strays from where the widget puts it, as a seek makes it.
type publisher struct {
	// still is last in JSON with its position left out.
	still string
	// last is the snapshot published last.
	last snapshot
	// published reports whether a snapshot went out yet.
	published bool
}

// drift is how far, in milliseconds, the position may stray from where the widget puts it
// before a snapshot goes out.
const drift = 1500

// due reports whether a snapshot is to go out, and keeps it as the last one when it is.
//
// Parameters:
//   - next: the snapshot.
//
// Returns:
//   - bool: whether it goes out.
//   - error: the encoding failure.
func (p *publisher) due(next *snapshot) (bool, error) {
	still, err := stillOf(next)
	if err != nil {
		return false, err
	}

	if p.published && still == p.still && !p.strayed(next) {
		return false, nil
	}

	p.last, p.still, p.published = *next, still, true

	return true, nil
}

// strayed reports whether a snapshot's position is more than 1.5 seconds from where the widget
// puts it after the last snapshot.
//
// Parameters:
//   - next: the snapshot.
//
// Returns:
//   - bool: whether it strayed.
func (p *publisher) strayed(next *snapshot) bool {
	expected := p.last.PositionMs
	if p.last.Advancing {
		expected += next.AtMs - p.last.AtMs
	}

	gap := next.PositionMs - expected

	return gap > drift || gap < -drift
}

// stillOf returns a snapshot in JSON with its position left out.
//
// Parameters:
//   - snap: the snapshot.
//
// Returns:
//   - string: the JSON.
//   - error: the encoding failure.
func stillOf(snap *snapshot) (string, error) {
	still := *snap

	still.PositionMs, still.AtMs = 0, 0

	return still.encode()
}
