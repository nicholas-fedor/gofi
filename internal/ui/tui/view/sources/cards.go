// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"errors"
	"strconv"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/widget/dialog"
)

// Badge is how a card shows its source's status: a mark and a word in a tone, at the right of
// its top border. The Settings view's Sources section shows the same.
type Badge struct {
	// Mark is the glyph before the word.
	Mark string
	// Word says what the status is.
	Word string
	// Tone colors the mark and the word.
	Tone theme.Token
}

// card is one card of the Sources view as it is drawn.
type card struct {
	// status is the mark and word at the right of the top border.
	status Badge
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
	// SignInCopy says a server needs signing in again, on its card and in the sidebar.
	SignInCopy = "sign in"
	// OfflineCopy says a server could not be reached, on its card and in the sidebar.
	OfflineCopy = "offline"
	// sourcesTitle is the title of the panel.
	sourcesTitle = "Sources"
	// configuredCopy follows the number of sources in the panel's top border.
	configuredCopy = "configured"
	// filesCopy is the kind of the local files.
	filesCopy = "files"
	// tracksKeptCopy follows MissingFolderCopy: the missing folder's tracks stay in the library.
	tracksKeptCopy = "tracks kept"
	// inSearchCopy says a search of every source asks the source.
	inSearchCopy = "in search"
	// notInSearchCopy says a search of every source leaves the source out.
	notInSearchCopy = "not in search"
	// notLinkedLead starts the details of a Plex server that needs linking again.
	notLinkedLead = "Not linked"
	// credentialsCopy starts the second row of a card.
	credentialsCopy = "Credentials"
	// noCredentialsCopy says a source keeps no credentials.
	noCredentialsCopy = "none"
	// keyringCopy says the credentials are in the OS keyring.
	keyringCopy = "OS keyring"
	// encryptedFileCopy says the credentials are in the encrypted secrets file.
	encryptedFileCopy = "encrypted file"
	// editButtonCopy is the button that edits a source.
	editButtonCopy = "Edit"
	// scanningCopy says the music folders are being scanned, before the percentage.
	scanningCopy = "scanning"
	// readyCopy says the local files are indexed and no scan is running.
	readyCopy = "ready"
	// connectedCopy says a server answered its last call.
	connectedCopy = "connected"
	// NotLinkedCopy says an account is not linked: a Plex server that needs linking again, or a
	// scrobbling service on the Settings view.
	NotLinkedCopy = "not linked"
	// notCheckedCopy says nothing has been asked of a server yet.
	notCheckedCopy = "not checked"
	// CheckingCopy says a check runs: a server being tested, or the Settings view's check of
	// the desktop.
	CheckingCopy = "checking"
)

// BackendName names where the credentials are kept.
//
// Parameters:
//   - backend: the secrets.backend setting.
//
// Returns:
//   - string: the place, or the setting as it is when it names no known place.
func BackendName(backend string) string {
	switch backend {
	case secrets.BackendKeyring:
		return keyringCopy
	case secrets.BackendFile:
		return encryptedFileCopy
	default:
		return backend
	}
}

// KindName names the kind of a source as the cards do.
//
// Returns:
//   - string: the name, such as files or Subsonic, or the kind as it is for a kind the cards do
//     not know.
func (src *Source) KindName() string {
	if src.Local {
		return filesCopy
	}

	return kindName(src.Kind)
}

// kindName names a kind of server or account as the cards do.
//
// Parameters:
//   - kind: the kind, such as subsonic.
//
// Returns:
//   - string: the name, such as Subsonic, or the kind as it is for a kind the cards do not
//     know.
func kindName(kind string) string {
	switch kind {
	case accounts.KindSubsonic:
		return "Subsonic"
	case accounts.KindJellyfin:
		return "Jellyfin"
	case accounts.KindPlex:
		return "Plex"
	case accounts.KindYouTube:
		return "YouTube"
	case accounts.KindSoundCloud:
		return soundcloud.Name
	default:
		return kind
	}
}

// SearchWord says whether a search of every source asks the source.
//
// Returns:
//   - string: in search or not in search.
func (src *Source) SearchWord() string {
	if src.InSearch {
		return inSearchCopy
	}

	return notInSearchCopy
}

// Badge returns how a source's card shows its status: the scan or ready for the local files,
// checking while a server's test runs, and otherwise the status of its last call.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - Badge: the mark, the word and their color.
func (s *State) Badge(src *Source) Badge {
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
	list := s.deps.Sources()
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
func (s *State) localBadge() Badge {
	if s.local.Scanning {
		return Badge{
			Mark: style.GlyphStatus, Word: scanningCopy + " " + strconv.Itoa(s.local.Percent) + "%", Tone: theme.Accent,
		}
	}

	return Badge{Mark: style.GlyphStatus, Word: readyCopy, Tone: theme.Success}
}

// localCard returns the card of the local files: the music folders, the albums once a listing
// has counted them, how they are kept current and whether they are in search, with the scan as
// the status while it runs. The folders read watching for changes while gofi watches every one,
// and checking every 15 min, or the minutes the settings hold, while it checks any on a timer.
// A missing folder, such as a share that is not mounted, reads folder missing and tracks kept in
// place of either. With library.watch off, they read none of it. Its one button, Edit, opens the
// Settings view's Library section.
//
// Parameters:
//   - src: the local files.
//
// Returns:
//   - card: the card.
func (s *State) localCard(src *Source) card {
	parts := make([]string, 0, len(s.details.folders))
	for _, folder := range s.details.folders {
		parts = append(parts, format.HomePath(folder))
	}

	watching := ""

	switch {
	case s.local.Missing:
		watching = format.Join(MissingFolderCopy, tracksKeptCopy)
	case s.local.Watching:
		watching = WatchingCopy
	case s.local.Poll > 0:
		watching = Polling(s.local.Poll)
	default:
		// The folders are not watched, or the watch has not reported yet.
	}

	return card{
		status: s.localBadge(), name: src.Name, kind: filesCopy,
		details: format.Join(strings.Join(parts, style.Separator), s.albums(src.Key), watching, src.SearchWord()),
		stored:  noCredentialsCopy, buttons: []string{editButtonCopy}, focused: false,
	}
}

// serverCard returns the card of a server: its address and user, its albums once a listing
// has counted them, and whether it is in search. A Plex server that needs linking again says
// so in place of its address. Its first button signs in again to a server that needs it, and
// tests any other, and Edit and Remove follow it.
//
// Parameters:
//   - src: the server.
//
// Returns:
//   - card: the card.
func (s *State) serverCard(src *Source) card {
	acct := s.details.servers[src.Key]
	shown := format.Join(acct.URL, acct.User, s.albums(src.Key), src.SearchWord())
	button := signin.TestCopy

	if src.Status == source.StatusSignIn {
		button = signin.SignInCopy

		if src.Kind == accounts.KindPlex {
			shown = format.Join(notLinkedLead, src.SearchWord())
		}
	}

	stored := BackendName(s.details.backend)
	if errors.Is(src.Err, secrets.ErrNotFound) {
		stored = noCredentialsCopy
	}

	return card{
		status: s.statusOf(src), name: src.Name, kind: src.KindName(), details: shown, stored: stored,
		buttons: []string{button, editButtonCopy, dialog.RemoveCopy}, focused: false,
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
func (s *State) statusOf(src *Source) Badge {
	if _, running := s.testing[src.Key]; running {
		return Badge{Mark: style.GlyphLoading, Word: CheckingCopy, Tone: theme.Accent}
	}

	switch src.Status {
	case source.StatusConnected:
		return Badge{Mark: style.GlyphStatus, Word: connectedCopy, Tone: theme.Success}
	case source.StatusSignIn:
		word := SignInCopy
		if src.Kind == accounts.KindPlex {
			word = NotLinkedCopy
		}

		return Badge{Mark: style.GlyphSignIn, Word: word, Tone: theme.Warning}
	case source.StatusOffline:
		return Badge{Mark: style.GlyphFailed, Word: OfflineCopy, Tone: theme.Error}
	default:
		// A server not checked yet gets the dim dot, as in the sidebar.
		return Badge{Mark: style.GlyphStatus, Word: notCheckedCopy, Tone: theme.TextDim}
	}
}
