// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package advanced

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	settingstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TestAdvancedLines covers the Advanced section:
//   - the mouse, how covers draw, and whether the TUI animates.
//   - the welcome's button, which turns the first run back on and asks for it again.
//   - where credentials are kept.
//   - the directories from the home directory.
//   - the log level.
func TestAdvancedLines(t *testing.T) {
	t.Parallel()

	host := settingstest.NewHost()
	state := New(host, settingstest.BoardDirs(), settingstest.BoardLogLevel)
	lines := state.Lines("Advanced")

	assert.Equal(t, []string{mouseCopy, coverArtCopy, motionCopy, caption.FirstRunLabel}, settingstest.Labels(lines))
	assert.Equal(t, []string{"Auto", "Kitty", "Sixel", "Blocks"}, lines[5].Value.Pills)
	assert.Equal(t, settings.CoverArtKey, lines[5].Act.Key)
	assert.Equal(t, []string{"auto", "kitty", "sixel", "blocks"}, lines[5].Act.Choices)
	assert.Equal(t, settings.MotionKey, lines[8].Act.Key)
	assert.Equal(t, sourcecard.BackendName(secrets.BackendKeyring), lines[11].Value.Text)
	assert.Equal(t, filepath.FromSlash("~/.config/gofi"), lines[20].Value.Text)
	assert.Equal(t, "info", lines[24].Value.Text)
	asked := lines[14].Act.Press(0)
	require.NotNil(t, asked)

	assert.Equal(t, ask.WelcomeMsg{}, asked(), "a view without a store writes nothing")
	assert.Equal(t, "true", host.Values().Text(settings.FirstRunKey))
	assert.Equal(t, []string{settings.FirstRunKey + "=true"}, host.Writes())

	file := host.Held[settings.SecretsBackendKey]
	file.Text = secrets.BackendFile
	host.Held[settings.SecretsBackendKey] = file
	assert.Equal(t, sourcecard.BackendName(secrets.BackendFile), state.Lines("Advanced")[11].Value.Text)
}
