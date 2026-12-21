// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package live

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

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/motion"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// errUnreadable is the failure a failing reader returns.
var errUnreadable = errors.New("database locked")

// failingReader is settings that cannot be read.
type failingReader struct{}

// Get fails.
//
// Returns:
//   - settings.Value: always the zero value.
//   - error: always the failure of a locked database.
func (failingReader) Get(context.Context, string) (settings.Value, error) {
	return settings.Value{}, errUnreadable
}

// TestForwardSettings covers the program receiving, for each change signal, the theme and
// appearance stored in the settings then.
//
// Whether search asks the music folders and how covers draw follow it, then whether the TUI
// animates and what q does. A failed read is logged and skipped, and the forwarding ends once the
// signal closes.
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

	assert.Equal(t, SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeAuto}}, <-sent)
	assert.Equal(t, ask.LocalSearchMsg{On: true}, <-sent, "the default")
	assert.Equal(t, artwork.ModeMsg{Mode: "auto"}, <-sent, "the default")
	assert.Equal(t, motion.SettingMsg{On: true}, <-sent, "the default animates")
	assert.Equal(t, QuitsMsg{Quits: false}, <-sent, "the default closes the TUI")

	_, err = cfg.Set(ctx, settings.AppearanceKey, []string{theme.ModeLight})
	require.NoError(t, err)

	_, err = cfg.Set(ctx, settings.SearchLocalKey, []string{"false"})
	require.NoError(t, err)

	_, err = cfg.Set(ctx, settings.CoverArtKey, []string{"sixel"})
	require.NoError(t, err)

	_, err = cfg.Set(ctx, settings.MotionKey, []string{"false"})
	require.NoError(t, err)

	_, err = cfg.Set(ctx, settings.QActionKey, []string{"quit"})
	require.NoError(t, err)

	changes <- struct{}{}

	assert.Equal(t, SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeLight}}, <-sent)
	assert.Equal(t, ask.LocalSearchMsg{On: false}, <-sent)
	assert.Equal(t, artwork.ModeMsg{Mode: "sixel"}, <-sent)
	assert.Equal(t, motion.SettingMsg{On: false}, <-sent)
	assert.Equal(t, QuitsMsg{Quits: true}, <-sent)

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
	assert.Contains(t, logged.String(), "could not read whether the TUI animates")
	assert.Contains(t, logged.String(), "could not read what q does")
	assert.Contains(t, logged.String(), errUnreadable.Error())
}
