// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"slices"
	"time"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/nicholas-fedor/gofi/internal/library/favorites"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/components/artwork"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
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

// Focused returns the row the shared keys act on, which no card of the Sources view is.
//
// Returns:
//   - view.Row: the zero row.
//   - bool: always false.
func (s *State) Focused() (view.Row, bool) {
	return view.Row{}, false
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
	return s.menuOpen() || s.removeOpen()
}

// Scan takes in how far a whole scan of the music folders has come.
//
// Parameters:
//   - running: whether the scan runs.
//   - percent: how far it has come, from 0 to 100.
func (s *State) Scan(running bool, percent int) {
	s.local.Scanning, s.local.Percent = running, percent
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

// focusedSource returns the source of the focused card. It first moves a cursor that is past the
// list back onto it.
//
// Returns:
//   - sourcecard.Source: the source.
//   - bool: false when there is no source.
func (s *State) focusedSource() (sourcecard.Source, bool) {
	list := s.deps.Lineup.Sources()
	if len(list) == 0 {
		s.cursor = 0

		return sourcecard.Source{}, false
	}

	s.cursor = max(min(s.cursor, len(list)-1), 0)

	return list[s.cursor], true
}
