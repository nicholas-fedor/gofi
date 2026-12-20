// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package equalizer

import (
	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// failedCopy is the title of the toast that tells of a setting the dialog could not store.
const failedCopy = "Could not save the equalizer"

// Spec returns the spec of the Equalizer dialog, which opens on the setting its ask gives. A write
// that failed shows a toast, whether the dialog still shows or not. The ask opens nothing without
// settings to store the equalizer in.
//
// Parameters:
//   - cfg: the settings the dialog stores the equalizer in, or nil.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec(cfg Settings) dialog.Spec {
	return dialog.Spec{
		Open: func(rt *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			opened, ok := msg.(ask.EqualizerMsg)
			if !ok {
				return nil, nil, false
			}

			if cfg == nil {
				return nil, nil, true
			}

			return newDialog(newWriter(cfg), rt.Run, opened.Setting), nil, true
		},
		Land: func(_ *dialog.Runtime, msg tea.Msg) (tea.Cmd, bool) {
			written, ok := msg.(writtenMsg)
			if !ok {
				return nil, false
			}

			if written.err == nil {
				return nil, true
			}

			return ask.Ask(ask.ToastMsg{
				Err: written.err, Title: failedCopy, Body: ask.FailureBody(written.err), Kind: ask.Error,
			}), true
		},
		Stray: nil,
	}
}
