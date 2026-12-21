// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package link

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

// TestDrawLinked covers the step that shows the account a link linked. It takes 7 rows with the
// line that shows the account and Done.
func TestDrawLinked(t *testing.T) {
	t.Parallel()

	look := kind.Look{
		Method: nil, Name: nil, Input: nil, Status: form.Status{Text: "Linked as nick", Tone: form.ToneDone},
		Title: "Link service", Fields: nil, Left: nil, Offset: 0, Rows: 0, Width: signindialog.LinkWidth, Focus: 0,
		Right: []form.Button{{Tag: nil, Label: "Done", Kind: form.ButtonPrimary, Focused: true}},
	}

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	DrawLinked(cv, &area, &look, pal)

	rect, ok := box.Drawn(cv)
	assert.True(t, ok)
	assert.Equal(t, 7, rect.Height)

	for _, want := range []string{"Link service", "Linked as nick", "Done"} {
		assert.Contains(t, cv.Plain(), want)
	}

	assert.Equal(t, []int{3, 1, 5}, LinkedGaps())
}
