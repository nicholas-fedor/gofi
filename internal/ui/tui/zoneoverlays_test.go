// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// TestSortMenuZones covers the Albums sort menu's entries: the wheel over the menu moves its
// cursor, and a click on an order lists the albums in it and closes the menu.
func TestSortMenuZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.clickText(t, "Recently added", 0)
	require.True(t, r.m.view.albums.Menu())

	col, row := r.cellOf(t, "│ Year", 2)
	r.wheel(t, col+2, row, tea.MouseWheelDown)
	require.True(t, r.m.view.albums.Menu(), "the wheel leaves the menu open")

	r.click(t, col+2, row)
	assert.False(t, r.m.view.albums.Menu())
	assert.Equal(t, media.SortYear, r.local.queries[len(r.local.queries)-1].Sort)
}

// TestToastZones covers the toasts: a click dismisses the toast under it and leaves the others,
// and a place the stack does not hold changes nothing.
func TestToastZones(t *testing.T) {
	t.Parallel()

	r := newMouseRig(t, 120, 36)
	r.m.view.toasts.Push(toast.Error, "First", "the first body")
	r.m.view.toasts.Push(toast.Error, "Second", "the second body")
	r.m.keepZones()

	r.clickText(t, "the first body", 0)
	assert.Equal(t, []string{"Second"}, titlesOf(&r.m.view.toasts))

	r.m.view.toasts.Dismiss(3)
	r.m.view.toasts.Dismiss(-1)
	assert.Equal(t, []string{"Second"}, titlesOf(&r.m.view.toasts))

	r.clickText(t, "the second body", 0)
	assert.Empty(t, r.m.view.toasts.Shown())
}
