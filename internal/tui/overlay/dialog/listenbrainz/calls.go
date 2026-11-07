// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package listenbrainz

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/scrobble"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/components/form"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// link starts linking ListenBrainz, unless a link is in flight or the token is empty. The token
// leaves its field for the call, and the field is wiped.
//
// Returns:
//   - tea.Cmd: the link, which delivers a linkedMsg, or nil.
func (d *Dialog) link() tea.Cmd {
	if d.linking {
		return nil
	}

	if d.token.Empty() {
		d.status = form.Status{Text: status.MissingCopy + userTokenWhatCopy, Tone: form.ToneFailed}

		return nil
	}

	token := secrets.New(d.token.Text())
	d.token.Wipe()

	d.linking, d.gen = true, d.gen+1
	d.status = form.Status{Text: status.ConnectingCopy, Tone: form.ToneBusy}

	linker, gen := d.deps.Linker, d.gen

	return d.deps.Run(func(ctx context.Context) tea.Msg {
		flow, err := linker.Begin(ctx, scrobble.ListenBrainz, scrobble.MethodToken, &signin.Inputs{
			Text: nil, Secrets: map[string]secrets.Secret{scrobble.FieldToken: token}, SignInAgain: false,
		})
		if err == nil {
			_, err = linker.Link(ctx, scrobble.ListenBrainz, flow)
		}

		return linkedMsg{err: err, owner: d, gen: gen}
	})
}
