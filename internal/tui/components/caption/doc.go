// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package caption writes the short lines that describe what gofi plays, as the boards show them.
// They are a track's or a stream's encoding, the audio output, a playlist's count, an album's track
// numbers, and the rows of a track's info block.
//
// It reads the domain types and lays them out with package format, and knows no domain. It also
// holds the labels several screens give the same thing, so a view and a dialog share them without
// importing each other.
package caption
