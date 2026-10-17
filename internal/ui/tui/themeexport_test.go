// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/toast"
)

// errDiskFull is a write failure of the fake theme keeper.
var errDiskFull = errors.New("no space left on device")

// exportRig returns a mouse rig at 120x36 with the Settings view open and keeper writing its
// themes.
func exportRig(t *testing.T, keeper ThemeKeeper) *mouseRig {
	t.Helper()

	rig := newMouseRig(t, 120, 36)
	rig.m.opts.ThemeFiles = keeper

	drain(t, rig.m, send(rig.m, keyRune(',')))
	require.NotNil(t, rig.m.view.settings)

	return rig
}

// TestThemeExport covers a click on Export… writing the theme under the Settings view's cursor,
// with an info toast that names the theme over the file's path, and a failure with an error
// toast that points at the log, which holds the failure.
func TestThemeExport(t *testing.T) {
	t.Parallel()

	// tests lists what the keeper gives with the toast that follows.
	tests := []struct {
		err   error
		name  string
		path  string
		kind  toast.Kind
		title string
		body  string
	}{
		{
			name: "written", path: "~/.config/gofi/themes/exported/gofi-dark.toml", kind: toast.Info,
			title: "Exported gofi Dark", body: "~/.config/gofi/themes/exported/gofi-dark.toml",
		},
		{
			name: "failed", err: errDiskFull, kind: toast.Error, title: "Could not export theme",
			body: "Details in gofi.log",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			keeper := &fakeThemeKeeper{exportErr: tt.err, exportPath: tt.path}
			rig := exportRig(t, keeper)
			chosen, ok := rig.m.view.settings.current()
			require.True(t, ok)

			col, row := rig.cellOf(t, "Export…", 0)
			msg := rig.clickMsg(t, col, row)
			require.IsType(t, themeExportedMsg{}, msg)
			assert.Equal(t, []*theme.Theme{chosen.theme}, keeper.exported, "the theme under the cursor")

			send(rig.m, msg)

			shown := rig.m.view.toasts.Shown()
			require.Len(t, shown, 1)
			assert.Equal(t, tt.kind, shown[0].Kind)
			assert.Equal(t, tt.title, shown[0].Title)
			assert.Equal(t, tt.body, shown[0].Body)
		})
	}
}

// TestThemeExportLog covers a failed export logged once with its error.
func TestThemeExportLog(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	rig.model.landThemeExported(&themeExportedMsg{err: errDiskFull, name: "gofi Dark", path: ""})

	assert.Equal(t, 1, strings.Count(rig.log.String(), "could not export the theme"))
	assert.Contains(t, rig.log.String(), errDiskFull.Error())
}

// TestThemeExportLongPath covers a path too long for the toast, cut from its start so the
// file's name shows.
func TestThemeExportLongPath(t *testing.T) {
	t.Parallel()

	rig := newFlowRig(t, false)
	path := "~/.config/gofi/themes/exported/catppuccin-macchiato-imported-2.toml"

	rig.model.landThemeExported(&themeExportedMsg{err: nil, name: "Catppuccin Macchiato", path: path})

	shown := rig.model.view.toasts.Shown()
	require.Len(t, shown, 1)
	assert.Equal(t, toast.BodyWidth, canvas.Width(shown[0].Body))
	assert.True(t, strings.HasPrefix(shown[0].Body, "…"), "the start is cut: %q", shown[0].Body)
	assert.True(t, strings.HasSuffix(shown[0].Body, "/catppuccin-macchiato-imported-2.toml"), "%q", shown[0].Body)
}

// TestThemeExportNothing covers the exports that write nothing: with the Settings view closed,
// and with nothing to write themes with.
func TestThemeExportNothing(t *testing.T) {
	t.Parallel()

	keeper := &fakeThemeKeeper{}
	closed := newFlowRig(t, false)
	closed.model.opts.ThemeFiles = keeper

	assert.Nil(t, themeExportZone{}.click(closed.model), "the Settings view is closed")

	none := exportRig(t, nil)

	assert.Nil(t, themeExportZone{}.click(none.m), "nothing writes themes")
	assert.Empty(t, keeper.exported)
}
