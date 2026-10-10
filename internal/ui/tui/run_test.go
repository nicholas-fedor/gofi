// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/sessionbus"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// TestUnreachable covers every account staying listed, in order and without a server, with
// the reason no server could be built, so the TUI still shows each one with its error.
func TestUnreachable(t *testing.T) {
	t.Parallel()

	all := []accounts.Account{{ID: 3, Name: "attic", Kind: "subsonic"}, {ID: 4, Name: "plex", Kind: "plex"}}

	conns := unreachable(all, secrets.ErrNotFound)
	require.Len(t, conns, 2)

	for i, conn := range conns {
		assert.Equal(t, all[i], conn.Acct)
		assert.Nil(t, conn.Server)
		require.ErrorIs(t, conn.Err, secrets.ErrNotFound)
	}

	assert.Empty(t, unreachable(nil, secrets.ErrNotFound))
}

// TestRunError covers the program's exit error: a clean quit and a kill are no failure, while a
// recovered panic, which bubbletea reports as a kill, and any other error fail the run.
func TestRunError(t *testing.T) {
	t.Parallel()

	// tests lists each exit error and whether the run fails.
	tests := []struct {
		// err is the error the program returned.
		err error
		// name names the case.
		name string
		// fails reports whether the run fails.
		fails bool
	}{
		{name: "clean quit", err: nil, fails: false},
		{name: "killed", err: tea.ErrProgramKilled, fails: false},
		{name: "panic", err: fmt.Errorf("%w: %w", tea.ErrProgramKilled, tea.ErrProgramPanic), fails: true},
		{name: "other", err: errors.New("terminal gone"), fails: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := runError(tt.err)
			if !tt.fails {
				require.NoError(t, err)

				return
			}

			require.ErrorIs(t, err, tt.err)
		})
	}
}

// TestModelFromSettingsMouse covers reading the ui.mouse setting as the model is built: gofi
// takes the mouse by default, and with the setting off the view leaves it to the terminal. The
// audio output's device reaches the Now playing view either way.
func TestModelFromSettingsMouse(t *testing.T) {
	t.Parallel()

	// tests lists each stored value, or "" for none, with the mouse mode the view asks for.
	tests := []struct {
		set  string
		want tea.MouseMode
	}{
		{set: "", want: tea.MouseModeCellMotion},
		{set: "false", want: tea.MouseModeNone},
		{set: "true", want: tea.MouseModeCellMotion},
	}

	for _, tt := range tests {
		t.Run("ui.mouse="+tt.set, func(t *testing.T) {
			t.Parallel()

			ctx := t.Context()

			sess, err := session.Open(ctx, t.TempDir())
			require.NoError(t, err)
			t.Cleanup(func() { assert.NoError(t, sess.Close()) })

			if tt.set != "" {
				_, err = sess.Settings.Set(ctx, "ui.mouse", []string{tt.set})
				require.NoError(t, err)
			}

			log := zerolog.Nop()

			devices := &playerDevices{ff: nil, output: audio.Device{Backend: "null", Format: "float32", SampleRate: 48000}}

			m, err := modelFromSettings(ctx, nil, sess, nil, testAdmins(sess), devices, nil, &log)
			require.NoError(t, err)

			m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
			assert.Equal(t, tt.want, m.View().MouseMode)
			assert.Equal(t, devices.output, m.view.nowPlaying.output)
		})
	}
}

// TestModelFromSettingsThemes covers the themes the user imported joining the built-in ones, and
// one that does not load left out with a warning. The themes directory sits in the XDG config
// directory TestMain sets, which the other tests share, so its files have names of their own.
func TestModelFromSettingsThemes(t *testing.T) {
	t.Parallel()

	ctx := t.Context()

	sess, err := session.Open(ctx, t.TempDir())
	require.NoError(t, err)
	t.Cleanup(func() { assert.NoError(t, sess.Close()) })

	kept := importedTheme(t)
	kept.ID = "run-test-kept"

	_, err = theme.SaveDir(sess.Dirs.Themes(), kept)
	require.NoError(t, err)

	broken := filepath.Join(sess.Dirs.Themes(), "run-test-broken.toml")
	require.NoError(t, os.WriteFile(broken, []byte("name =\n"), 0o600))
	t.Cleanup(func() {
		_ = os.Remove(broken)
		_ = os.Remove(filepath.Join(sess.Dirs.Themes(), "run-test-kept.toml"))
	})

	var out strings.Builder

	log := zerolog.New(&out)
	devices := &playerDevices{ff: nil, output: audio.Device{Backend: "null", Format: "float32", SampleRate: 48000}}

	m, err := modelFromSettings(ctx, nil, sess, nil, testAdmins(sess), devices, nil, &log)
	require.NoError(t, err)
	assert.True(t, slices.ContainsFunc(m.opts.Themes, func(th *theme.Theme) bool { return th.ID == "run-test-kept" }))
	assert.Contains(t, out.String(), "some imported themes did not load")
	assert.NotNil(t, m.opts.ThemeFiles)
}

// TestDesktopStopped covers the log line of a desktop integration that ends: none for a clean
// stop, Info for a session without a bus, and Warn for any other failure.
func TestDesktopStopped(t *testing.T) {
	t.Parallel()

	// tests lists each result with the log level it gives, or "" for no line.
	tests := []struct {
		err   error
		name  string
		level string
	}{
		{name: "clean stop", err: nil, level: ""},
		{name: "no bus", err: fmt.Errorf("media controls: %w", sessionbus.ErrUnreachable), level: "info"},
		{name: "failure", err: errors.New("export failed"), level: "warn"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var buf bytes.Buffer

			log := zerolog.New(&buf)
			desktopStopped(&log, "media controls", tt.err)

			if tt.level == "" {
				assert.Empty(t, buf.String())

				return
			}

			assert.Contains(t, buf.String(), `"level":"`+tt.level+`"`)
			assert.Contains(t, buf.String(), `"integration":"media controls"`)
		})
	}
}
