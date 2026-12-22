// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package fields

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// subsonicLook returns how Edit Navidrome shows on its password method with the focus on its name,
// with name as the Name field.
//
// Parameters:
//   - set: the fields.
//   - k: the kind.
//   - name: the Name field.
//
// Returns:
//   - kind.Look: the look.
func subsonicLook(set *Set, k *kind.Kind, name *form.Input) kind.Look {
	return kind.Look{
		Method: &k.Methods[0], Name: name, Input: set.Input, Status: form.Status{Text: "", Tone: form.ToneNone},
		Title: "Edit Navidrome", Fields: k.Methods[0].Fields, Left: nil, Right: nil, Offset: 1, Rows: 4,
		Width: 0, Focus: 0,
	}
}

// TestDraw covers the form of an edit, with its Name and then the method's fields with their
// labels.
//
// Away from the focus, an empty field that keeps its stored secret reads unchanged, and a plain
// http address outside a private network gets its warning.
func TestDraw(t *testing.T) {
	t.Parallel()

	set, k := subsonic(t)
	*set.Input(signin.FieldURL) = form.NewInput("http://music.example.com")
	name := form.NewInput("Navidrome")
	look := subsonicLook(&set, &k, &name)

	pal := designtest.Palette(t)
	cv := canvas.New(box.FormWidth, form.Height(look.Rows), pal.Base)
	rect := layout.Rect{Col: 0, Row: 0, Width: box.FormWidth, Height: form.Height(look.Rows)}

	set.Draw(cv, &rect, &look, pal)
	set.DrawNotes(cv, &rect, &look, []string{signin.FieldPassword}, pal)

	for _, want := range []string{form.NameCopy, "Navidrome", "Server URL", "nick", form.UnchangedCopy} {
		assert.Contains(t, cv.Plain(), want)
	}

	plain := canvas.New(box.FormWidth, form.Height(look.Rows), pal.Base)
	set.DrawNotes(plain, &rect, &look, nil, pal)
	assert.NotContains(t, plain.Plain(), form.UnchangedCopy, "no field keeps its stored secret")
	assert.NotEqual(t, canvas.New(box.FormWidth, form.Height(look.Rows), pal.Base).Plain(), plain.Plain(),
		"the plain http address gets its warning")
}

// TestDrawHeader covers the form of a kind with a header, which has the header's note and value and
// then the fields.
func TestDrawHeader(t *testing.T) {
	t.Parallel()

	k, named := kind.Named(accounts.KindSoundCloud)
	require.True(t, named)
	set := New(k.Fields())
	header := kind.Header{Note: "Your own app.", Label: "Redirect URI ", Value: "http://127.0.0.1:8765/callback"}
	look := kind.Look{
		Method: &k.Methods[0], Name: nil, Input: set.Input, Status: form.Status{Text: "", Tone: form.ToneNone},
		Title: "Add SoundCloud", Fields: k.Methods[0].Fields, Left: nil, Right: nil, Offset: 0, Rows: 2,
		Width: k.Width, Focus: 0,
	}

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)

	set.DrawHeader(cv, &area, &header, &look, pal)

	for _, want := range []string{"Add SoundCloud", "Your own app.", "Redirect URI http://127.0.0.1:8765/callback"} {
		assert.Contains(t, cv.Plain(), want)
	}
}

// TestDrawBeside covers fields that share a row. The first is as wide as it declares, and the next
// starts two cells to its right and takes the rest of the row. Together they take one row of the
// form.
func TestDrawBeside(t *testing.T) {
	t.Parallel()

	shown := []kind.Field{
		{Name: "genre", Label: "Genre", What: "", Secret: false, Visible: false, Address: false, Value: "Jazz", Width: 10},
		{Name: "country", Label: "Country", What: "", Secret: false, Visible: false, Address: false, Value: "FR", Beside: true},
	}
	set := New(shown)
	look := kind.Look{
		Method: nil, Name: nil, Input: set.Input, Status: form.Status{Text: "", Tone: form.ToneNone},
		Title: "", Fields: shown, Left: nil, Right: nil, Offset: 0, Rows: Rows(shown), Width: 0, Focus: -1,
	}

	pal := designtest.Palette(t)
	cv := canvas.New(box.FormWidth, form.Height(look.Rows), pal.Base)
	rect := layout.Rect{Col: 0, Row: 0, Width: box.FormWidth, Height: form.Height(look.Rows)}

	set.Draw(cv, &rect, &look, pal)

	assert.Equal(t, 1, Rows(shown))
	assert.Contains(t, cv.Plain(), "Genre"+strings.Repeat(" ", 7)+"Country")
	assert.Contains(t, cv.Plain(), "Jazz")
	assert.Contains(t, cv.Plain(), "FR")
}
