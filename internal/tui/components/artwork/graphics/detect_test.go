// Copyright (c) Nicholas Fedor 2027 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package graphics

import (
	"testing"

	"github.com/charmbracelet/x/ansi/kitty"
	"github.com/stretchr/testify/assert"
)

// answered returns the answers a terminal gave the probe outside tmux.
//
// Parameters:
//   - name: the terminal's XTVERSION.
//   - took: whether it took the kitty graphics query.
//   - cell: its cell size.
//   - attrs: its primary device attributes.
//
// Returns:
//   - *Answers: the answers.
func answered(name string, took bool, cell Size, attrs ...int) *Answers {
	var a Answers

	a.Version(name)
	a.CellSize(cell.Width, cell.Height)

	if took {
		a.Graphics(&kitty.Options{}, graphicsOK)
	}

	a.Attributes(attrs)

	return &a
}

// TestChooseAuto covers auto against the terminals the spike checked, from what each answered.
//
// kitty and Ghostty draw kitty graphics. Konsole, WezTerm, and VS Code take the kitty query but
// draw sixel. iTerm2 draws its own inline images, with a cell size or without. A terminal that answered
// nothing draws blocks, and so does one that listed sixel without a cell size and any terminal inside
// GNU screen or zellij.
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

// TestChooseInTmux covers auto inside tmux. Kitty graphics pass through to Ghostty and to a terminal that
// says it draws placeholders. Sixel follows Bubble Tea's pick and not the attributes, which tmux and the
// terminal it runs in both give.
func TestChooseInTmux(t *testing.T) {
	t.Parallel()

	cell := Size{Width: 9, Height: 19}

	for _, tt := range []struct {
		name    string
		answers Answers
		want    Protocol
	}{
		{name: "ghostty", answers: Answers{Name: "ghostty 1.3.1-arch2.1", Cell: cell, Kitty: true}, want: Kitty},
		{name: "says it draws placeholders", answers: Answers{Name: "new 1.0", Cell: cell, Kitty: true, Placeholders: true}, want: Kitty},
		{name: "konsole", answers: Answers{Name: "Konsole 26.08.1", Cell: cell, PickedSixel: true}, want: Sixel},
		{name: "iterm2, whose own images tmux drops", answers: Answers{Name: "iTerm2 3.7.10", Cell: cell, PickedSixel: true}, want: Sixel},
		{name: "sixel without a cell size", answers: Answers{Name: "foot(1.20)", PickedSixel: true}, want: Blocks},
		{name: "sixel only from one of the two", answers: Answers{Name: "Konsole 26.08.1", Cell: cell, Sixel: true}, want: Blocks},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, Choose(Auto, Terminal{Tmux: true, Hidden: false}, &tt.answers))
		})
	}
}

// TestChooseForced covers a forced mode taken whatever the terminal answered.
func TestChooseForced(t *testing.T) {
	t.Parallel()

	var nothing Answers

	plain := Terminal{Tmux: false, Hidden: false}

	assert.Equal(t, Kitty, Choose(forceKitty, plain, &nothing))
	assert.Equal(t, Sixel, Choose(forceSixel, plain, &nothing))
	assert.Equal(t, Blocks, Choose(ForceBlocks, plain, answered("kitty(0.49.2)", true, Size{Width: 9, Height: 20})))
	assert.Equal(t, Blocks, Choose(Mode(0), plain, &nothing), "the zero mode is auto")
}

// TestGraphics covers an OK answer counting as kitty graphics, and as placeholders too when it repeats both
// the placeholder and the PNG key. Both still count after an error or a plain OK.
func TestGraphics(t *testing.T) {
	t.Parallel()

	const failed = "EINVAL:bad"

	type reply struct {
		keys    kitty.Options
		payload string
	}

	took := reply{payload: graphicsOK}
	placeholders := reply{keys: kitty.Options{VirtualPlacement: true, Format: kitty.PNG}, payload: graphicsOK}

	for _, tt := range []struct {
		name             string
		replies          []reply
		wantKitty        bool
		wantPlaceholders bool
	}{
		{name: "an error that repeats the keys", replies: []reply{{keys: placeholders.keys, payload: failed}}},
		{name: "the query taken", replies: []reply{took}, wantKitty: true},
		{name: "no PNG", replies: []reply{{keys: kitty.Options{VirtualPlacement: true}, payload: graphicsOK}}, wantKitty: true},
		{name: "no placeholders", replies: []reply{{keys: kitty.Options{Format: kitty.PNG}, payload: graphicsOK}}, wantKitty: true},
		{name: "placeholders", replies: []reply{took, placeholders}, wantKitty: true, wantPlaceholders: true},
		{
			name: "others after them", replies: []reply{placeholders, took, {payload: failed}},
			wantKitty: true, wantPlaceholders: true,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var a Answers

			for _, r := range tt.replies {
				a.Graphics(&r.keys, r.payload)
			}

			assert.Equal(t, tt.wantKitty, a.Kitty)
			assert.Equal(t, tt.wantPlaceholders, a.Placeholders)
		})
	}
}

// TestAnswersAfterLast covers a name and a kitty graphics answer that come after the last answer to the
// probe, which do not count.
func TestAnswersAfterLast(t *testing.T) {
	t.Parallel()

	var a Answers

	a.Attributes([]int{62})
	a.Version("ghostty 1.3.1")
	assert.Equal(t, "ghostty 1.3.1", a.Name, "more answers to come")

	a.Complete()
	a.Version("kitty(0.49.2)")
	a.Graphics(&kitty.Options{VirtualPlacement: true, Format: kitty.PNG}, graphicsOK)
	assert.Equal(t, "ghostty 1.3.1", a.Name)
	assert.False(t, a.Kitty)
	assert.False(t, a.Placeholders)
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
