// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"slices"

	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/sourcelist"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/keymap"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/layout"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/active"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// Accounts changes the servers the Sources view lists, with its calls run outside the update loop.
// The running gofi holds the instance lock, so it changes the sources in-process rather than
// through the source commands.
type Accounts interface {
	// Accounts lists the servers the user added.
	Accounts(ctx context.Context) ([]accounts.Account, error)
	// SetInSearch records whether a search of every source includes the source with a key, which is
	// the local files' key for the music folders.
	SetInSearch(ctx context.Context, key string, on bool) error
	// Remove deletes the server with key, its credentials, and its songs in the queue.
	Remove(ctx context.Context, key string) error
	// MethodOf returns the sign-in method an account signs in with, or "" for a kind that does not
	// tell its methods apart.
	MethodOf(acct *accounts.Account) string
}

// Backend reads where credentials are kept, with its calls run outside the update loop.
type Backend interface {
	// Backend reads the secrets.backend setting, which is keyring or file.
	Backend(ctx context.Context) (string, error)
}

// Folders reads the music folders the local files' card shows, with its calls run outside the
// update loop.
type Folders interface {
	// Folders reads the music folders.
	Folders(ctx context.Context) ([]string, error)
}

// Lineup is the part of the lineup the Sources view counts from and changes. It has what the
// listings of a source have counted, and the sources a removal, a change of search, and a test
// change.
type Lineup interface {
	// Albums returns how many albums the source with key lists, once a listing has counted them.
	Albums(key string) (int, bool)
	// Playlists returns how many playlists the source with key keeps, once a listing has counted
	// them.
	Playlists(key string) (int, bool)
	// Drop removes the source with key and reports whether the active source changed.
	Drop(key string) bool
	// MarkInSearch records whether a search of every source includes the source with a key.
	MarkInSearch(key string, on bool)
	// Noted sets the status of the source with key from the outcome of a call made for it.
	Noted(key string, err error)
	// Sources returns every source, in display order.
	Sources() []sourcecard.Source
	// Connection returns the source with key.
	Connection(key string) (source.Connection, bool)
	// Add adds a new source in display order.
	Add(src *source.Connection)
	// Replace puts a source signed in to again or edited in its old connection's place and
	// reports whether it is the active source.
	Replace(src *source.Connection) bool
	// Tallied records how many albums the source with key lists.
	Tallied(key string, total int)
}

// Deps is what the Sources view lists, counts, and changes outside its runtime.
type Deps struct {
	// Lineup lists and counts the sources and takes in their changes.
	Lineup Lineup
	// Accounts changes the servers.
	Accounts Accounts
	// Backend reads where credentials are kept.
	Backend Backend
	// Folders reads the music folders.
	Folders Folders
	// Declarer declares each kind of source, whose declaration says which servers sign in by
	// linking, or is nil to declare none.
	Declarer accounts.Declarer
	// Ytdlp looks at yt-dlp and the JavaScript runtimes it needs, which the YouTube cards show, or
	// is nil to show nothing of it.
	Ytdlp func(ctx context.Context) toolchain.Toolchain
	// Log receives the failures of the calls that set no source's status.
	Log *zerolog.Logger
	// Kinds are the kinds of source listed in the add source menu, in its order.
	Kinds []AddKind
}

// State is the state of the Sources view.
//
// It holds no lock, so only the update loop may use it. Its calls run outside the loop and hand
// their outcome back as messages for Update.
type State struct {
	// rt is how the view's calls run.
	rt *view.Runtime
	// deps is what the view lists, counts, and changes.
	deps Deps
	// testing holds the keys of the sources being tested.
	testing map[string]struct{}
	// busy holds the keys of the sources with a change in flight.
	busy map[string]struct{}
	// summaries holds what the last test of each source read of its account, by key, which a
	// SoundCloud source's card shows.
	summaries map[string]source.Tested
	// tools is what the last look at yt-dlp found, or nil before the first.
	tools *toolchain.Toolchain
	// removing is the key of the source the remove dialog is open for, or "" when it is closed.
	removing string
	// details holds what the cards show beyond the source list.
	details details
	// local is what the local files are doing.
	local sourcecard.LocalActivity
	// adding is the add source menu.
	adding addMenu
	// cursor is the position of the focused card.
	cursor int
	// first is the first card shown while a scrollbar or the wheel has moved the cards away from
	// the cursor's page.
	first int
	// visible is how many cards fit in the panel.
	visible int
	// free reports whether a scrollbar or the wheel moved the cards, so they need not show the
	// cursor's page.
	free bool
}

// The Sources view is a tab's view.
var _ view.View = (*State)(nil)

// The TUI's sources serve the Sources view as its lineup, and the accounts manager changes the
// servers it lists.
var (
	_ Lineup   = (*active.TabSources)(nil)
	_ Accounts = (*manager.Manager)(nil)
)

// New returns the Sources view with the first card focused, the add source menu closed, and the
// details still to read.
//
// Parameters:
//   - rt: how the view's calls run.
//   - deps: the lineup the view lists, counts, and changes, the accounts, the credentials' backend,
//     the music folders, and where the failures go that set no source's status.
//
// Returns:
//   - *State: the view, which reads nothing until Open is called.
func New(rt *view.Runtime, deps Deps) *State {
	return &State{
		rt: rt, deps: deps, testing: map[string]struct{}{}, busy: map[string]struct{}{},
		summaries: map[string]source.Tested{}, tools: nil, removing: "",
		details: details{
			servers: map[string]serverAccount{}, logins: map[string]youtubelogin.Login{}, googles: nil, backend: "",
			folders: nil,
		},
		local: sourcecard.LocalActivity{
			Folders: nil, Percent: 0, Poll: 0, Scanning: false, Watching: false, Missing: false,
		},
		adding: addMenu{cursor: 0, open: false}, cursor: 0, first: 0, visible: 0, free: false,
	}
}

// Tab returns the Sources tab, which finds no one kind and has the sidebar count each source's
// albums.
//
// The tab shows no icon, because the sidebar heads its sources with the Sources view.
//
// Returns:
//   - view.Tab: the tab.
func Tab() view.Tab {
	return view.Tab{
		Title: Title, Icon: "", Find: catalog.KindAll, Count: sourcelist.CountAlbums, Number: view.TabSources,
		Finds: false, Browses: false,
	}
}

// Help returns the view keys, which the help overlay names after the global groups in the order the
// key line names them.
//
// Returns:
//   - keymap.Group: the SOURCES group.
func (s *State) Help() keymap.Group {
	return keymap.Group{Title: helpTitle, Entries: keyEntries()}
}

// Resize fits the view to the main panel and keeps how many cards fit. A panel with no room
// closes the add source menu.
//
// Parameters:
//   - area: the panel, border included.
//
// Returns:
//   - tea.Cmd: nil.
func (s *State) Resize(area layout.Rect) tea.Cmd {
	if area.Height == 0 {
		s.closeMenu()
	}

	s.visible = cardsIn(&area)

	return nil
}

// byKey returns the source with key.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - sourcecard.Source: the source.
//   - bool: false when the sources hold none with key.
func (s *State) byKey(key string) (sourcecard.Source, bool) {
	list := s.deps.Lineup.Sources()

	index := slices.IndexFunc(list, func(src sourcecard.Source) bool { return src.Key == key })
	if index < 0 {
		return sourcecard.Source{}, false
	}

	return list[index], true
}

// follow puts the cursor on the card of the source with key, such as after a rename moved it.
//
// Parameters:
//   - key: the source's key. A key the sources do not hold leaves the cursor where it is.
func (s *State) follow(key string) {
	index := slices.IndexFunc(s.deps.Lineup.Sources(), func(src sourcecard.Source) bool { return src.Key == key })
	if index >= 0 {
		s.cursor, s.free = index, false
	}
}
