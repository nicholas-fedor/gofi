// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package paste

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// TestDraw covers the wait for the browser on its own. It takes 13 rows with the line that shows
// the page, the status line, and the field the address is pasted in.
//
// Its blank rows leave out the ones above and below the buttons first.
func TestDraw(t *testing.T) {
	t.Parallel()

	soundCloud, named := kind.Named(accounts.KindSoundCloud)
	require.True(t, named)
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

	rect, ok := box.Drawn(cv)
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

// TestDrawPage covers the wait for the user on a page. It takes 9 rows with the line that shows the
// page, the status line, and the buttons, and no field.
func TestDrawPage(t *testing.T) {
	t.Parallel()

	method := kind.Method{
		Name: "page", Switch: "", BesideTest: false, Code: nil, Paste: nil, Fields: nil,
		Page: &kind.Page{Page: "example.com/allow", After: " and allow gofi.", Failures: nil},
	}
	look := kind.Look{
		Method: &method, Name: nil, Input: nil,
		Status: form.Status{Text: signindialog.WaitingCopy, Tone: form.ToneBusy}, Title: "Link service",
		Fields: nil, Left: nil, Right: nil, Offset: 0, Rows: 0, Width: signindialog.LinkWidth, Focus: 0,
	}

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	DrawPage(cv, &area, &look, pal)

	rect, ok := box.Drawn(cv)
	assert.True(t, ok)
	assert.Equal(t, 9, rect.Height)

	for _, want := range []string{"Link service", "Open example.com/allow and allow gofi.", signindialog.WaitingCopy} {
		assert.Contains(t, cv.Plain(), want)
	}

	assert.Equal(t, []int{5, 1, 3, 7}, PageGaps())
}
