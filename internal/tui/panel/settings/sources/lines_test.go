// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/pane"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// toggledMsg is what the fake Sources view's change of a source's search delivers.
type toggledMsg struct {
	// key is the source.
	key string
}

// listed is a Sources view that lists its sources with one badge, and hands each change of a
// source's search back as a toggledMsg.
type listed struct {
	// list holds the sources, in display order.
	list []sourcecard.Source
}

// listed implements [Sources].
var _ Sources = (*listed)(nil)

// Badge marks every source as ready.
//
// Returns:
//   - sourcecard.Badge: the badge.
func (*listed) Badge(*sourcecard.Source) sourcecard.Badge {
	return sourcecard.Badge{Mark: "●", Word: "ready", Tone: theme.Success}
}

// Sources returns the sources, in display order.
//
// Returns:
//   - []sourcecard.Source: the sources.
func (l *listed) Sources() []sourcecard.Source { return l.list }

// ToggleSearch delivers a toggledMsg for key.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - tea.Cmd: delivers the message.
func (*listed) ToggleSearch(key string) tea.Cmd {
	return func() tea.Msg { return toggledMsg{key: key} }
}

// TestLines covers the Sources section.
//
// Its title's button requests the Sources view. Each source shows its kind, its badge, and whether
// it is in search, which a flip changes through the Sources view.
//
// With no Sources view it lists no source.
func TestLines(t *testing.T) {
	t.Parallel()

	view := &listed{list: []sourcecard.Source{{
		Test: nil, Err: nil, Key: source.LocalKey, Name: "Local", Kind: source.LocalKey, Label: "", Host: "",
		Status: source.StatusConnected, InSearch: true, Local: true,
	}}}
	lines := New(view).Lines("Sources")

	assert.Equal(t, []string{"Sources", "Local"}, settingstest.Labels(lines))
	assert.Equal(t, pane.ActionMsg{Act: pane.ActionOpenSources}, lines[0].Act.Press(0)())
	assert.Equal(t, []pane.Cell{
		{Text: view.list[0].KindName(), At: sourceKindInset, Tone: theme.TextDim},
		{Text: "● ready", At: sourceStatusInset, Tone: theme.Success},
	}, lines[6].Cells)
	assert.Equal(t, view.list[0].SearchWord(), lines[6].Value.Text)
	assert.Equal(t, pane.ActFlip, lines[6].Act.Kind)
	assert.Equal(t, toggledMsg{key: source.LocalKey}, lines[6].Act.Press(0)())

	assert.Equal(t, []string{"Sources"}, settingstest.Labels(New(nil).Lines("Sources")))
}
