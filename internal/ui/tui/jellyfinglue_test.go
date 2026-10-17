// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"

	jellyfindialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/jellyfin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// jellyfinBoard returns the Add Jellyfin dialog its Quick Connect board shows: the server's
// address, and the code waiting for approval, with the focus on Use password.
func jellyfinBoard(t *testing.T) *jellyfindialog.Dialog {
	t.Helper()

	adder := designtest.NewJellyfin(t)
	adder.Hold = true

	d := jellyfindialog.New(jellyfindialog.Deps{Parent: t.Context(), Adder: adder, Editor: nil, Run: testRun(t)})
	d.Paste(designtest.BoardJellyfinURL)

	start, _ := d.Key(keymap.Enter, "")
	require.NotNil(t, start)

	_, _, ok := d.Land(start())
	require.True(t, ok)
	require.Contains(t, drawnDialog(t, d), "4 8 2 1 9 3", "the code shows")

	d.Key(keymap.NextFocus, "")

	t.Cleanup(d.Release)

	return d
}

// TestOpenJellyfin covers the Add Jellyfin dialog opening over the model's adder, and a model
// with nothing to add Jellyfin servers with opening nothing.
func TestOpenJellyfin(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)

	rig.model.openJellyfin()
	assert.IsType(t, &jellyfindialog.Dialog{}, rig.model.view.dialog)

	rig.model.closeDialog()
	rig.model.opts.Jellyfin = nil

	rig.model.openJellyfin()
	assert.Nil(t, rig.model.view.dialog)
}
