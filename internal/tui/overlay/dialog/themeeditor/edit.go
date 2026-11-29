// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"image/color"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// changes returns how many tokens have a color other than the one the editor opened with.
//
// Returns:
//   - int: the count.
func (d *editor) changes() int {
	count := 0

	for _, tok := range theme.Tokens() {
		if d.values[tok] != d.start[tok] {
			count++
		}
	}

	return count
}

// moveCursor puts the cursor on another token and shows its color in the hex field.
//
// Parameters:
//   - at: the token's place in design order, kept within the list.
func (d *editor) moveCursor(at int) {
	d.cursor = min(max(at, 0), len(theme.Tokens())-1)
	d.syncHex()
}

// nudge moves a channel of the color of the token under the cursor by step, within 0 to 255. It
// shows the new color in the hex field. A color the terminal sets has no channels to move.
//
// Parameters:
//   - channel: 0 for red, 1 for green, 2 for blue.
//   - step: how far, -1 or 1.
func (d *editor) nudge(channel, step int) {
	rgb, ok := d.rgb()
	if !ok {
		return
	}

	channels := []*uint8{&rgb.R, &rgb.G, &rgb.B}

	*channels[channel] = uint8(min(max(int(*channels[channel])+step, 0), channelMax))

	if d.setValue(theme.Hex(rgb)) {
		d.syncHex()
	}
}

// redraft builds the draft from the name, the appearance and the colors.
//
// Returns:
//   - bool: false when a color is not one a theme file takes, which leaves the draft as it was.
func (d *editor) redraft() bool {
	id := d.id
	if id == "" {
		id = theme.Slug(d.name.Text())
	}

	draft, err := theme.New(id, d.name.Text(), d.appearance, d.values)
	if err != nil {
		return false
	}

	d.draft = draft

	return true
}

// rgb returns the fixed color of the token under the cursor.
//
// Returns:
//   - [color.RGBA]: the color.
//   - bool: false when the token takes a color the terminal sets.
func (d *editor) rgb() (color.RGBA, bool) {
	return d.draft.RGB(d.token())
}

// setValue gives the token under the cursor a color when it is one a theme file takes. Then it
// repaints the screen with it.
//
// Parameters:
//   - value: the color, as "#RRGGBB" in either case, an ANSI color name or "default".
//
// Returns:
//   - bool: whether the color was taken.
func (d *editor) setValue(value string) bool {
	tok := d.token()
	before := d.values[tok]

	d.values[tok] = value
	if !d.redraft() {
		d.values[tok] = before

		return false
	}

	d.values[tok] = d.draft.Value(tok)
	d.status = form.Status{Text: "", Tone: form.ToneNone}

	d.deps.Paint()

	return true
}

// syncHex puts the color of the token under the cursor in the hex field, dropping what the
// field held.
func (d *editor) syncHex() {
	d.hex = form.NewInput(d.values[d.token()])
}

// token returns the token under the cursor.
//
// Returns:
//   - theme.Token: the token.
func (d *editor) token() theme.Token {
	return theme.Tokens()[d.cursor]
}

// choose picks an appearance by its place in the choice.
//
// Parameters:
//   - at: the place, kept within the choice.
func (d *editor) choose(at int) {
	d.appearance = d.modes[min(max(at, 0), len(d.modes)-1)]
	d.status = form.Status{Text: "", Tone: form.ToneNone}
	d.redraft()
}

// focusOn moves the focus to a control. The hex field shows the color of the token again as it
// loses focus, dropping text that is no color.
//
// Parameters:
//   - control: the control's place in the focus order.
func (d *editor) focusOn(control int) {
	if d.focus.At == hexControl && control != hexControl {
		d.syncHex()
	}

	d.focus.At = control
}

// renamed takes in a change of the name, which clears a refused save's status line.
func (d *editor) renamed() {
	d.status = form.Status{Text: "", Tone: form.ToneNone}
	d.redraft()
}

// contrastStatus returns the status line of the contrast check. The line says readable, or hard
// to read with how many pairs fall short. It also returns the pairs below the contrast policy,
// joined by a dot, for the line below it. A refused or failed save shows its own status line,
// with no pairs, until the next edit.
//
// Returns:
//   - form.Status: the status line.
//   - string: the pairs, such as accent on bg 1.8 < 4.5:1, or "".
func (d *editor) contrastStatus() (form.Status, string) {
	if d.status.Tone != form.ToneNone {
		return d.status, ""
	}

	unmet := theme.Unmet(d.draft)
	if len(unmet) == 0 {
		return form.Status{Text: status.ReadableCopy, Tone: form.ToneDone}, ""
	}

	pairs := make([]string, 0, len(unmet))
	for _, rule := range unmet {
		pairs = append(pairs, theme.Shortfall(d.draft, rule))
	}

	return status.HardToRead(len(unmet)), strings.Join(pairs, style.Separator)
}

// failing reports whether a token is drawn on another in a pair below the contrast policy.
//
// Parameters:
//   - tok: the token.
//
// Returns:
//   - bool: whether the token is in a pair that falls short.
func (d *editor) failing(tok theme.Token) bool {
	for _, rule := range theme.Unmet(d.draft) {
		if rule.FG == tok {
			return true
		}
	}

	return false
}
