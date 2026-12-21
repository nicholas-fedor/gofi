// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
)

// kittyQuery is the kitty graphics query the probe sends.
var kittyQuery = "\x1b_Gi=" + strconv.Itoa(ProbeID) + ",s=1,v=1,a=q,t=d,f=24;AAAA\x1b\\"

// TestProbe covers the probe outside tmux. It sends the kitty graphics query, XTVERSION, and the
// cell size. The primary device attributes come last, and their answer ends the probe.
func TestProbe(t *testing.T) {
	t.Parallel()

	assert.Equal(t, kittyQuery+"\x1b[>q"+"\x1b[16t"+"\x1b[c", Probe(Terminal{Tmux: false, Hidden: false}))
}

// TestProbeInTmux covers the probe inside tmux. tmux answers the cell size and its own attributes.
// The rest passes through to the terminal tmux runs in, with its attributes last.
func TestProbeInTmux(t *testing.T) {
	t.Parallel()

	probe := Probe(Terminal{Tmux: true, Hidden: false})

	assert.True(t, strings.HasPrefix(probe, "\x1b[16t\x1b[c\x1bPtmux;"), "%q", probe)
	assert.Equal(t, "\x1b[16t\x1b[c"+passthrough(kittyQuery+"\x1b[>q\x1b[c"), probe)
}

// TestPassthrough covers a sequence wrapped for tmux, with each escape inside it doubled.
func TestPassthrough(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "\x1bPtmux;\x1b\x1b[c\x1b\\", passthrough("\x1b[c"))
	assert.Equal(t, "\x1bPtmux;plain\x1b\\", passthrough("plain"))
}
