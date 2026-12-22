// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package boards

import (
	"fmt"
	"time"

	"github.com/nicholas-fedor/gofi/e2e/fake/plextest"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/plex/tv"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest"
	accountstest "github.com/nicholas-fedor/gofi/internal/tui/designtest/accounts"
	"github.com/nicholas-fedor/gofi/internal/tui/designtest/rig"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
)

// Board values of the flow boards.
const (
	// boardFiles is how many audio files the first run board counts.
	boardFiles = 8412
	// boardKeyLength is how many characters the API key on the Add Navidrome / Subsonic API key
	// board has.
	boardKeyLength = 20
)

// firstRunState returns the playback state the first run board shows.
//
// It is the history state with nothing queued and nothing playing, such as on a first start.
//
// Returns:
//   - playback.State: the state.
func firstRunState() playback.State {
	st := designtest.HistoryState()

	st.Queue, st.Current, st.Position, st.Duration, st.Status = nil, 0, 0, 0, playback.StatusStopped

	return st
}

// holdJellyfin makes Jellyfin's sign-in hold its calls, so its Quick Connect code waits for
// approval.
//
// Parameters:
//   - cfg: the config.
func holdJellyfin(cfg *rig.Config) {
	cfg.SignIn.Jellyfin.Hold = true
}

// holdPlex makes Plex's sign-in hold its calls, which leaves its link code waiting for approval.
//
// Parameters:
//   - cfg: the config.
func holdPlex(cfg *rig.Config) {
	cfg.SignIn.Plex.Hold = true
}

// noKeyring makes the secrets store fail every check as an unavailable keyring does.
//
// Parameters:
//   - cfg: the config.
func noKeyring(cfg *rig.Config) {
	cfg.Secrets = &accountstest.SecretsKeeper{Err: fmt.Errorf("open secrets: %w", secrets.ErrUnavailable)}
}

// plexServers returns a change of the config that gives Plex's account the servers named, which the
// Link Plex dialog offers once its code is approved.
//
// Parameters:
//   - names: the servers' names.
//
// Returns:
//   - func(*rig.Config): the change.
func plexServers(names ...string) func(cfg *rig.Config) {
	return func(cfg *rig.Config) {
		cfg.SignIn.Plex.Choices = make([]tv.Resource, 0, len(names))

		for _, name := range names {
			var server tv.Resource

			server.Name = name
			cfg.SignIn.Plex.Choices = append(cfg.SignIn.Plex.Choices, server)
		}
	}
}

// quickConnect starts Jellyfin's Quick Connect for the board's server and moves the focus on from
// the code, to Use password.
//
// Parameters:
//   - r: the TUI, with the Add Jellyfin dialog open on its address.
func quickConnect(r *rig.Rig) {
	paste(r, accountstest.BoardJellyfinURL)
	r.Press(keymap.Enter, keymap.NextFocus)
}

// plexLinkLeft lets the time pass after Plex's link code came, until the code has 14:32 left.
func plexLinkLeft(*rig.Rig) {
	time.Sleep(plextest.LinkExpiresIn*time.Second - accountstest.BoardPlexLeft)
}
