// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package keyring

import (
	"runtime"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog"
)

// Spec returns the spec of the secrets gate, which delivers an [ask.SecretsMsg]'s ask once the
// store is open:
//   - an unavailable keyring opens the No keyring available dialog in the flow's place.
//   - a secrets file that is locked, or not there yet, asks for its passphrase on the terminal.
//   - any other failure is logged, and the flow opens to say why it cannot keep credentials.
//   - the dialog's file choice starts the passphrase prompt, its retry checks the keyring again,
//     and its skip opens nothing.
//   - a file that opened tells the views credentials now go there. A file the user picked that
//     did not open brings the dialog back to say why.
//
// Parameters:
//   - deps: the store and the TUI's refusal.
//
// Returns:
//   - dialog.Spec: the spec.
func Spec(deps Deps) dialog.Spec {
	return dialog.Spec{
		Open: func(rt *dialog.Runtime, msg tea.Msg) (dialog.Dialog, tea.Cmd, bool) {
			switch msg := msg.(type) {
			case ask.SecretsMsg:
				return nil, deps.gate(rt, &msg), true
			case askMsg:
				words := wordsFor(runtime.GOOS)
				if msg.err != nil {
					return newFailed(msg.then, words, msg.err), nil, true
				}

				return newNoKeyring(msg.then, msg.choice, words), nil, true
			default:
				return nil, nil, false
			}
		},
		Land:  deps.land,
		Stray: nil,
	}
}
