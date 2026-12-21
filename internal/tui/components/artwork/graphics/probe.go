// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// ProbeID is the image ID of the kitty graphics query the probe sends, which stores no image. The
// ID serves only to tell its answer apart from the answers to gofi's uploads.
const ProbeID = 0x676f6669

// Parts of the probe.
const (
	// CellQuery asks for the cell size in pixels, with CSI 16 t.
	CellQuery = "\x1b[16t"
	// tmuxOpen starts a sequence tmux passes through to the terminal it runs in.
	tmuxOpen = "\x1bPtmux;"
	// tmuxClose ends a sequence tmux passes through.
	tmuxClose = "\x1b\\"
	// escape is the byte that must be doubled inside a tmux passthrough.
	escape = "\x1b"
)

// Probe returns the sequences that query the terminal for how it draws pictures.
//
// They query whether it takes kitty graphics, its name and version, its cell size in pixels, and
// its primary device attributes. The answer to the attributes comes last and ends the probe.
//
// Inside tmux, tmux answers the cell size and its own attributes. The rest passes through to the
// terminal tmux runs in, so the attributes that terminal answers end the probe.
//
// Parameters:
//   - term: where gofi runs.
//
// Returns:
//   - string: the sequences, to write to the terminal as they are.
func Probe(term Terminal) string {
	kitty := ansi.KittyGraphics([]byte("AAAA"),
		"i="+strconv.Itoa(ProbeID), "s=1", "v=1", "a=q", "t=d", "f=24")
	outer := kitty + ansi.RequestNameVersion

	if !term.Tmux {
		return outer + CellQuery + ansi.RequestPrimaryDeviceAttributes
	}

	return CellQuery + ansi.RequestPrimaryDeviceAttributes + passthrough(outer+ansi.RequestPrimaryDeviceAttributes)
}

// passthrough wraps sequences so tmux passes them to the terminal it runs in, doubling each escape
// inside them. tmux passes them only with its allow-passthrough option on, and drops them
// otherwise.
//
// Parameters:
//   - seq: the sequences.
//
// Returns:
//   - string: the wrapped sequences.
func passthrough(seq string) string {
	return tmuxOpen + strings.ReplaceAll(seq, escape, escape+escape) + tmuxClose
}
