// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package stationimport

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestNew covers the dialog as it opens:
//   - an empty path is in focus.
//   - no stations are read, and no status line shows.
//   - the names and stream URLs of the stations listed are known.
//
// A message that is no outcome of its own is left alone.
func TestNew(t *testing.T) {
	t.Parallel()

	listed := designtest.ImportPlaylist()[4:]
	d := New(deps(t, designtest.NewStations()), listed)

	assert.True(t, d.path.Empty())
	assert.Nil(t, d.entries)
	assert.Equal(t, FileControl, d.Focus())
	assert.Equal(t, form.Status{Text: "", Tone: form.ToneNone}, d.Status())
	assert.True(t, d.Known(listed[0].Name))
	assert.True(t, d.Known(listed[1].URL))
	assert.False(t, d.Known("FIP"))

	_, _, ok := d.Land(tea.KeyPressMsg{})
	assert.False(t, ok)

	d.Release()
}
