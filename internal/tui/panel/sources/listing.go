// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/box"
	"github.com/nicholas-fedor/gofi/internal/tui/components/caption"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/theme"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/sources/card"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Copy of the Sources view, from the Sources board.
const (
	// configuredCopy follows the number of sources in the panel's top border.
	configuredCopy = "configured"
	// tracksKeptCopy follows MissingFolderCopy and says the missing folder's tracks stay in the library.
	tracksKeptCopy = "tracks kept"
	// notLinkedLead starts the details of a Plex server that needs linking again.
	notLinkedLead = "Not linked"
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

// Art returns no art tiles, since the Sources view shows no cover.
//
// Parameters:
//   - _: unused.
//
// Returns:
//   - []artwork.Want: always nil.
func (s *State) Art(layout.Rect) []artwork.Want {
	return nil
}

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

// Crumbs returns the view's title, its place in the breadcrumb.
//
// Returns:
//   - []string: the title.
func (s *State) Crumbs() []string {
	return []string{Title}
}

// Cursor returns the place of the focused card in the list.
//
// Returns:
//   - int: the cursor.
func (s *State) Cursor() int {
	return s.cursor
}

// Focused returns the row the shared keys act on, which no card of the Sources view is.
//
// Returns:
//   - view.Row: the zero row.
//   - bool: always false.
func (s *State) Focused() (view.Row, bool) {
	return view.Row{}, false
}

// FocusedSource returns the source of the focused card, keeping the cursor on the list.
//
// Returns:
//   - sourcecard.Source: the source.
//   - bool: false when there is no source.
func (s *State) FocusedSource() (sourcecard.Source, bool) {
	list := s.deps.Lineup.Sources()
	if len(list) == 0 {
		s.cursor = 0

		return sourcecard.Source{}, false
	}

	s.cursor = max(min(s.cursor, len(list)-1), 0)

	return list[s.cursor], true
}

// Local returns what the local files are doing, as the watch and the scans last reported it.
//
// Returns:
//   - LocalActivity: the activity, whose folders are a copy.
func (s *State) Local() sourcecard.LocalActivity {
	activity := s.local

	activity.Folders = slices.Clone(s.local.Folders)

	return activity
}

// Marked appends no keys, since the Sources view shows no favorite's mark.
//
// Parameters:
//   - keys: the keys so far.
//
// Returns:
//   - []favorites.Key: keys as they are.
func (s *State) Marked(keys []favorites.Key) []favorites.Key {
	return keys
}

// Menu reports whether the add source menu or the remove dialog shows, which takes every key and
// click while it does.
//
// Returns:
//   - bool: whether either shows.
func (s *State) Menu() bool {
	return s.MenuOpen() || s.Removing()
}

// Scan takes in how far a whole scan of the music folders has come.
//
// Parameters:
//   - running: whether the scan runs.
//   - percent: how far it has come, from 0 to 100.
func (s *State) Scan(running bool, percent int) {
	s.local.Scanning, s.local.Percent = running, percent
}

// Server returns the address and user of a server's account, as its card shows them.
//
// Parameters:
//   - key: the server's key.
//
// Returns:
//   - Server: the address and user, or blanks for a key the details do not hold yet.
func (s *State) Server(key string) Server {
	return s.details.servers[key]
}

// Sources returns every source the cards show, in display order.
//
// Returns:
//   - []Source: the sources.
func (s *State) Sources() []sourcecard.Source {
	return s.deps.Lineup.Sources()
}

// Typing reports whether a field of the view has the focus, which the Sources view never has,
// since it shows no field.
//
// Returns:
//   - bool: always false.
func (s *State) Typing() bool {
	return false
}

// Watch takes in how the music folders are kept current, as the watch reports it.
//
// Parameters:
//   - status: the watch's report.
func (s *State) Watch(status *source.WatchStatus) {
	s.local.Watching = status.Watching
	s.local.Poll = int(status.PollEvery / time.Minute)
	s.local.Missing = status.Missing
	s.local.Folders = slices.Clone(status.Folders)
}

// YouTubeLogin returns how a YouTube source signs in, as its card says. It also returns whether
// the source keeps a Google sign-in, in use or not, for its Edit dialog.
//
// Parameters:
//   - key: the source's key.
//
// Returns:
//   - youtubelogin.Login: the sign-in, or no account for a source whose sign-in is not known.
//   - bool: whether the source keeps a Google sign-in.
func (s *State) YouTubeLogin(key string) (youtubelogin.Login, bool) {
	return s.details.logins[key], s.details.googles[key]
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
//   - []card.Card: the cards.
func (s *State) cards() []card.Card {
	list := s.deps.Lineup.Sources()
	cursor := max(min(s.cursor, len(list)-1), 0)
	cards := make([]card.Card, 0, len(list))

	for i := range list {
		src := &list[i]

		var shown card.Card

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

		shown.Focused = i == cursor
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
//   - card.Card: the card.
func (s *State) localCard(src *sourcecard.Source) card.Card {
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

	return card.Card{
		Status: s.localBadge(), Name: src.Name, Kind: sourcecard.FilesCopy,
		Details: format.Join(strings.Join(parts, style.Separator), s.albums(src.Key), watching, src.SearchWord()),
		Stored:  noCredentialsCopy, Buttons: []string{editButtonCopy}, Focused: false,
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
//   - card.Card: the card.
func (s *State) serverCard(src *sourcecard.Source) card.Card {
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

	return card.Card{
		Status: s.statusOf(src), Name: src.Name, Kind: src.KindName(), Details: shown, Stored: stored,
		Buttons: []string{button, editButtonCopy, box.RemoveCopy}, Focused: false,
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
