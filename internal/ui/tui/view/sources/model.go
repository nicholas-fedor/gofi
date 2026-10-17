// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/sources/accounts"
	"github.com/nicholas-fedor/gofi/internal/sources/search"
	"github.com/nicholas-fedor/gofi/internal/sources/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// Status is what the outcome of a source's last call says about it, which its card shows.
type Status int

// Source is one source the Sources view shows a card for: the local files, one server, or one
// YouTube or SoundCloud account.
type Source struct {
	// Searcher answers the source's searches. The card's test asks it to describe the server, or
	// to summarize a SoundCloud account. A server that could not be connected gets a searcher
	// whose every call fails with Err.
	Searcher search.Searcher
	// Err is why the server could not be connected, or nil.
	Err error
	// Key is the key the source is registered under, such as "local" or "navidrome:3".
	Key string
	// Name is what the sidebar calls the source, such as "Local" or "attic".
	Name string
	// Kind is the kind of source, such as "local" or "subsonic".
	Kind string
	// Host is the host name a YouTube or SoundCloud card starts its details with, such as
	// youtube.com.
	Host string
	// Status is what the source's last call said about it.
	Status Status
	// InSearch reports whether a search of every source asks this one.
	InSearch bool
	// Local reports whether the source is the local files, which have no server to test and
	// cannot be removed.
	Local bool
}

// Admin changes the sources the Sources view lists, and reads what its cards show beyond the
// source list. Its calls run outside the update loop. The running gofi holds the instance lock,
// so it changes the sources in-process rather than through the source commands.
type Admin interface {
	// Accounts lists the servers the user added.
	Accounts(ctx context.Context) ([]accounts.Account, error)
	// Backend reads where credentials are kept: the secrets.backend setting, keyring or file.
	Backend(ctx context.Context) (string, error)
	// Folders reads the music folders.
	Folders(ctx context.Context) ([]string, error)
	// SetInSearch records whether a search of every source asks the source with key, which is
	// the local files' key for the music folders.
	SetInSearch(ctx context.Context, key string, on bool) error
	// Remove deletes the server with key, its credentials and its songs in the queue.
	Remove(ctx context.Context, key string) error
}

// Lineup is the part of the source set the Sources view counts from and changes: what the
// listings of a source have counted, and the sources a removal, a change of search and a test
// change.
type Lineup interface {
	// Albums returns how many albums the source with key lists, once a listing has counted them.
	Albums(key string) (int, bool)
	// Playlists returns how many playlists the source with key keeps, as its own listing counts
	// them, once a listing has counted them.
	Playlists(key string) (int, bool)
	// Drop removes the source with key and reports whether the active source changed.
	Drop(key string) bool
	// MarkInSearch records whether a search of every source asks the source with key.
	MarkInSearch(key string, on bool)
	// Report sets the status of the source with key from the outcome of a call made for it.
	Report(key string, err error)
}

// Deps is what the Sources view lists, counts and changes outside itself.
type Deps struct {
	// Sources returns every source, in display order.
	Sources func() []Source
	// Lineup counts the sources and takes in their changes.
	Lineup Lineup
	// Admin changes the sources and reads their details.
	Admin Admin
	// Run turns work into a command that runs outside the update loop.
	Run func(fn func(ctx context.Context) tea.Msg) tea.Cmd
	// Log receives the failures of the calls.
	Log *zerolog.Logger
}

// State is the state of the Sources view: the card under the cursor, the calls in flight, the
// source the remove dialog asks about, and the add source menu.
//
// It holds no lock, so only the update loop may use it. Its calls run outside the loop and hand
// their outcome back as messages for Update.
type State struct {
	// deps is what the view lists, counts and changes.
	deps Deps
	// testing holds the keys of the sources being tested.
	testing map[string]struct{}
	// busy holds the keys of the sources with a change in flight.
	busy map[string]struct{}
	// summaries holds what the last test of each SoundCloud source read of its account, by key.
	summaries map[string]soundcloud.Summary
	// removing is the key of the source the remove dialog asks about, or "" when it is closed.
	removing string
	// details holds what the cards show beyond the source list.
	details details
	// local is what the local files are doing.
	local LocalActivity
	// adding is the add source menu.
	adding addMenu
	// cursor is the position of the focused card.
	cursor int
}

// The statuses of a source.
const (
	// StatusConnected means the source answered its last call, or holds the local files.
	StatusConnected Status = iota + 1
	// StatusUnchecked means nothing has been asked of the server yet.
	StatusUnchecked
	// StatusSignIn means the server refused its credentials, or they are missing.
	StatusSignIn
	// StatusOffline means the server could not be reached, or failed in some other way.
	StatusOffline
)

// New returns the Sources view, with the first card focused, no details read yet and the add
// source menu closed.
//
// Parameters:
//   - deps: the sources, how they count and change, the admin, how its calls run, and where
//     their failures go.
//
// Returns:
//   - *State: the view, which reads nothing until Open is called.
func New(deps Deps) *State {
	return &State{
		deps: deps, testing: map[string]struct{}{}, busy: map[string]struct{}{},
		summaries: map[string]soundcloud.Summary{}, removing: "",
		details: details{
			servers: map[string]Server{}, logins: map[string]youtube.Login{}, googles: nil, backend: "",
			folders: nil,
		},
		local:  LocalActivity{Folders: nil, Percent: 0, Poll: 0, Scanning: false, Watching: false, Missing: false},
		adding: addMenu{cursor: 0, open: false}, cursor: 0,
	}
}

// Follow puts the cursor on the card of the source with key, as after a rename moved it.
//
// Parameters:
//   - key: the source's key. A key the sources do not hold leaves the cursor where it is.
func (s *State) Follow(key string) {
	index := slices.IndexFunc(s.deps.Sources(), func(src Source) bool { return src.Key == key })
	if index >= 0 {
		s.cursor = index
	}
}

// byKey returns the source with key.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - Source: the source.
//   - bool: false when the sources hold none with key.
func (s *State) byKey(key string) (Source, bool) {
	list := s.deps.Sources()

	index := slices.IndexFunc(list, func(src Source) bool { return src.Key == key })
	if index < 0 {
		return Source{}, false
	}

	return list[index], true
}
