// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package live

import (
	"bytes"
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
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/store"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/foundations/theme"
)

// errUnreadable is the failure a failing reader returns.
var errUnreadable = errors.New("database locked")

// fixedReader is settings that hold one text for every key, under the key's definition.
type fixedReader struct {
	// text is the value of every key.
	text string
}

// Get returns the fixed text.
//
// Parameters:
//   - _: unused.
//   - key: the setting.
//
// Returns:
//   - settings.Value: the value, with the fixed text and the key's definition.
//   - error: the lookup failure of a key no setting has.
func (r fixedReader) Get(_ context.Context, key string) (settings.Value, error) {
	def, err := settings.Builtin().Lookup(key)
	if err != nil {
		return settings.Value{}, err
	}

	return settings.Value{Text: r.text, Def: def, Default: false}, nil
}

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

// TestReadLocalSearch covers reading search.local: a boolean reads as itself, and a failed read
// or a value that is not a boolean is reported with the key.
func TestReadLocalSearch(t *testing.T) {
	t.Parallel()

	on, err := readLocalSearch(t.Context(), fixedReader{text: "false"})
	require.NoError(t, err)
	assert.False(t, on)

	on, err = readLocalSearch(t.Context(), fixedReader{text: "true"})
	require.NoError(t, err)
	assert.True(t, on)

	_, err = readLocalSearch(t.Context(), fixedReader{text: "maybe"})
	require.ErrorContains(t, err, settings.SearchLocalKey)

	_, err = readLocalSearch(t.Context(), failingReader{})
	require.ErrorIs(t, err, errUnreadable)
}

// TestApplyLocalSearch covers putting the music folders in search or leaving them out of the
// sources listed as search.local says. The servers are left as they are. A setting that cannot be
// read leaves the folders as listed, with a warning in the log.
func TestApplyLocalSearch(t *testing.T) {
	t.Parallel()

	listed := func() []source.Connection {
		return []source.Connection{
			{Key: source.LocalKey, InSearch: true},
			{Key: "subsonic:2", InSearch: true},
		}
	}

	var logged bytes.Buffer

	log := zerolog.New(&logged)

	off := listed()
	ApplyLocalSearch(t.Context(), off, fixedReader{text: "false"}, &log)
	assert.False(t, off[0].InSearch)
	assert.True(t, off[1].InSearch, "a server keeps its own place in search")
	assert.Empty(t, logged.String())

	unread := listed()
	ApplyLocalSearch(t.Context(), unread, failingReader{}, &log)
	assert.True(t, unread[0].InSearch)
	assert.Contains(t, logged.String(), "the music folders stay in search")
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

	assert.Equal(t, SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeAuto}}, <-sent)
	assert.Equal(t, LocalSearchMsg{On: true}, <-sent, "the default")
	assert.Equal(t, CoverArtMsg{Mode: "auto"}, <-sent, "the default")
	assert.Equal(t, QuitsMsg{Quits: false}, <-sent, "the default closes the TUI")

	_, err = cfg.Set(ctx, settings.AppearanceKey, []string{theme.ModeLight})
	require.NoError(t, err)

	_, err = cfg.Set(ctx, settings.SearchLocalKey, []string{"false"})
	require.NoError(t, err)

	_, err = cfg.Set(ctx, settings.CoverArtKey, []string{"sixel"})
	require.NoError(t, err)

	_, err = cfg.Set(ctx, settings.QActionKey, []string{quitsServe})
	require.NoError(t, err)

	changes <- struct{}{}

	assert.Equal(t, SettingsMsg{Pick: theme.Pick{Name: "nord", Mode: theme.ModeLight}}, <-sent)
	assert.Equal(t, LocalSearchMsg{On: false}, <-sent)
	assert.Equal(t, CoverArtMsg{Mode: "sixel"}, <-sent)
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
	assert.Contains(t, logged.String(), "could not read what q does")
	assert.Contains(t, logged.String(), errUnreadable.Error())
}
