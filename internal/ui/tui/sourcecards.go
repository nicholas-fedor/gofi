// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"errors"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/adrg/xdg"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/sources"
	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
)

// sourceCard is one card of the Sources view as it is drawn.
type sourceCard struct {
	// status is the mark and word at the right of the top border.
	status cardStatus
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

// cardStatus is how a card shows its source's status.
type cardStatus struct {
	// mark is the glyph before the word.
	mark string
	// word says what the status is.
	word string
	// tone colors the mark and the word.
	tone theme.Token
}

// Copy of the Sources view, from the Sources board.
const (
	// sourcesTitle is the title of the panel.
	sourcesTitle = "Sources"
	// configuredCopy follows the number of sources in the panel's top border.
	configuredCopy = "configured"
	// filesCopy is the kind of the local files.
	filesCopy = "files"
	// watchingCopy says the music folders are watched for changes.
	watchingCopy = "watching for changes"
	// pollingLead says a music folder gofi cannot watch is checked on a timer, before the
	// minutes between checks.
	pollingLead = "checking every "
	// pollingUnit follows the minutes between checks.
	pollingUnit = " min"
	// missingFolderCopy says a music folder is missing, such as a share that is not mounted.
	missingFolderCopy = "folder missing"
	// tracksKeptCopy follows missingFolderCopy: the missing folder's tracks stay in the library.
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
	// testCopy is the button that tests a server.
	testCopy = "Test"
	// signInButtonCopy is the button that signs in to a server again.
	signInButtonCopy = "Sign in"
	// editButtonCopy is the button that edits a source.
	editButtonCopy = "Edit"
	// scanningCopy says the music folders are being scanned, before the percentage.
	scanningCopy = "scanning"
	// readyCopy says the local files are indexed and no scan is running.
	readyCopy = "ready"
	// connectedCopy says a server answered its last call.
	connectedCopy = "connected"
	// notLinkedCopy says a Plex server needs linking again.
	notLinkedCopy = "not linked"
	// notCheckedCopy says nothing has been asked of a server yet.
	notCheckedCopy = "not checked"
	// checkingCopy says a server is being tested.
	checkingCopy = "checking"
)

// Values of the secrets.backend setting.
const (
	// keyringBackend keeps credentials in the OS keyring.
	keyringBackend = "keyring"
	// fileBackend keeps credentials in the encrypted secrets file.
	fileBackend = "file"
)

// albums describes how many albums a source lists, such as "498 albums".
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - string: the description, or "" until a listing of the source has counted them.
func (s *sourcesState) albums(key string) string {
	total, ok := s.lineup.total(key)
	if !ok {
		return ""
	}

	return format.Plural(total, "album")
}

// cards returns the cards of every source, in display order, with the cursor's card focused.
//
// Returns:
//   - []sourceCard: the cards.
func (s *sourcesState) cards() []sourceCard {
	cursor := max(min(s.cursor, len(s.lineup.list)-1), 0)
	cards := make([]sourceCard, 0, len(s.lineup.list))

	for i := range s.lineup.list {
		src := &s.lineup.list[i]

		var card sourceCard

		switch {
		case src.Key == sources.LocalKey:
			card = s.localCard(src)
		case src.Kind == accounts.KindYouTube:
			card = s.youtubeCard(src)
		case src.Kind == accounts.KindSoundCloud:
			card = s.soundcloudCard(src)
		default:
			card = s.serverCard(src)
		}

		card.focused = i == cursor
		cards = append(cards, card)
	}

	return cards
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
//   - sourceCard: the card.
func (s *sourcesState) localCard(src *Source) sourceCard {
	parts := make([]string, 0, len(s.details.folders))
	for _, folder := range s.details.folders {
		parts = append(parts, homeShort(folder))
	}

	status := cardStatus{mark: style.GlyphStatus, word: readyCopy, tone: theme.Success}
	if s.local.scanning {
		status = cardStatus{
			mark: style.GlyphStatus, word: scanningCopy + " " + strconv.Itoa(s.local.percent) + "%", tone: theme.Accent,
		}
	}

	watching := ""

	switch {
	case s.local.missing:
		watching = joinDetails(missingFolderCopy, tracksKeptCopy)
	case s.local.watching:
		watching = watchingCopy
	case s.local.poll > 0:
		watching = pollingLead + strconv.Itoa(s.local.poll) + pollingUnit
	default:
		// The folders are not watched, or the watch has not reported yet.
	}

	return sourceCard{
		status: status, name: src.Name, kind: filesCopy,
		details: joinDetails(strings.Join(parts, style.Separator), s.albums(src.Key), watching, searchWord(src)),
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
//   - sourceCard: the card.
func (s *sourcesState) serverCard(src *Source) sourceCard {
	acct := s.details.servers[src.Key]
	details := joinDetails(acct.url, acct.user, s.albums(src.Key), searchWord(src))
	button := testCopy

	if src.Status == StatusSignIn {
		button = signInButtonCopy

		if src.Kind == accounts.KindPlex {
			details = joinDetails(notLinkedLead, searchWord(src))
		}
	}

	stored := backendCopy(s.details.backend)
	if errors.Is(src.Err, secrets.ErrNotFound) {
		stored = noCredentialsCopy
	}

	return sourceCard{
		status: s.statusOf(src), name: src.Name, kind: kindCopy(src.Kind), details: details, stored: stored,
		buttons: []string{button, editButtonCopy, removeCopy}, focused: false,
	}
}

// statusOf returns how a server's card shows its status: checking while a test runs, and
// otherwise the status of its last call.
//
// Parameters:
//   - src: the server.
//
// Returns:
//   - cardStatus: the mark, the word and their color.
func (s *sourcesState) statusOf(src *Source) cardStatus {
	if _, running := s.testing[src.Key]; running {
		return cardStatus{mark: style.GlyphLoading, word: checkingCopy, tone: theme.Accent}
	}

	switch src.Status {
	case StatusConnected:
		return cardStatus{mark: style.GlyphStatus, word: connectedCopy, tone: theme.Success}
	case StatusSignIn:
		word := signInCopy
		if src.Kind == accounts.KindPlex {
			word = notLinkedCopy
		}

		return cardStatus{mark: style.GlyphSignIn, word: word, tone: theme.Warning}
	case StatusOffline:
		return cardStatus{mark: style.GlyphFailed, word: offlineCopy, tone: theme.Error}
	default:
		// A server not checked yet gets the dim dot, as in the sidebar.
		return cardStatus{mark: style.GlyphStatus, word: notCheckedCopy, tone: theme.TextDim}
	}
}

// backendCopy names where the credentials are kept.
//
// Parameters:
//   - backend: the secrets.backend setting.
//
// Returns:
//   - string: the place, or the setting as it is when it names no known place.
func backendCopy(backend string) string {
	switch backend {
	case keyringBackend:
		return keyringCopy
	case fileBackend:
		return encryptedFileCopy
	default:
		return backend
	}
}

// homeShort writes a path in the home directory with a tilde, as the cards show folders.
//
// Parameters:
//   - path: the absolute path.
//
// Returns:
//   - string: the path with the home directory replaced by ~, or the path as it is.
func homeShort(path string) string {
	home := xdg.Home

	switch {
	case home == "":
		return path
	case path == home:
		return "~"
	case strings.HasPrefix(path, home+string(filepath.Separator)):
		return "~" + path[len(home):]
	default:
		return path
	}
}

// kindCopy names a kind of source as the cards do.
//
// Parameters:
//   - kind: the kind, such as subsonic.
//
// Returns:
//   - string: the name, such as Subsonic, or the kind as it is for a kind the cards do not
//     know.
func kindCopy(kind string) string {
	switch kind {
	case sources.LocalKey:
		return filesCopy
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

// searchWord says whether a search of every source asks a source.
//
// Parameters:
//   - src: the source.
//
// Returns:
//   - string: in search or not in search.
func searchWord(src *Source) string {
	if src.InSearch {
		return inSearchCopy
	}

	return notInSearchCopy
}
