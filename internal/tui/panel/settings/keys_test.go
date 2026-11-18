// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package settings

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// TestAction covers the sections asking the caller for an action, with what it is for.
//
// The Sources section's button opens the Sources view, and the Library section's Rescan now scans
// the music folders.
func TestAction(t *testing.T) {
	t.Parallel()

	sources := newSectionRig(t, "settings-sources-120x36")
	sources.state.moveTo(0)
	assert.Equal(t, []tea.Msg{pane.ActionMsg{Act: pane.ActionOpenSources}}, sources.press(t, keymap.Enter))

	library := newSectionRig(t, "settings-library-120x36")
	library.state.moveTo(0)
	assert.Equal(t, []tea.Msg{pane.ActionMsg{Act: pane.ActionRescan}}, library.press(t, keymap.Right, keymap.Enter))
}
