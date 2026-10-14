// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/library/watch"
	"github.com/nicholas-fedor/gofi/internal/sources/local"
	"github.com/nicholas-fedor/gofi/internal/sources/remote"
	"github.com/nicholas-fedor/gofi/internal/sources/youtube"
)

// SourceAdmin changes the sources the Sources view lists, and reads what its cards show beyond
// the source list. Its calls run outside the update loop. The running gofi holds the instance
// lock, so it changes the sources in-process rather than through the source commands.
type SourceAdmin interface {
	// Accounts lists the servers the user added.
	Accounts(ctx context.Context) ([]accounts.Account, error)
	// Backend reads where credentials are kept: the secrets.backend setting, keyring or file.
	Backend(ctx context.Context) (string, error)
	// Folders reads the music folders.
	Folders(ctx context.Context) ([]string, error)
	// SetInSearch records whether a search of every source asks the source with key, which is
	// [local.Name] for the music folders.
	SetInSearch(ctx context.Context, key string, on bool) error
	// Remove deletes the server with key, its credentials and its songs in the queue.
	Remove(ctx context.Context, key string) error
}

// describer checks a server and names the software it runs, as the searcher of a connected
// server does.
type describer interface {
	// Describe checks the server and returns the software it runs, such as navidrome, or "".
	Describe(ctx context.Context) (string, error)
}

// sourceDetails is what the cards show beyond the source list.
type sourceDetails struct {
	// servers holds each server's address and user, by key.
	servers map[string]serverDetails
	// logins holds how each YouTube source signs in, by key.
	logins map[string]youtube.Login
	// backend is the secrets.backend setting, keyring or file, or "" while it is not known.
	backend string
	// folders are the music folders.
	folders []string
}

// serverDetails is the address and user of one server's account.
type serverDetails struct {
	// url is the server address.
	url string
	// user is the account name on the server, or "" for an account that logs in with a key.
	user string
}

// localActivity is what the local files are doing: a scan, and keeping the folders current by
// watching them or checking them on a timer.
type localActivity struct {
	// folders holds how each music folder is kept current, as the watch last reported it.
	folders []watch.Folder
	// percent is how far the scan has come, from 0 to 100.
	percent int
	// poll is the minutes between checks of the folders gofi cannot watch, or 0 while it
	// watches every folder, or none.
	poll int
	// scanning reports whether a scan is running.
	scanning bool
	// watching reports whether every folder is watched for changes.
	watching bool
	// missing reports whether a folder is missing, such as a share that is not mounted, whose
	// tracks are kept.
	missing bool
}

// sourcesState is the state of the Sources view: the card under the cursor, the calls in
// flight, and the source the remove dialog asks about.
//
// A sourcesState holds no lock, so only the update loop may use it. Its calls run outside the
// loop and hand their outcome back as messages for update.
type sourcesState struct {
	// admin changes the sources and reads their details.
	admin SourceAdmin
	// lineup holds the sources the cards show, shared with the rest of the model.
	lineup *sourceSet
	// run turns work into a command that runs outside the update loop.
	run runFunc
	// log receives the failures of the calls.
	log *zerolog.Logger
	// testing holds the keys of the sources being tested.
	testing map[string]struct{}
	// busy holds the keys of the sources with a change in flight.
	busy map[string]struct{}
	// removing is the key of the source the remove dialog asks about, or "" when it is closed.
	removing string
	// details holds what the cards show beyond the source list.
	details sourceDetails
	// local is what the local files are doing.
	local localActivity
	// cursor is the position of the focused card.
	cursor int
}

// sourceDetailsMsg delivers the details the cards show.
type sourceDetailsMsg struct {
	// err is why the details could not be read, or nil.
	err error
	// details are the details.
	details sourceDetails
}

// sourceTestedMsg delivers the outcome of testing a source.
type sourceTestedMsg struct {
	// err is the test's failure, or nil.
	err error
	// key is the key of the source.
	key string
}

// sourceSearchMsg delivers the outcome of putting a source in search or leaving it out.
type sourceSearchMsg struct {
	// err is the change's failure, or nil.
	err error
	// key is the key of the source.
	key string
	// on reports whether the source was put in search.
	on bool
}

// sourceRemovedMsg delivers the outcome of removing a source.
type sourceRemovedMsg struct {
	// err is the removal's failure, or nil.
	err error
	// key is the key of the source.
	key string
}

// sourcesChangedMsg tells the model that the source list changed: a source joined or left
// search, or was removed. The search asks the new list from its next query.
type sourcesChangedMsg struct {
	// switched reports whether the active source changed, because the removed source was
	// active. The model then lists the new active source.
	switched bool
}

// addSourceMsg asks the model for the add source menu.
type addSourceMsg struct{}

// editSourceMsg asks the model for the edit dialog of a source, or for the Settings view's
// Library section for the local files.
type editSourceMsg struct {
	// key is the key of the source.
	key string
}

// signInMsg asks the model for the sign-in flow of a server.
type signInMsg struct {
	// key is the key of the server.
	key string
}

// Keys of the Sources view, from the keymap board.
const (
	// addSourceKey opens the add source menu.
	addSourceKey = "n"
	// editSourceKey opens the edit dialog of the focused source.
	editSourceKey = "e"
	// testSourceKey tests the focused source.
	testSourceKey = "t"
	// inSearchKey puts the focused source in search, or leaves it out.
	inSearchKey = "i"
	// removeSourceKey asks to remove the focused source.
	removeSourceKey = "x"
	// confirmKey removes the source the remove dialog asks about.
	confirmKey = "y"
	// cancelKey closes the remove dialog, as esc does.
	cancelKey = "n"
)

// newSourcesState returns the Sources view of the sources in lineup, with the first card
// focused and no details read yet.
//
// Parameters:
//   - lineup: the sources the cards show.
//   - admin: changes the sources and reads their details.
//   - run: turns work into a command that runs outside the update loop.
//   - log: receives the failures of the calls.
//
// Returns:
//   - *sourcesState: the view.
func newSourcesState(lineup *sourceSet, admin SourceAdmin, run runFunc, log *zerolog.Logger) *sourcesState {
	return &sourcesState{
		admin: admin, lineup: lineup, run: run, log: log, testing: map[string]struct{}{}, busy: map[string]struct{}{},
		details: sourceDetails{
			servers: map[string]serverDetails{}, logins: map[string]youtube.Login{}, backend: "", folders: nil,
		},
		removing: "",
		local: localActivity{
			folders: nil, percent: 0, poll: 0, scanning: false, watching: false, missing: false,
		},
		cursor: 0,
	}
}

// ask opens the remove dialog for the focused card, unless it is the local files, which cannot
// be removed, or a change of it is in flight.
func (s *sourcesState) ask() {
	src, ok := s.focused()
	if !ok || src.Key == local.Name {
		return
	}

	if _, busy := s.busy[src.Key]; busy {
		return
	}

	s.removing = src.Key
}

// dialogKey handles a key press while the remove dialog is open: y or enter removes the
// source, and n or esc closes the dialog. Every other key but ctrl+c waits for the dialog.
//
// Parameters:
//   - key: the key press.
//
// Returns:
//   - tea.Cmd: the removal, or nil.
//   - bool: false for ctrl+c only, which the model handles.
func (s *sourcesState) dialogKey(key string) (tea.Cmd, bool) {
	switch key {
	case confirmKey, enterKey:
		return s.remove(), true
	case cancelKey, escKey:
		s.removing = ""

		return nil, true
	case quitKey:
		return nil, false
	default:
		return nil, true
	}
}

// focused returns the source of the focused card, keeping the cursor on the list.
//
// Returns:
//   - Source: the source.
//   - bool: false when there is no source.
func (s *sourcesState) focused() (Source, bool) {
	if len(s.lineup.list) == 0 {
		s.cursor = 0

		return Source{}, false
	}

	s.cursor = max(min(s.cursor, len(s.lineup.list)-1), 0)

	return s.lineup.list[s.cursor], true
}

// follow puts the cursor on the card of the source with key, as after a rename moved it.
//
// Parameters:
//   - key: the source's key. A key the sources do not hold leaves the cursor where it is.
func (s *sourcesState) follow(key string) {
	index := slices.IndexFunc(s.lineup.list, func(src Source) bool { return src.Key == key })
	if index >= 0 {
		s.cursor = index
	}
}

// key handles a key press: moving between the cards, the keys of the focused card, and the
// keys of the remove dialog while it is open. The dialog takes every key but ctrl+c.
//
// Parameters:
//   - key: the key press, as [tea.KeyPressMsg.String] names it.
//
// Returns:
//   - tea.Cmd: the command the key starts, or nil.
//   - bool: whether the key was the view's to handle. Other keys are left to the model.
func (s *sourcesState) key(key string) (tea.Cmd, bool) {
	if s.removing != "" {
		return s.dialogKey(key)
	}

	// The page keys go to the first card and the last.
	if listMoves(key) {
		s.cursor = moved(s.cursor, len(s.lineup.list), len(s.lineup.list), key)

		return nil, true
	}

	switch key {
	case addSourceKey:
		return func() tea.Msg { return addSourceMsg{} }, true
	case editSourceKey:
		return s.pressButton(editButtonCopy), true
	case testSourceKey:
		return s.test(), true
	case inSearchKey:
		return s.toggle(), true
	case removeSourceKey:
		s.ask()

		return nil, true
	case enterKey:
		return s.press(), true
	default:
		return nil, false
	}
}

// open reads the details the cards show, as the view opens.
//
// Returns:
//   - tea.Cmd: the command that reads them and delivers a sourceDetailsMsg.
func (s *sourcesState) open() tea.Cmd {
	admin := s.admin

	return s.run(func(ctx context.Context) tea.Msg {
		details, err := readDetails(ctx, admin)

		return sourceDetailsMsg{err: err, details: details}
	})
}

// update takes in the outcome of one of the view's calls. A failed call is logged and changes
// nothing. A test sets the source's status. A change of search or a removal changes the source
// list, and tells the model so.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command delivering a sourcesChangedMsg when the source list changed, or nil.
//   - bool: whether the message was the view's to handle.
func (s *sourcesState) update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case sourceDetailsMsg:
		s.landDetails(&msg)

		return nil, true
	case sourceTestedMsg:
		s.landTest(&msg)

		return nil, true
	case sourceSearchMsg:
		return s.landSearch(&msg), true
	case sourceRemovedMsg:
		return s.landRemoval(&msg), true
	default:
		return nil, false
	}
}

// readDetails reads what the cards show beyond the source list: the music folders, where
// credentials are kept, the address and user of every server, and how every YouTube source signs
// in, by key.
//
// Parameters:
//   - ctx: bounds the reads.
//   - admin: reads the details.
//
// Returns:
//   - sourceDetails: the details.
//   - error: the first failed read.
func readDetails(ctx context.Context, admin SourceAdmin) (sourceDetails, error) {
	folders, err := admin.Folders(ctx)
	if err != nil {
		return sourceDetails{}, fmt.Errorf("read music folders: %w", err)
	}

	backend, err := admin.Backend(ctx)
	if err != nil {
		return sourceDetails{}, fmt.Errorf("read secrets backend: %w", err)
	}

	all, err := admin.Accounts(ctx)
	if err != nil {
		return sourceDetails{}, fmt.Errorf("list sources: %w", err)
	}

	servers := make(map[string]serverDetails, len(all))
	for i := range all {
		servers[remote.Key(&all[i])] = serverDetails{url: all[i].URL, user: all[i].User}
	}

	return sourceDetails{servers: servers, logins: readLogins(all), backend: backend, folders: folders}, nil
}
