// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package welcome

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// TestWelcomeCount covers the count of the folders:
//   - the first count runs as the dialog opens.
//   - an edit stops it at once and counts again after a pause.
//   - the pause of an older edit and the outcome of a stopped count are dropped.
//   - the count of the latest edit shows.
func TestWelcomeCount(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	d := r.dialog

	first := d.startCount()
	require.NotNil(t, first)
	assert.Equal(t, countRunning, d.count.state)
	assert.Equal(t, countingCopy, d.count.countText())

	stopped := d.cancel

	tick, _ := d.Key("x", "x")
	require.NotNil(t, tick)
	assert.Nil(t, d.cancel, "an edit stops the count in flight")

	_, _, ok := d.Land(first())
	require.True(t, ok)
	assert.Equal(t, countRunning, d.count.state, "the stopped count's outcome is dropped")

	stale := tickMsg{gen: d.gen}
	d.Key(keymap.Backspace, "")

	cmd, _, ok := d.Land(stale)
	require.True(t, ok)
	assert.Nil(t, cmd, "the pause of an older edit starts no count")

	cmd, _, _ = d.Land(tickMsg{gen: d.gen})
	require.NotNil(t, cmd)

	d.Land(cmd())
	assert.Equal(t, folderCount{files: boardFiles, state: countDone}, d.count)
	assert.Equal(t, "8,412 audio files found", d.count.countText())
	assert.Equal(t, [][]string{{"~/Music"}, {"~/Music"}}, r.counted)
	assert.NotNil(t, stopped)
}

// TestWelcomeCountOutcomes covers the count lines of these counts:
//   - a count that finds one file.
//   - folders that are all missing.
//   - a failed count.
//   - no folder at all.
func TestWelcomeCountOutcomes(t *testing.T) {
	t.Parallel()

	r := newRig(t)
	d := r.dialog

	r.found = source.FileCount{Missing: nil, Files: 1}
	d.Land(d.startCount()())
	assert.Equal(t, "1 audio file found", d.count.countText())

	r.found = source.FileCount{Missing: []string{"~/Music"}, Files: 0}
	d.Land(d.startCount()())
	assert.Equal(t, status.FolderMissingCopy, d.count.countText())

	r.countErr = context.DeadlineExceeded
	d.Land(d.startCount()())
	assert.Empty(t, d.count.countText())

	d.folders = []form.Input{form.NewInput(" ")}
	assert.Nil(t, d.startCount())
	assert.Equal(t, countNone, d.count.state)

	d.skip()
	assert.Nil(t, d.cancel)
}
