// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fields

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
)

// TestHeaderRows covers the rows of a form under a header with two fields.
//
// The status line follows the fields. The buttons follow it right after while the line is blank, or
// two rows lower while it says something. The blank rows follow the buttons.
func TestHeaderRows(t *testing.T) {
	t.Parallel()

	blank := form.Status{Text: "", Tone: form.ToneNone}
	failed := form.Status{Text: "Wrong client ID or client secret", Tone: form.ToneFailed}

	assert.Equal(t, 11, headerStatusRow(2))
	assert.Equal(t, 12, headerButtonsRow(2, &blank))
	assert.Equal(t, 11+form.StatusToButtons, headerButtonsRow(2, &failed))
	assert.Equal(t, []int{1, 4, 13}, HeaderGaps(2, &blank))
}

// TestDrawIntro covers the form of a kind with an intro line. The line that shows the page comes
// first, then the fields with their labels and the buttons at the right.
func TestDrawIntro(t *testing.T) {
	t.Parallel()

	fields := []kind.Field{{Name: "token", Label: "User token", What: "", Secret: false, Visible: false, Address: false}}
	set := New(fields)
	*set.Input("token") = form.NewInput("abc")

	look := kind.Look{
		Method: nil, Name: nil, Input: set.Input, Status: form.Status{Text: "", Tone: form.ToneNone},
		Title: "Link service", Fields: fields, Left: nil, Offset: 0, Rows: 1, Width: signindialog.LinkWidth,
		Focus: 0, Right: []form.Button{{Tag: nil, Label: box.CancelCopy, Kind: form.ButtonPlain, Focused: false}},
	}

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)

	set.DrawIntro(cv, &area, &kind.Intro{Lead: "Copy it from ", Page: "example.com", After: "."}, &look, pal)

	plain := cv.Plain()
	for _, want := range []string{"Link service", "Copy it from example.com.", "User token", "abc", box.CancelCopy} {
		assert.Contains(t, plain, want)
	}

	assert.Less(t, strings.Index(plain, "example.com"), strings.Index(plain, "User token"))
}
