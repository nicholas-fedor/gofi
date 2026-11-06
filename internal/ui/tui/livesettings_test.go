// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/changes"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	tuiview "github.com/nicholas-fedor/gofi/internal/ui/tui/view"
)

// failingReader is settings that cannot be read.
type failingReader struct{}

// errUnreadable is the failure failingReader returns.
var errUnreadable = errors.New("database locked")

// Get fails.
//
// Returns:
//   - settings.Value: always the zero value.
//   - error: always the failure of a locked database.
func (failingReader) Get(context.Context, string) (settings.Value, error) {
	return settings.Value{}, errUnreadable
}

// TestForwardSettings covers each change signal reaching the program as the theme and appearance
// the settings hold then. Whether search asks the music folders and how covers draw follow it. A
// failed read is logged and skipped. The forwarding ends once the signal closes. What q does
// follows the cover art.
func TestForwardSettings(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	db, err := store.Open(ctx, filepath.Join(t.TempDir(), "gofi.db"), store.Options{Migrations: nil})
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, db.Close()) })

	cfg := settings.New(db, settings.Builtin())
	changes := make(chan struct{}, 1)
	sent := make(chan tea.Msg, 1)
	done := make(chan struct{})
	log := zerolog.Nop()

	go func() {
		defer close(done)

		forwardSettings(ctx, cfg, changes, func(msg tea.Msg) { sent <- msg }, &log)
	}()

	_, err = cfg.Set(ctx, settings.ThemeKey, []string{"nord"})
	require.NoError(t, err)

	changes <- struct{}{}

	assert.Equal(t, settingsChangedMsg{pick: theme.Pick{Name: "nord", Mode: theme.ModeAuto}}, <-sent)
	assert.Equal(t, localSearchMsg{on: true}, <-sent, "the default")
	assert.Equal(t, coverArtMsg{mode: "auto"}, <-sent, "the default")
	assert.Equal(t, closeActionMsg{quits: false}, <-sent, "the default closes the TUI")

	_, err = cfg.Set(ctx, settings.AppearanceKey, []string{theme.ModeLight})
	require.NoError(t, err)

	_, err = cfg.Set(ctx, settings.SearchLocalKey, []string{"false"})
	require.NoError(t, err)

	_, err = cfg.Set(ctx, settings.CoverArtKey, []string{"sixel"})
	require.NoError(t, err)

	_, err = cfg.Set(ctx, settings.QActionKey, []string{closeQuits})
	require.NoError(t, err)

	changes <- struct{}{}

	assert.Equal(t, settingsChangedMsg{pick: theme.Pick{Name: "nord", Mode: theme.ModeLight}}, <-sent)
	assert.Equal(t, localSearchMsg{on: false}, <-sent)
	assert.Equal(t, coverArtMsg{mode: "sixel"}, <-sent)
	assert.Equal(t, closeActionMsg{quits: true}, <-sent)

	close(changes)
	<-done

	var logged strings.Builder

	failing := zerolog.New(&logged)
	refused := make(chan struct{}, 1)
	refused <- struct{}{}
	close(refused)

	forwardSettings(ctx, failingReader{}, refused, func(tea.Msg) { t.Error("a failed read sends nothing") }, &failing)
	assert.Contains(t, logged.String(), "could not read the theme settings")
	assert.Contains(t, logged.String(), "could not read whether search asks the music folders")
	assert.Contains(t, logged.String(), "could not read how covers draw")
	assert.Contains(t, logged.String(), "could not read what q does")
	assert.Contains(t, logged.String(), errUnreadable.Error())
}

// TestSettingsChanged covers the model following the settings. A theme the screen does not show
// repaints the whole TUI, and the one it shows changes nothing. While the Settings view previews a
// theme, the preview stays, with the new theme the one esc puts back.
func TestSettingsChanged(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)
	require.Equal(t, "gofi-dark", m.palette.Theme.ID)

	_, cmd := m.Update(settingsChangedMsg{pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
	assert.Equal(t, "nord", m.palette.Theme.ID, "the whole TUI repaints")
	assert.Equal(t, theme.Pick{Name: "nord", Mode: theme.ModeDark}, theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance})
	assert.Nil(t, cmd)

	m.Update(settingsChangedMsg{pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
	assert.Equal(t, "nord", m.palette.Theme.ID, "the theme on screen stays")

	press(t, m, keyRune(','))
	press(t, m, keyCode(tea.KeyDown))

	preview := m.palette.Theme.ID
	require.NotEqual(t, "nord", preview)

	m.Update(settingsChangedMsg{pick: theme.Pick{Name: "gofi", Mode: theme.ModeDark}})
	assert.Equal(t, preview, m.palette.Theme.ID, "the preview stays")

	press(t, m, keyCode(tea.KeyEscape))
	assert.Equal(t, "gofi-dark", m.palette.Theme.ID, "esc puts back the theme the settings hold")
	assert.Equal(t, theme.Pick{Name: "gofi", Mode: theme.ModeDark}, theme.Pick{Name: m.opts.Theme, Mode: m.opts.Appearance})
}

// TestSettingsChangedOverTheFirstRun covers a change while the first run previews a theme: the
// preview stays, and the new theme is the one Skip puts back.
func TestSettingsChangedOverTheFirstRun(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, true)
	require.NotNil(t, rig.model.view.welcome)

	shown := rig.model.palette.Theme.ID

	rig.model.Update(settingsChangedMsg{pick: theme.Pick{Name: "nord", Mode: theme.ModeDark}})
	assert.Equal(t, shown, rig.model.palette.Theme.ID)
	rig.send(t, tea.KeyPressMsg{Code: tea.KeyEscape})
	assert.Equal(t, "nord", rig.model.opts.Theme, "Skip puts back the theme the settings hold")
	assert.Equal(t, theme.ModeDark, rig.model.opts.Appearance)
}

// TestSettingsChangedReadsSources covers the Sources view, while it is the open tab, reading its
// details again after a change, since they show the music folders.
func TestSettingsChangedReadsSources(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.model.openTab(tabSources)

	_, cmd := rig.model.Update(settingsChangedMsg{pick: theme.Pick{Name: "gofi", Mode: theme.ModeDark}})
	require.NotNil(t, cmd)

	_, ok := rig.model.view.sources.Update(cmd())
	assert.True(t, ok, "the view reads its details again")
}

// TestRadioReload covers the Radio view listing the stations again after a gofi radio command
// changed them, once it has listed them, and leaving the list to its first opening otherwise.
func TestRadioReload(t *testing.T) {
	t.Parallel()

	m, _ := fullTestModel(t)

	_, cmd := m.Update(tuiview.ChangedMsg{Kind: changes.KindStations})
	assert.Nil(t, cmd, "a Radio view that never listed its stations lists them when it opens")

	drain(t, m, m.view.radio.Load())

	_, cmd = m.Update(tuiview.ChangedMsg{Kind: changes.KindStations})
	require.NotNil(t, cmd)

	_, ok := m.view.radio.Update(cmd())
	assert.True(t, ok, "the view lists the stations again")
}
