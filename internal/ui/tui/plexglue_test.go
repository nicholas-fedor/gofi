// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/sources/plex"
	"github.com/nicholas-fedor/gofi/internal/sources/plex/plextest"
	plexdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/plex"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
)

// plexBoard returns the Link Plex dialog its board shows: the code waiting for approval with
// 14:32 left by designtest.BoardNow, and the focus on Copy link.
func plexBoard(t *testing.T) *plexdialog.Dialog {
	t.Helper()

	linker := designtest.NewPlex(t)
	linker.Hold = true

	at := designtest.BoardNow()
	d := plexdialog.New(plexdialog.Deps{
		Parent: t.Context(), Linker: linker, Editor: nil, Run: testRun(t), Now: func() time.Time { return at },
	})

	_, _, ok := d.Land(d.Open()())
	require.True(t, ok)

	at = at.Add(plextest.LinkExpiresIn*time.Second - designtest.BoardPlexLeft)
	require.Contains(t, drawnDialog(t, d), "expires in 14:32")

	t.Cleanup(d.Release)

	return d
}

// plexChoices returns the Link Plex dialog once the user approved its code for an account with
// the servers named, listed to choose from.
func plexChoices(t *testing.T, names ...string) *plexdialog.Dialog {
	t.Helper()

	linker := designtest.NewPlex(t)
	linker.Choices = make([]plex.Resource, 0, len(names))

	for _, name := range names {
		linker.Choices = append(linker.Choices, plex.Resource{Name: name})
	}

	d := plexdialog.New(plexdialog.Deps{
		Parent: t.Context(), Linker: linker, Editor: nil, Run: testRun(t), Now: designtest.BoardNow,
	})

	wait, _, ok := d.Land(d.Open()())
	require.True(t, ok)

	calls, batched := wait().(tea.BatchMsg)
	require.True(t, batched)

	_, _, ok = d.Land(calls[0]())
	require.True(t, ok)
	require.Contains(t, drawnDialog(t, d), "Choose a server:")

	t.Cleanup(d.Release)

	return d
}

// TestOpenPlex covers the Link Plex dialog opening over the model's linker and asking plex.tv
// for a code as it opens, and a model with nothing to link Plex servers with opening nothing.
func TestOpenPlex(t *testing.T) {
	t.Parallel()

	rig, _, _ := signInRig(t)

	assert.NotNil(t, rig.model.openPlex(), "Link Plex asks for a code as it opens")
	assert.IsType(t, &plexdialog.Dialog{}, rig.model.view.dialog)

	rig.model.closeDialog()
	rig.model.opts.Plex = nil

	assert.Nil(t, rig.model.openPlex())
	assert.Nil(t, rig.model.view.dialog)
}
