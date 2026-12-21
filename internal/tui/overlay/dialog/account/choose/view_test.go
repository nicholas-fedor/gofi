// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package choose

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/canvas"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/kind"
)

// TestDraw covers the options of Link Plex, with its heading, each server with the chosen one
// marked, Cancel, and Add source.
//
// The status line stays on the code's row while the options fit above it, and moves below them once
// they reach it.
func TestDraw(t *testing.T) {
	t.Parallel()

	plex, named := kind.Named(accounts.KindPlex)
	require.True(t, named)
	state, _ := offered("Den", "Attic")
	look := kind.Look{
		Method: &plex.Methods[0], Name: nil, Input: nil, Status: form.Status{Text: "", Tone: form.ToneNone},
		Title: plex.Title, Fields: nil, Left: nil, Right: nil, Offset: 0, Rows: 0, Width: plex.Width, Focus: 1,
	}

	focus := form.Focus{At: 0, Count: state.Count() + ChoiceButtons}
	state.Key("down", &focus)

	pal := designtest.Palette(t)
	area := designtest.DialogArea()
	cv := canvas.New(area.Width, area.Height, pal.Base)
	state.Draw(cv, &area, &look, pal)

	for _, want := range []string{"╭─ Link Plex ─", "Choose a server:", "○ Den", "● Attic", "Cancel    Add source"} {
		assert.Contains(t, cv.Plain(), want)
	}

	assert.Equal(t, plex.Methods[0].Code.StatusRow, state.StatusRow(plex.Methods[0].Code))

	many, _ := offered("1", "2", "3", "4", "5", "6", "7", "8")
	assert.Equal(t, ChoicesRow+many.Count()+1, many.StatusRow(plex.Methods[0].Code))
}
