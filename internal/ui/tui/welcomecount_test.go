// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/status"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/keymap"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/form"
)

// TestWelcomeCount covers the count of the folders: the first one as the dialog opens, then an
// edit stopping it at once and counting again after a pause, the pause of an older edit and the
// outcome of a stopped count dropped, and the count of the latest edit shown.
func TestWelcomeCount(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)
	w := rig.state

	first := w.countNow()
	require.NotNil(t, first)
	assert.Equal(t, countRunning, w.count.state)
	assert.Equal(t, countingCopy, w.count.countText())

	stopped := w.cancel

	tick, _ := w.key("x", "x")
	require.NotNil(t, tick)
	assert.Nil(t, w.cancel, "an edit stops the count in flight")

	_, ok := w.land(first())
	require.True(t, ok)
	assert.Equal(t, countRunning, w.count.state, "the stopped count's outcome is dropped")

	stale := countTickMsg{gen: w.gen}
	w.key(keymap.Backspace, "")

	cmd, ok := w.land(stale)
	require.True(t, ok)
	assert.Nil(t, cmd, "the pause of an older edit starts no count")

	cmd, _ = w.land(countTickMsg{gen: w.gen})
	require.NotNil(t, cmd)

	w.land(cmd())
	assert.Equal(t, folderCount{files: boardFiles, state: countDone}, w.count)
	assert.Equal(t, "8,412 audio files found", w.count.countText())
	assert.Equal(t, [][]string{{"~/Music"}, {"~/Music"}}, rig.setup.counted)
	assert.NotNil(t, stopped)
}

// TestWelcomeCountOutcomes covers the count lines of a count that finds one file, of folders that
// are all missing, of a failed count, and of no folder at all.
func TestWelcomeCountOutcomes(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)
	w := rig.state

	rig.setup.found = local.FileCount{Missing: nil, Files: 1}
	w.land(w.countNow()())
	assert.Equal(t, "1 audio file found", w.count.countText())

	rig.setup.found = local.FileCount{Missing: []string{"~/Music"}, Files: 0}
	w.land(w.countNow()())
	assert.Equal(t, status.FolderMissingCopy, w.count.countText())

	rig.setup.countErr = context.DeadlineExceeded
	w.land(w.countNow()())
	assert.Empty(t, w.count.countText())

	w.folders = []form.Input{form.NewInput(" ")}
	assert.Nil(t, w.countNow())
	assert.Equal(t, countNone, w.count.state)

	w.skip()
	assert.Nil(t, w.cancel)
}

// TestWelcomePaste covers a folder pasted into the field in focus, which counts again, and a
// paste while a button has focus changing nothing.
func TestWelcomePaste(t *testing.T) {
	t.Parallel()

	rig := newWelcomeRig(t)
	w := rig.state

	assert.NotNil(t, w.paste("/sub"))
	assert.Equal(t, "~/Music/sub", w.folders[0].Text())

	rig.focusOn(t, welcomeSkip)
	assert.Nil(t, w.paste("/more"))
	assert.Equal(t, "~/Music/sub", w.folders[0].Text())

	_, ok := w.land(stateMsg{})
	assert.False(t, ok)
}
