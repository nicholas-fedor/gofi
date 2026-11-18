// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"

	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
)

// soundcloudCard returns the card of a SoundCloud source. It shows its host, the account's
// username and whether it is in search. It shows its playlists, Likes and Reposts among them.
// The username and the count come from the source's last test. Until a test has read them, they
// come from the account and the listing that counted the playlists. Its credentials live where
// the settings say, unless the secrets store lost them. It offers Sign in after Test at all
// times, so a sign-in SoundCloud refuses can be renewed. Edit and Remove follow.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - card.Card: the card.
func (s *State) soundcloudCard(src *sourcecard.Source) card.Card {
	summary, known := s.summaries[src.Key]

	user := s.details.servers[src.Key].User
	if known && summary.User != "" {
		user = summary.User
	}

	parts := []string{src.Host, user}

	switch total, counted := s.deps.Lineup.Playlists(src.Key); {
	case known && summary.Counted:
		parts = append(parts, format.Plural(summary.Playlists, playlistWord))
	case counted:
		parts = append(parts, format.Plural(total, playlistWord))
	default:
		// No test or listing has counted the playlists yet.
	}

	stored := sourcecard.BackendName(s.details.backend)
	if errors.Is(src.Err, secrets.ErrNotFound) {
		stored = noCredentialsCopy
	}

	return card.Card{
		Status: s.statusOf(src), Name: src.Name, Kind: src.KindName(),
		Details: format.Join(append(parts, src.SearchWord())...), Stored: stored,
		Buttons: []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy}, Focused: false,
	}
}
