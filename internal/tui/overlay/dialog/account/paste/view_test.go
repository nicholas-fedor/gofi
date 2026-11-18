// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paste

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// TestDraw covers the wait for the browser on its own: 13 rows with the line that names the page,
// the status line and the field the address is pasted in.
//
// Its blank rows leave out the ones above and below the buttons first.
func TestDraw(t *testing.T) {
	t.Parallel()

	soundCloud := kind.SoundCloud()
	wait := New()
	look := kind.Look{
		Method: &soundCloud.Methods[0], Name: nil, Input: nil,
		Status: form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, Title: soundCloud.Title,
		Fields: nil, Left: nil, Right: nil, Offset: 0, Rows: 0, Width: soundCloud.Width, Focus: 0,
	}

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	wait.Draw(cv, &area, &look, pal)

	rect, ok := box.Box(cv)
	assert.True(t, ok)
	assert.Equal(t, 13, rect.Height)

	for _, want := range []string{
		"Add SoundCloud", "Open secure.soundcloud.com/authorize and allow gofi.", signindialog.WaitingCopy,
		"Or paste the address your browser opened",
	} {
		assert.Contains(t, cv.Plain(), want)
	}

	assert.Equal(t, []int{9, 1, 5, 11}, Gaps())
}
