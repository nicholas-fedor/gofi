// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// answered returns the answers a terminal gave the probe outside tmux.
//
// Parameters:
//   - name: the terminal's XTVERSION.
//   - kitty: whether it took the kitty graphics query.
//   - cell: its cell size.
//   - attrs: its primary device attributes.
//
// Returns:
//   - *Answers: the answers.
func answered(name string, kitty bool, cell Size, attrs ...int) *Answers {
	a := NewAnswers(false)
	a.Version(name)
	a.CellSize(cell.Width, cell.Height)

	if kitty {
		a.Graphics(ProbeID, graphicsOK)
	}

	a.Attributes(attrs)

	return &a
}

// TestChooseAuto covers auto against the terminals the spike checked, from what each answered.
//
// kitty and Ghostty draw kitty graphics. Konsole, WezTerm, and VS Code take the kitty query but
// draw sixel. iTerm2 draws its own inline images, with a cell size or without. A terminal that answered nothing draws blocks, and so does one that listed sixel
// without a cell size and any terminal inside GNU screen or zellij.
func TestChooseAuto(t *testing.T) {
	t.Parallel()

	cell := Size{Width: 10, Height: 20}
	none := Size{Width: 0, Height: 0}
	plain := Terminal{Tmux: false, Hidden: false}

	tests := []struct {
		name    string
		answers *Answers
		term    Terminal
		want    Protocol
	}{
		{name: "kitty", answers: answered("kitty(0.49.2)", true, cell, 62, 52, 0), term: plain, want: Kitty},
		{name: "ghostty", answers: answered("ghostty 1.3.1-arch2.1", true, cell, 62, 22, 52), term: plain, want: Kitty},
		{name: "konsole", answers: answered("Konsole 26.08.1", true, cell, 62, 1, 4), term: plain, want: Sixel},
		{
			name: "wezterm", answers: answered("WezTerm 20260716-195552-76b606ec", true, cell, 65, 4, 6, 18, 22, 52),
			term: plain, want: Sixel,
		},
		{name: "iterm2", answers: answered("iTerm2 3.7.10", true, cell, 64, 1, 2, 4, 6, 17, 18, 21, 22), term: plain, want: ITerm2},
		{name: "iterm2 without a cell size", answers: answered("iTerm2 3.5.0", false, none, 62, 4), term: plain, want: ITerm2},
		{name: "vs code", answers: answered("xterm.js(6.1.0-beta.304)", true, cell, 62, 4, 9, 22), term: plain, want: Sixel},
		{name: "vs code without images", answers: answered("xterm.js(6.1.0-beta.304)", false, none, 1, 2), term: plain, want: Blocks},
		{name: "kitty without the query", answers: answered("kitty(0.49.2)", false, cell, 62), term: plain, want: Blocks},
		{name: "sixel without a cell size", answers: answered("foot(1.20)", false, none, 62, 4), term: plain, want: Blocks},
		{name: "unknown sixel terminal", answers: answered("foot(1.20)", false, cell, 62, 4, 22), term: plain, want: Sixel},
		{name: "no answers", answers: answered("", false, none), term: plain, want: Blocks},
		{
			name: "zellij", answers: answered("kitty(0.49.2)", true, cell, 62, 4),
			term: Terminal{Tmux: false, Hidden: true}, want: Blocks,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Choose(Auto, tt.term, tt.answers))
		})
	}
}

// TestChooseInTmux covers auto inside tmux, from the order tmux gives the answers in. Its own
// attributes come first and then those of the terminal it runs in.
//
// Kitty graphics pass through to Ghostty, and sixel needs tmux and Konsole both to list it. The
// probe ends only on the second attributes.
func TestChooseInTmux(t *testing.T) {
	t.Parallel()

	muxed := Terminal{Tmux: true, Hidden: false}

	ghostty := NewAnswers(true)
	ghostty.CellSize(10, 20)
	assert.False(t, ghostty.Attributes([]int{1, 2, 4}), "tmux's own attributes")
	ghostty.Version("ghostty 1.3.1-arch2.1")
	ghostty.Graphics(ProbeID, graphicsOK)
	assert.True(t, ghostty.Attributes([]int{62, 22, 52}), "Ghostty's attributes")
	assert.Equal(t, Kitty, Choose(Auto, muxed, &ghostty))

	konsole := NewAnswers(true)
	konsole.CellSize(9, 19)
	konsole.Attributes([]int{1, 2, 4})
	konsole.Version("Konsole 26.08.1")
	konsole.Attributes([]int{62, 1, 4})
	assert.Equal(t, Sixel, Choose(Auto, muxed, &konsole))

	plainTmux := NewAnswers(true)
	plainTmux.CellSize(9, 19)
	plainTmux.Attributes([]int{1, 2})
	plainTmux.Attributes([]int{62, 1, 4})
	assert.Equal(t, Blocks, Choose(Auto, muxed, &plainTmux), "tmux without sixel")

	iterm := NewAnswers(true)
	iterm.CellSize(10, 20)
	iterm.Attributes([]int{1, 2, 4})
	iterm.Version("iTerm2 3.7.10")
	iterm.Attributes([]int{62, 4})
	assert.Equal(t, Sixel, Choose(Auto, muxed, &iterm), "tmux passes no inline image on")

	closed := NewAnswers(true)
	closed.CellSize(10, 20)
	closed.Attributes([]int{1, 2, 4})
	assert.Equal(t, Blocks, Choose(Auto, muxed, &closed), "passthrough off")
}

// TestChooseForced covers a forced mode taken whatever the terminal answered.
func TestChooseForced(t *testing.T) {
	t.Parallel()

	nothing := NewAnswers(false)
	plain := Terminal{Tmux: false, Hidden: false}

	assert.Equal(t, Kitty, Choose(forceKitty, plain, &nothing))
	assert.Equal(t, Sixel, Choose(forceSixel, plain, &nothing))
	assert.Equal(t, Blocks, Choose(ForceBlocks, plain, answered("kitty(0.49.2)", true, Size{Width: 9, Height: 20})))
	assert.Equal(t, Blocks, Choose(Mode(0), plain, &nothing), "the zero mode is auto")
}

// TestGraphics covers only an OK answer to the probe's own query counting as kitty graphics.
func TestGraphics(t *testing.T) {
	t.Parallel()

	a := NewAnswers(false)

	a.Graphics(ProbeID, "EINVAL:bad")
	assert.False(t, a.Kitty, "an error")

	a.Graphics(7, graphicsOK)
	assert.False(t, a.Kitty, "another image")

	a.Graphics(ProbeID, graphicsOK)
	assert.True(t, a.Kitty)
}

// TestTerminalOf covers reading tmux, GNU screen, and zellij from the environment.
func TestTerminalOf(t *testing.T) {
	t.Parallel()

	env := func(vars map[string]string) func(string) string {
		return func(key string) string { return vars[key] }
	}

	assert.Equal(t, Terminal{Tmux: false, Hidden: false}, TerminalOf(env(nil)))
	assert.Equal(t, Terminal{Tmux: true, Hidden: false}, TerminalOf(env(map[string]string{"TMUX": "/tmp/tmux,1,0"})))
	assert.Equal(t, Terminal{Tmux: false, Hidden: true}, TerminalOf(env(map[string]string{"STY": "1.pts"})))
	assert.Equal(t, Terminal{Tmux: false, Hidden: true}, TerminalOf(env(map[string]string{"ZELLIJ": "0"})))
}

// TestSizeKnown covers a size with both sides known, and one missing either.
func TestSizeKnown(t *testing.T) {
	t.Parallel()

	assert.True(t, Size{Width: 9, Height: 19}.Known())
	assert.False(t, Size{Width: 0, Height: 19}.Known())
	assert.False(t, Size{Width: 9, Height: 0}.Known())
}
