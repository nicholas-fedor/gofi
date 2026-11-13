// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
)

// card is one card of the Sources view as it is drawn.
type card struct {
	// status is the mark and word at the right of the top border.
	status sourcecard.Badge
	// name is the source's name, at the left of the top border.
	name string
	// kind names the kind of source after the name, such as files or Subsonic.
	kind string
	// details is the first row: the folders or the address and user, the albums, and whether
	// the source is in search.
	details string
	// stored names where the source's credentials are kept, or "" while it is not known.
	stored string
	// buttons are the buttons at the right of the second row, from the left, such as Test, Edit
	// and Remove.
	buttons []string
	// focused draws the card in the focus colors.
	focused bool
}

// Copy of the Sources view, from the Sources board.
const (
	// Title names the Sources view in its panel's top border, the tab strip, the sidebar and the
	// breadcrumb.
	Title = "Sources"
	// configuredCopy follows the number of sources in the panel's top border.
	configuredCopy = "configured"
	// tracksKeptCopy follows MissingFolderCopy: the missing folder's tracks stay in the library.
	tracksKeptCopy = "tracks kept"
	// notLinkedLead starts the details of a Plex server that needs linking again.
	notLinkedLead = "Not linked"
	// credentialsCopy starts the second row of a card.
	credentialsCopy = "Credentials"
	// noCredentialsCopy says a source keeps no credentials.
	noCredentialsCopy = "none"
	// editButtonCopy is the button that edits a source.
	editButtonCopy = "Edit"
	// scanningCopy says the music folders are being scanned, before the percentage.
	scanningCopy = "scanning"
	// readyCopy says the local files are indexed and no scan is running.
	readyCopy = "ready"
	// connectedCopy says a server answered its last call.
	connectedCopy = "connected"
	// notCheckedCopy says nothing has been asked of a server yet.
	notCheckedCopy = "not checked"
)

// Badge returns how a source's card shows its status. The local files show the scan or ready. A
// server shows checking while its test runs, and otherwise the status of its last call.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - Badge: the mark, the word and their color.
func (s *State) Badge(src *sourcecard.Source) sourcecard.Badge {
	if src.Local {
		return s.localBadge()
	}

	return s.statusOf(src)
}

// albums describes how many albums a source lists, such as "498 albums".
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - string: the description, or "" until a listing of the source has counted them.
func (s *State) albums(key string) string {
	total, ok := s.deps.Lineup.Albums(key)
	if !ok {
		return ""
	}

	return format.Plural(total, "album")
}

// cards returns the cards of every source, in display order, with the cursor's card focused.
//
// Returns:
//   - []card: the cards.
func (s *State) cards() []card {
	list := s.deps.Lineup.Sources()
	cursor := max(min(s.cursor, len(list)-1), 0)
	cards := make([]card, 0, len(list))

	for i := range list {
		src := &list[i]

		var shown card

		switch {
		case src.Local:
			shown = s.localCard(src)
		case src.Kind == accounts.KindYouTube:
			shown = s.youtubeCard(src)
		case src.Kind == accounts.KindSoundCloud:
			shown = s.soundcloudCard(src)
		default:
			shown = s.serverCard(src)
		}

		shown.focused = i == cursor
		cards = append(cards, shown)
	}

	return cards
}

// localBadge returns how the local files' card shows their status: the scan while it runs, and
// ready otherwise.
//
// Returns:
//   - Badge: the mark, the word and their color.
func (s *State) localBadge() sourcecard.Badge {
	if s.local.Scanning {
		return sourcecard.Badge{
			Mark: style.GlyphStatus, Word: scanningCopy + " " + strconv.Itoa(s.local.Percent) + "%", Tone: theme.Accent,
		}
	}

	return sourcecard.Badge{Mark: style.GlyphStatus, Word: readyCopy, Tone: theme.Success}
}

// localCard returns the card of the local files. It shows the music folders and the albums once
// a listing has counted them. It shows how the folders are kept current and whether they are in
// search. The scan is the status while it runs. The folders read watching for changes while gofi
// watches every one. They read checking every 15 min, or the minutes the settings hold, while
// gofi checks any on a timer. A missing folder, such as a share that is not mounted, reads folder
// missing and tracks kept in place of either. With local.watch off, they read none of it. Its one
// button, Edit, opens the Settings view's Library section.
//
// Parameters:
//   - src: the local files.
//
// Returns:
//   - card: the card.
func (s *State) localCard(src *sourcecard.Source) card {
	parts := make([]string, 0, len(s.details.folders))
	for _, folder := range s.details.folders {
		parts = append(parts, format.HomePath(folder))
	}

	watching := ""

	switch {
	case s.local.Missing:
		watching = format.Join(sourcecard.MissingFolderCopy, tracksKeptCopy)
	case s.local.Watching:
		watching = sourcecard.WatchingCopy
	case s.local.Poll > 0:
		watching = sourcecard.Polling(s.local.Poll)
	default:
		// The folders are not watched, or the watch has not reported yet.
	}

	return card{
		status: s.localBadge(), name: src.Name, kind: sourcecard.FilesCopy,
		details: format.Join(strings.Join(parts, style.Separator), s.albums(src.Key), watching, src.SearchWord()),
		stored:  noCredentialsCopy, buttons: []string{editButtonCopy}, focused: false,
	}
}

// serverCard returns the card of a server: its address and user, its albums once a listing
// has counted them, and whether it is in search. A Plex server that needs linking again says
// so in place of its address. Its first button signs in again to a server that needs it and
// tests any other. Edit and Remove follow it.
//
// Parameters:
//   - src: the server.
//
// Returns:
//   - card: the card.
func (s *State) serverCard(src *sourcecard.Source) card {
	acct := s.details.servers[src.Key]
	shown := format.Join(acct.URL, acct.User, s.albums(src.Key), src.SearchWord())
	button := caption.TestCopy

	if src.Status == source.StatusSignIn {
		button = caption.SignInCopy

		if src.Kind == accounts.KindPlex {
			shown = format.Join(notLinkedLead, src.SearchWord())
		}
	}

	stored := sourcecard.BackendName(s.details.backend)
	if errors.Is(src.Err, secrets.ErrNotFound) {
		stored = noCredentialsCopy
	}

	return card{
		status: s.statusOf(src), name: src.Name, kind: src.KindName(), details: shown, stored: stored,
		buttons: []string{button, editButtonCopy, box.RemoveCopy}, focused: false,
	}
}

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
//   - card: the card.
func (s *State) soundcloudCard(src *sourcecard.Source) card {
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

	return card{
		status: s.statusOf(src), name: src.Name, kind: src.KindName(),
		details: format.Join(append(parts, src.SearchWord())...), stored: stored,
		buttons: []string{caption.TestCopy, caption.SignInCopy, editButtonCopy, box.RemoveCopy}, focused: false,
	}
}

// statusOf returns how a server's card shows its status: checking while a test runs, and
// otherwise the status of its last call.
//
// Parameters:
//   - src: the server.
//
// Returns:
//   - Badge: the mark, the word and their color.
func (s *State) statusOf(src *sourcecard.Source) sourcecard.Badge {
	if _, running := s.testing[src.Key]; running {
		return sourcecard.Badge{Mark: style.GlyphLoading, Word: sourcecard.CheckingCopy, Tone: theme.Accent}
	}

	switch src.Status {
	case source.StatusConnected:
		return sourcecard.Badge{Mark: style.GlyphStatus, Word: connectedCopy, Tone: theme.Success}
	case source.StatusSignIn:
		word := sourcecard.SignInCopy
		if src.Kind == accounts.KindPlex {
			word = sourcecard.NotLinkedCopy
		}

		return sourcecard.Badge{Mark: style.GlyphSignIn, Word: word, Tone: theme.Warning}
	case source.StatusOffline:
		return sourcecard.Badge{Mark: style.GlyphFailed, Word: sourcecard.OfflineCopy, Tone: theme.Error}
	default:
		// A server not checked yet gets the dim dot, as in the sidebar.
		return sourcecard.Badge{Mark: style.GlyphStatus, Word: notCheckedCopy, Tone: theme.TextDim}
	}
}
