// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radiobrowse

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/library/stations/directory"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// menuBoxZone is the zone tests give the box of a picker's menu.
type menuBoxZone struct{}

// menuItemZone is the zone tests give an entry of a picker's menu.
type menuItemZone struct {
	// index is the entry's place in the menu.
	index int
}

// menuItem returns the zone of a menu's entry.
//
// Parameters:
//   - index: the entry's place in the menu.
//
// Returns:
//   - any: the entry's menuItemZone.
func menuItem(index int) any {
	return menuItemZone{index: index}
}

// drawnBrowse draws Browse alone in a panel of a width, as tall as the 120x36 board's.
//
// Parameters:
//   - t: the test.
//   - bs: Browse.
//   - width: the panel's width.
//
// Returns:
//   - *canvas.Canvas: the canvas.
//   - []string: its plain rows.
func drawnBrowse(t *testing.T, bs *State, width int) (*canvas.Canvas, []string) {
	t.Helper()

	pal := designtest.Palette(t)
	height := designtest.RadioPanel().Height
	cv := canvas.New(width, height, pal.Base)
	st := playback.State{}
	look := Look{Favorites: nil, Failed: nil, Zones: &Zones{MenuBox: menuBoxZone{}, MenuItem: menuItem}}

	Draw(cv, &layout.Rect{Col: 0, Row: 0, Width: width, Height: height}, &st, bs, &look, pal)

	return cv, strings.Split(cv.Plain(), "\n")
}

// zoneTags returns the tags of the zones marked on a canvas.
//
// Parameters:
//   - cv: the canvas.
//
// Returns:
//   - []any: the tags, in the order they were marked.
func zoneTags(cv *canvas.Canvas) []any {
	zones := cv.Zones()
	tags := make([]any, 0, len(zones))

	for _, zone := range zones {
		tags = append(tags, zone.Tag)
	}

	return tags
}

// TestBrowseSearchField covers the search field:
//   - the hint while it is empty.
//   - the search text once typed.
//   - the caret while it has focus.
//   - the view keys at the right of the row.
func TestBrowseSearchField(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	_, rows := drawnBrowse(t, r.bs, designtest.RadioPanel().Width)
	assert.Contains(t, rows[1], "/ "+searchCopy)
	assert.True(t, strings.HasSuffix(rows[1], strings.Join(hints, style.Separator)+" │"), rows[1])
	assert.Contains(t, rows[0], "Browse 100+ stations")
	assert.Contains(t, rows[0], "sort Popular ▾")
	assert.Contains(t, rows[designtest.RadioPanel().Height-1], "1–22 of 100+")

	r.bs.query = form.NewInput("nts")
	_, rows = drawnBrowse(t, r.bs, designtest.RadioPanel().Width)
	assert.Contains(t, rows[1], "/ nts ")

	r.bs.typing = true
	_, rows = drawnBrowse(t, r.bs, designtest.RadioPanel().Width)
	assert.Contains(t, rows[1], "/ nts"+style.GlyphCaret)

	r.bs.query = form.NewInput(strings.Repeat("x", 40))
	_, rows = drawnBrowse(t, r.bs, designtest.RadioPanel().Width)
	assert.Contains(t, rows[1], "…"+strings.Repeat("x", searchWidth-searchText-2)+style.GlyphCaret)
}

// TestBrowseNarrow covers a narrow panel leaving out the view keys and the pickers that do not
// fit.
func TestBrowseNarrow(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	cv, rows := drawnBrowse(t, r.bs, 50)

	assert.NotContains(t, rows[1], backHint)
	assert.Contains(t, rows[2], "tag any ▾ · country any ▾ · language any ▾")
	assert.NotContains(t, rows[2], "codec")
	assert.NotContains(t, zoneTags(cv), BackZone{})
}

// TestBrowseMenus covers the open picker's menu under it: the tag picker's in the accent, with
// each tag's count, and the sort picker's under the top border.
func TestBrowseMenus(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	pal := designtest.Palette(t)
	r.dir.TagList = []directory.Count{{Name: "eclectic", Code: "", Stations: 1523}}

	settle(t, r.bs, r.bs.openPicker(PickTag))

	cv, rows := drawnBrowse(t, r.bs, designtest.RadioPanel().Width)
	value := strings.Index(rows[2], "any ▾")
	require.Positive(t, value)

	assert.Equal(t, pal.Style(theme.Accent, theme.Background, false), cv.StyleAt(len([]rune(rows[2][:value])), 2))
	assert.Contains(t, rows[4], anyCopy)
	assert.Contains(t, rows[5], "eclectic  1,523")
	assert.Contains(t, zoneTags(cv), menuItemZone{index: 1})

	r.bs.openPicker(PickSort)

	_, rows = drawnBrowse(t, r.bs, designtest.RadioPanel().Width)
	assert.Contains(t, rows[2], popularCopy)
	assert.Contains(t, rows[3], clickedCopy)
	assert.Contains(t, rows[4], nameCopy)
}

// TestBrowseZones covers the zones Browse marks: the search field, the pickers, the back hint and
// the stations.
func TestBrowseZones(t *testing.T) {
	t.Parallel()

	r := newBrowseRig(t)
	settle(t, r.bs, r.bs.start())

	cv, _ := drawnBrowse(t, r.bs, designtest.RadioPanel().Width)
	tags := zoneTags(cv)

	for _, want := range []any{
		SearchZone{},
		BackZone{},
		PickerZone{Picker: PickTag},
		PickerZone{Picker: PickCodec},
		PickerZone{Picker: PickSort},
		RowZone{Index: 0},
		RowZone{Index: rigRows() - 1},
	} {
		assert.Contains(t, tags, want)
	}

	assert.NotContains(t, tags, RowZone{Index: rigRows()})
	assert.Empty(t, stationCount(newBrowseRig(t).bs), "nothing loaded counts nothing")
}
