// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// TestSourcesLines covers the Sources section: the button that asks the model for the Sources
// view, and each source with its kind, its status as its card shows it, the local files'
// scan among them, and whether it is in search, which a flip changes through the Sources view's
// admin.
func TestSourcesLines(t *testing.T) {
	t.Parallel()

	rig := newSectionRig(t, "settings-sources-120x36")
	view := rig.state.live.sources
	lines := rig.state.sourcesLines()

	assert.Equal(t, []string{"Sources", localName, "Jellyfin", boardServerName, "Plex"}, labels(lines))
	assert.Equal(t, settingsActionMsg{arg: "", act: actionOpenSources}, lines[0].act.press(0)())

	plex := lines[9]
	assert.Equal(t, []paneCell{
		{text: "Plex", at: sourceKindInset, tone: theme.TextDim},
		{text: "▲ not linked", at: sourceStatusInset, tone: theme.Warning},
	}, plex.cells)
	assert.Equal(t, "not in search", plex.value.text)

	view.Scan(true, 40)
	assert.Equal(t, "● scanning 40%", rig.state.sourcesLines()[6].cells[1].text)

	msgs := runCmds(lines[6].act.press(0))
	require.Len(t, msgs, 1)
	assert.Equal(t, sourcesview.SearchMsg{Err: nil, Key: sources.LocalKey, On: false}, msgs[0])
}

// TestSourcesLinesWithoutView covers a view that has no Sources view to read: the section lists
// no source.
func TestSourcesLinesWithoutView(t *testing.T) {
	t.Parallel()

	state := settingsBoardState(t, "settings-sources-120x36")
	state.live.sources = nil

	assert.Equal(t, []string{"Sources"}, labels(state.sourcesLines()))
}
