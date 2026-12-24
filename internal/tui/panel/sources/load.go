// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"fmt"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/view"
)

// detailsMsg delivers the details the cards show.
type detailsMsg struct {
	// err is why the details could not be read, or nil.
	err error
	// details are what was read for the cards.
	details details
}

// testedMsg delivers the outcome of testing a source.
type testedMsg struct {
	// err is the test's failure, or nil.
	err error
	// key is the key of the source.
	key string
	// tested is what the test read of the source's account, or the zero Tested on a failure.
	tested source.Tested
}

// removedMsg delivers the outcome of removing a source.
type removedMsg struct {
	// err is the removal's failure, or nil.
	err error
	// key is the key of the source.
	key string
}

// details is what the cards show beyond the source list.
type details struct {
	// servers maps each server's key to its address and user.
	servers map[string]serverAccount
	// logins holds how each YouTube source signs in, by key.
	logins map[string]youtubelogin.Login
	// googles holds the keys of the YouTube sources that keep a Google sign-in, used or not.
	googles map[string]bool
	// backend is the secrets.backend setting, keyring or file, or "" while it is not known.
	backend string
	// folders are the music folders.
	folders []string
}

// serverAccount is the address, user, and sign-in method of one server's account.
type serverAccount struct {
	// URL is the server address.
	URL string
	// User is the account name on the server, or "" for an account that logs in with a key.
	User string
	// Method is the method the account signs in with for a kind whose accounts record one, such as
	// subsonic, or "" for the other kinds.
	Method string
}

// Open reads the details the cards show, and how yt-dlp is, as the view opens.
//
// Returns:
//   - tea.Cmd: the command that reads them and delivers them to Update.
func (s *State) Open() tea.Cmd {
	return tea.Batch(s.Reread(), s.probeYtdlp())
}

// Reread reads the details the cards show again, after a change to the settings, the credentials, or a
// source. It leaves out how yt-dlp is, which none of them changes.
//
// Returns:
//   - tea.Cmd: the command that reads them and delivers them to Update.
func (s *State) Reread() tea.Cmd {
	deps := s.deps

	return s.rt.Run(func(ctx context.Context) tea.Msg {
		read, err := readDetails(ctx, &deps)

		return detailsMsg{err: err, details: read}
	})
}

// Update takes in the outcome of one of the view's calls.
//
// A failed call is logged and changes nothing. A test sets the source's status, and the test of a
// YouTube source looks at yt-dlp again. A change of search or a removal changes the source list, and
// tells the caller so.
//
// Once credentials go to another store, the view reads its details again. An ask to sign in to a
// source again asks with the source's account. An ask to focus a source's card puts the cursor on
// it.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command delivering a [view.SourcesChangedMsg] when the source list changed, the
//     read or the look that follows the message, or nil.
//   - bool: whether the message was the view's to handle.
func (s *State) Update(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case detailsMsg:
		s.landDetails(&msg)

		return nil, true
	case testedMsg:
		return s.landTest(&msg), true
	case ytdlpMsg:
		s.tools = &msg.tools

		return nil, true
	case view.SourceSearchMsg:
		return s.landSearch(&msg), true
	case view.FocusSourceMsg:
		s.follow(msg.Key)

		return nil, true
	case ask.StoreChangedMsg:
		return s.Reread(), true
	case ask.AgainMsg:
		return s.signIn(msg.Key), true
	case removedMsg:
		return s.landRemoval(&msg), true
	default:
		return s.landAccount(msg)
	}
}

// added takes in a server an account dialog added or signed in to again. An added server joins the
// sources, and one signed in to again takes its old connection's place. A failure is logged unless
// its dialog stopped the call as it closed.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the read of the details, the test, and the ask to list the active source again, or
//     nil after a failure.
func (s *State) added(msg *ask.ServerAddedMsg) tea.Cmd {
	what := "could not add the source"
	if msg.Relinked {
		what = "could not sign in to the server"
	}

	switch {
	case s.failed(msg.Err, what):
		return nil
	case msg.Relinked:
		return s.replace(&msg.Conn)
	default:
		return s.join(msg)
	}
}

// failed logs an account dialog's failed add, sign-in, or edit, unless its dialog stopped the call
// as it closed.
//
// Parameters:
//   - err: the failure, or nil.
//   - what: the log message, such as could not add the source.
//
// Returns:
//   - bool: whether the call failed.
func (s *State) failed(err error, what string) bool {
	if err == nil {
		return false
	}

	if !errors.Is(err, context.Canceled) {
		s.deps.Log.Warn().Err(err).Msg(what)
	}

	return true
}

// join adds a new server to the sources and tests it.
//
// Parameters:
//   - msg: the outcome of the add.
//
// Returns:
//   - tea.Cmd: the read of the details and the test.
func (s *State) join(msg *ask.ServerAddedMsg) tea.Cmd {
	src := msg.Conn
	if msg.Albums >= 0 {
		s.deps.Lineup.Tallied(src.Key, msg.Albums)
	}

	s.deps.Lineup.Add(&src)

	return tea.Batch(s.Reread(), s.test(src.Key))
}

// landAccount takes in what an account dialog did, whether the dialog still shows or not:
//   - an added server joins the sources in display order, with the album count its sign-in gave
//     when it gave one.
//   - a server signed in to again or edited takes its old connection's place, among the sources by
//     its name, and a renamed source takes its new name.
//
// Each is tested at once, for its card to show whether it works. The cursor stays on the card it
// was on, and a replaced active source asks the TUI to list it again. A failed call is logged
// unless its dialog stopped it as it closed, and the dialog says why.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the read of the details, the test, and the ask to list the active source again, or
//     nil after a failure.
//   - bool: whether the message was such an outcome.
func (s *State) landAccount(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case ask.ServerAddedMsg:
		return s.added(&msg), true
	case ask.SourceEditedMsg:
		if s.failed(msg.Err, "could not edit the source") {
			return nil, true
		}

		return s.replace(&msg.Conn), true
	case ask.SourceRenamedMsg:
		return s.renamed(&msg), true
	default:
		return nil, false
	}
}

// renamed takes in a renamed source, which takes its new name. A failed rename is logged, and its
// dialog says why.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: the read of the details and the test, or nil after a failure or for a source the
//     view no longer lists.
func (s *State) renamed(msg *ask.SourceRenamedMsg) tea.Cmd {
	if msg.Err != nil {
		s.deps.Log.Warn().Err(msg.Err).Msg("could not rename the source")

		return nil
	}

	src, ok := s.deps.Lineup.Connection(msg.Key)
	if !ok {
		return nil
	}

	src.Name = msg.Name

	return s.replace(&src)
}

// replace puts a server signed in to again, edited, or renamed in its old connection's place and
// tests it, with the cursor kept on the card it was on.
//
// Parameters:
//   - src: the server.
//
// Returns:
//   - tea.Cmd: the read of the details, the test, and the ask to list the active source again.
func (s *State) replace(src *source.Connection) tea.Cmd {
	focused, _ := s.focusedSource()

	var relist tea.Cmd

	if s.deps.Lineup.Replace(src) {
		relist = ask.Ask(view.RefreshMsg{})
	}

	s.follow(focused.Key)

	return tea.Batch(s.Reread(), relist, s.test(src.Key))
}

// keptGoogles reads which YouTube accounts keep a Google sign-in in the secrets store, in use or
// not. It reads them by key, for the cards and the Edit dialog.
//
// Parameters:
//   - all: the accounts.
//
// Returns:
//   - map[string]bool: the keys of the accounts that keep one.
func keptGoogles(all []accounts.Account) map[string]bool {
	kept := map[string]bool{}

	for i := range all {
		if youtubelogin.KeepsGoogle(&all[i]) {
			kept[all[i].Key()] = true
		}
	}

	return kept
}

// readDetails reads what the cards show beyond the source list. It reads the music folders and
// where credentials are kept. It reads the address, user, and sign-in method of every server and
// how every YouTube source signs in, by key.
//
// Parameters:
//   - ctx: bounds the reads.
//   - deps: the music folders, the credentials' backend, and the accounts, which hold the details.
//
// Returns:
//   - details: the details.
//   - error: the first failed read.
func readDetails(ctx context.Context, deps *Deps) (details, error) {
	folders, err := deps.Folders.Folders(ctx)
	if err != nil {
		return details{}, fmt.Errorf("read music folders: %w", err)
	}

	backend, err := deps.Backend.Backend(ctx)
	if err != nil {
		return details{}, fmt.Errorf("read secrets backend: %w", err)
	}

	all, err := deps.Accounts.Accounts(ctx)
	if err != nil {
		return details{}, fmt.Errorf("list sources: %w", err)
	}

	servers := make(map[string]serverAccount, len(all))
	for i := range all {
		servers[all[i].Key()] = serverAccount{
			URL: all[i].URL, User: all[i].User, Method: deps.Accounts.MethodOf(&all[i]),
		}
	}

	return details{
		servers: servers, logins: readLogins(all), googles: keptGoogles(all), backend: backend, folders: folders,
	}, nil
}

// readLogins reads how each YouTube account signs in, by key, for the cards. An account whose
// sign-in gofi cannot read is left out, and its card shows no way to sign in.
//
// Parameters:
//   - all: the accounts.
//
// Returns:
//   - map[string]youtubelogin.Login: the sign-ins, by key.
func readLogins(all []accounts.Account) map[string]youtubelogin.Login {
	logins := map[string]youtubelogin.Login{}

	for i := range all {
		// Of fails for an account of another kind, which has no YouTube sign-in.
		login, err := youtubelogin.Of(&all[i])
		if err == nil {
			logins[all[i].Key()] = login
		}
	}

	return logins
}
