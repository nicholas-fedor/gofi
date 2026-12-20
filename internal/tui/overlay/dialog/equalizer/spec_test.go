// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// TestSpec covers the Equalizer ask, which opens the dialog on the setting it gives, and nothing
// without settings, and the writes' outcomes: a failure shows an error toast, and a write that
// went through starts nothing. Other messages are no ask or outcome of it.
func TestSpec(t *testing.T) {
	t.Parallel()

	rt := &dialog.Runtime{Ctx: t.Context(), Run: designtest.Run(t), Now: nil}
	spec := Spec(newFakeSettings())

	opens, cmd, ok := spec.Open(rt, ask.EqualizerMsg{Setting: flat})
	require.True(t, ok)
	assert.Nil(t, cmd)
	require.IsType(t, &equalizerDialog{}, opens)

	shown, _ := opens.(*equalizerDialog)
	assert.Equal(t, flat, shown.kept)

	opens, _, ok = Spec(nil).Open(rt, ask.EqualizerMsg{Setting: flat})
	assert.True(t, ok)
	assert.Nil(t, opens)

	_, _, ok = spec.Open(rt, tea.KeyPressMsg{})
	assert.False(t, ok)

	cmd, ok = spec.Land(rt, writtenMsg{err: errFull})
	require.True(t, ok)
	assert.Equal(t, ask.ToastMsg{Err: errFull, Title: failedCopy, Body: ask.FailureBody(nil), Kind: ask.Error}, cmd())

	cmd, ok = spec.Land(rt, writtenMsg{err: nil})
	assert.True(t, ok)
	assert.Nil(t, cmd)

	_, ok = spec.Land(rt, tea.KeyPressMsg{})
	assert.False(t, ok)
}
