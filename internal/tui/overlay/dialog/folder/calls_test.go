// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// folderRig returns the Add folder dialog over the music folders setting's own check, with the
// folders it adds recorded and its checks run at once.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *folderDialog: the dialog.
//   - *[]string: the folders added, in order.
func folderRig(t *testing.T) (*folderDialog, *[]string) {
	t.Helper()

	var kept []string

	d := newDialog(folderDeps{
		Check: settings.ExpandFolder,
		Keep: func(root string) tea.Cmd {
			kept = append(kept, root)

			return nil
		},
		Run: designtest.Run(t),
	})

	return d, &kept
}

// TestAdd covers adding a folder that is there. The dialog keeps the folder as the check resolved
// it and closes.
func TestAdd(t *testing.T) {
	t.Parallel()

	folder := t.TempDir()

	d, kept := folderRig(t)
	d.Paste(folder + "/./")

	cmd, closed := d.Key(keymap.Enter, "")
	require.False(t, closed)
	require.NotNil(t, cmd)

	_, closed, ok := d.Land(cmd())
	assert.True(t, ok)
	assert.True(t, closed)
	assert.Equal(t, []string{folder}, *kept)
}

// TestAddRefuses covers the paths the dialog refuses. Those are an empty one, one where nothing
// exists, and a file. Each shows the reason until the path is edited, and nothing is kept.
func TestAddRefuses(t *testing.T) {
	t.Parallel()

	file := filepath.Join(t.TempDir(), "song.flac")
	require.NoError(t, os.WriteFile(file, []byte("x"), 0o600))

	d, kept := folderRig(t)

	cmd, _ := d.Key(keymap.Enter, "")
	assert.Nil(t, cmd)
	assert.Equal(t, form.Status{Text: "Enter the folder", Tone: form.ToneFailed}, d.Status)

	for _, path := range []string{"/no/such/folder", file} {
		d.Input.Wipe()
		d.Focus.At = designtest.Control(t, d, labelCopy)
		d.Paste(path)

		cmd, _ = d.Click(designtest.Control(t, d, addCopy))
		require.NotNil(t, cmd, path)

		_, closed, ok := d.Land(cmd())
		assert.True(t, ok)
		assert.False(t, closed, path)
		assert.Equal(t, form.Status{Text: status.FolderMissingCopy, Tone: form.ToneFailed}, d.Status, path)
	}

	assert.Empty(t, *kept)

	d.Focus.At = designtest.Control(t, d, labelCopy)
	d.Key("a", "a")
	assert.Equal(t, form.ToneNone, d.Status.Tone, "an edit clears the status")
}

// TestCheckedCall covers a check's outcome returning the dialog that asked and the check's number.
func TestCheckedCall(t *testing.T) {
	t.Parallel()

	d := newDialog(folderDeps{Check: nil, Keep: nil, Run: nil})

	owner, gen := checkedMsg{err: nil, owner: d, root: "", gen: 3}.Call()
	assert.Same(t, d, owner)
	assert.Equal(t, uint64(3), gen)
}
