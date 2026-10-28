// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// summarizer checks a SoundCloud account and says what its card shows, as
// [soundcloud.Source.Summary] does.
type summarizer interface {
	// Summary reads the account's username and how many playlists the Playlists view lists.
	Summary(ctx context.Context) (soundcloud.Summary, error)
}

// The SoundCloud source tells its card what to show.
var _ summarizer = (*soundcloud.Source)(nil)

// soundcloudCard returns the card of a SoundCloud source: its host, the account's username, its
// playlists, Likes and Reposts among them, and whether it is in search. The username and the
// count come from the source's last test, and until one has read them, from the account and the
// listing that counted the playlists. Its credentials live where the settings say, unless the
// secrets store lost them, and it offers Sign in after Test at all times, so a sign-in SoundCloud
// no longer takes can be renewed, then Edit and Remove.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - card: the card.
func (s *State) soundcloudCard(src *sourcecard.Source) card {
	summary, known := s.summaries[src.Key]

	user := s.details.servers[src.Key].User
	if known && summary.User != "" {
		user = summary.User
	}

	parts := []string{src.Host, user}

	switch total, counted := s.deps.Lineup.Playlists(src.Key); {
	case known:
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

	return card{
		status: s.statusOf(src), name: src.Name, kind: src.KindName(),
		details: format.Join(append(parts, src.SearchWord())...), stored: stored,
		buttons: []string{signin.TestCopy, signin.SignInCopy, editButtonCopy, dialog.RemoveCopy}, focused: false,
	}
}
