// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sourcecard

import (
	"strconv"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/source/local/watch"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/ui/theme"
)

// Source is one source the Sources view shows a card for, and the Settings view a row: the local
// files, one server, or one YouTube or SoundCloud account.
type Source struct {
	// Searcher answers the source's searches. The card's test asks it to describe the server, or
	// to summarize a SoundCloud account. A server that could not be connected gets a searcher
	// whose every call fails with Err.
	Searcher source.Searcher
	// Err is why the server could not be connected, or nil.
	Err error
	// Key is the key the source is registered under, such as "local" or "subsonic:3".
	Key string
	// Name is what the sidebar calls the source, such as "Local" or "attic".
	Name string
	// Kind is the kind of source, such as "local" or "subsonic".
	Kind string
	// Host is the host name a YouTube or SoundCloud card starts its details with, such as
	// youtube.com.
	Host string
	// Status is what the source's last call said about it.
	Status source.Status
	// InSearch reports whether a search of every source asks this one.
	InSearch bool
	// Local reports whether the source is the local files, which have no server to test and
	// cannot be removed.
	Local bool
}

// Badge is how a source's status shows: a mark and a word in a tone, at the right of a Sources
// card's top border and in the Settings view's Sources section.
type Badge struct {
	// Mark is the glyph before the word.
	Mark string
	// Word says what the status is.
	Word string
	// Tone colors the mark and the word.
	Tone theme.Token
}

// LocalActivity is what the local files are doing: a scan, and keeping the folders current by
// watching them or checking them on a timer.
type LocalActivity struct {
	// Folders holds how each music folder is kept current, as the watch last reported it.
	Folders []watch.Folder
	// Percent is how far the scan has come, from 0 to 100.
	Percent int
	// Poll is the minutes between checks of the folders gofi cannot watch, or 0 while it watches
	// every folder, or none.
	Poll int
	// Scanning reports whether a scan is running.
	Scanning bool
	// Watching reports whether every folder is watched for changes.
	Watching bool
	// Missing reports whether a folder is missing, such as a share that is not mounted, whose
	// tracks are kept.
	Missing bool
}

// Copy of how the music folders are kept current, which the Local card and the Settings view's
// Library section show.
const (
	// WatchingCopy says the music folders are watched for changes.
	WatchingCopy = "watching for changes"
	// MissingFolderCopy says a music folder is missing, such as a share that is not mounted.
	MissingFolderCopy = "folder missing"
	// MinutesUnit follows the minutes between checks of the folders gofi cannot watch.
	MinutesUnit = " min"
	// pollingLead says a music folder gofi cannot watch is checked on a timer, before the
	// minutes between checks.
	pollingLead = "checking every "
)

// Copy of the sources' status and where their credentials are kept, which the Sources cards and
// the Settings view show.
const (
	// SignInCopy says a server needs signing in again, on its card and in the sidebar.
	SignInCopy = "sign in"
	// OfflineCopy says a server could not be reached, on its card and in the sidebar.
	OfflineCopy = "offline"
	// NotLinkedCopy says an account is not linked: a Plex server that needs linking again, or a
	// scrobbling service on the Settings view.
	NotLinkedCopy = "not linked"
	// CheckingCopy says a check runs: a server being tested, or the Settings view's check of
	// the desktop.
	CheckingCopy = "checking"
	// keyringCopy says the credentials are in the OS keyring.
	keyringCopy = "OS keyring"
	// encryptedFileCopy says the credentials are in the encrypted secrets file.
	encryptedFileCopy = "encrypted file"
	// FilesCopy is the kind of the local files.
	FilesCopy = "files"
	// inSearchCopy says a search of every source asks the source.
	inSearchCopy = "in search"
	// notInSearchCopy says a search of every source leaves the source out.
	notInSearchCopy = "not in search"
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

// Polling says a music folder gofi cannot watch is checked on a timer, such as checking every
// 15 min.
//
// Parameters:
//   - minutes: the minutes between checks.
//
// Returns:
//   - string: the copy.
func Polling(minutes int) string {
	return pollingLead + strconv.Itoa(minutes) + MinutesUnit
}

// KindName names the kind of a source as the Sources cards and the Settings view do.
//
// Returns:
//   - string: the name, such as files or Subsonic, or the kind as it is for a kind the cards do
//     not know.
func (src *Source) KindName() string {
	if src.Local {
		return FilesCopy
	}

	return KindLabel(src.Kind)
}

// KindLabel names a kind of server or account as the Sources cards and the add menu do.
//
// Parameters:
//   - kind: the kind, such as subsonic.
//
// Returns:
//   - string: the name, such as Subsonic, or the kind as it is for a kind the cards do not
//     know.
func KindLabel(kind string) string {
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
