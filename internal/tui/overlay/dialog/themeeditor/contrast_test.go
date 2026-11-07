// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package themeeditor

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestThemeEditorContrast covers the status lines of the contrast check:
//   - readable.
//   - hard to read, with the pair below the policy and the × on the token drawn in it.
//   - a refused save showing in place of the check until the next edit.
func TestThemeEditorContrast(t *testing.T) {
	t.Parallel()

	line, pairs := editorBoard(t, settings.BoardAccent).contrastStatus()
	assert.Equal(t, form.Status{Text: status.ReadableCopy, Tone: form.ToneDone}, line)
	assert.Empty(t, pairs)

	hard := editorBoard(t, settings.BoardHardAccent)
	line, pairs = hard.contrastStatus()
	assert.Equal(t, form.Status{Text: "Hard to read · 2 pairs below the contrast policy", Tone: form.ToneFailed}, line)
	assert.Equal(t, "accent on bg 1.8 < 4.5:1 · accent-fg on accent 1.8 < 4.5:1", pairs)
	assert.True(t, hard.failing(theme.Accent))
	assert.True(t, hard.failing(theme.AccentFg), "the buttons' text on the accent falls short too")
	assert.False(t, hard.failing(theme.Background), "the token drawn on keeps no mark")

	hard.status = form.Status{Text: status.NameTakenCopy, Tone: form.ToneFailed}
	line, pairs = hard.contrastStatus()
	assert.Equal(t, status.NameTakenCopy, line.Text)
	assert.Empty(t, pairs)

	hard.focusOn(NameControl)
	hard.Key("a", "a")
	line, _ = hard.contrastStatus()
	assert.Equal(t, form.ToneFailed, line.Tone)
	assert.NotEqual(t, status.NameTakenCopy, line.Text, "an edit clears the refusal")
}
