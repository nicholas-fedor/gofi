// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package folder

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/confirm"
)

// Copy of the dialog that asks before a music folder is removed, in the voice of the flow
// dialogs.
const (
	// removeFolderCopy is the dialog's first line.
	removeFolderCopy = "gofi stops scanning this folder."
	// droppedTracksCopy says the removed folder's tracks leave the library, as the rescan of the
	// other folders drops them.
	droppedTracksCopy = "Its tracks leave the library."
	// keptTracksCopy says the tracks stay, as no folder is left to rescan.
	keptTracksCopy = "Its tracks stay in the library."
)

// Spec returns the spec of the music folders' dialogs, whose outcomes the dialogs alone take.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec() dialog.Spec {
	return dialog.Spec{Open: open, Land: nil, Stray: nil}
}

// open opens the music folders' dialogs a view requests:
//   - the Add folder dialog, which checks a folder as the music folders setting reads it and gives
//     it to the function the ask supplies to keep it.
//   - the question before a folder is removed, which says whether the folder's tracks leave the
//     library. They do while other folders stay to rescan.
//
// Parameters:
//   - rt: runs the dialog's calls.
//   - msg: the message.
//
// Returns:
//   - dialog.Dialog: the dialog, or nil for no ask.
//   - tea.Cmd: always nil, since the dialogs start nothing as they open.
//   - bool: whether the message was such an ask.
//
//nolint:ireturn // A spec opens dialogs of many types, held as dialog.Dialog.
func open(rt *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ask.AddFolderMsg:
		return newDialog(folderDeps{Check: settings.ExpandFolder, Keep: msg.Keep, Run: rt.Run}), nil, true
	case ask.RemoveFolderMsg:
		note := keptTracksCopy
		if msg.Others {
			note = droppedTracksCopy
		}

		title := box.RemoveCopy + " " + format.HomePath(msg.Folder)

		return confirm.New(title, box.RemoveCopy, []confirm.Line{
			{Text: removeFolderCopy, Tone: theme.TextMuted}, {Text: note, Tone: theme.TextDim},
		}, msg.Remove), nil, true
	default:
		return nil, nil, false
	}
}
