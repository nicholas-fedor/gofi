// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// Listings the design boards show.
const (
	// boardServerName is the display name of the Navidrome server the boards list.
	boardServerName = "Navidrome"
	// boardServerHost is the host of the Navidrome server's address, as the Sources board shows
	// it in https://music.home.lan.
	boardServerHost = "music.home.lan"
	// menuLocalCount is the count the source menu boards show for the local files.
	menuLocalCount = 1046
	// menuServerCount is the count the source menu boards show for the Navidrome server.
	menuServerCount = 2104
	// localName is what the sidebar calls the local files.
	localName = "Local"
	// youtubeHost is what the sidebar names a YouTube source's host.
	youtubeHost = "youtube.com"
	// soundcloudHost is what the sidebar names a SoundCloud source's host.
	soundcloudHost = "soundcloud.com"
)

// testCall returns a caller that runs each controller call at once under the test's context,
// and delivers its failure as an [ask.CallFailedMsg], as the model's own controller calls deliver
// theirs.
func testCall(t *testing.T) ask.Call {
	t.Helper()

	return func(fn func(ctx context.Context) error) tea.Cmd {
		return func() tea.Msg {
			err := fn(t.Context())
			if err != nil {
				return ask.CallFailedMsg{Err: err}
			}

			return nil
		}
	}
}
