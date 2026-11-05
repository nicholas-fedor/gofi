// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"
	"github.com/rs/zerolog"

	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/canvas"
	accountdialog "github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/account"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/layout"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/style"
	sourcesview "github.com/nicholas-fedor/gofi/internal/ui/tui/view/sources"
)

// SourceAccounts lists, removes and puts in search the sources the Sources view lists. Its calls
// run outside the update loop.
type SourceAccounts interface {
	// Accounts lists the servers the user added.
	Accounts(ctx context.Context) ([]accounts.Account, error)
	// SetInSearch records whether a search of every source asks the source with key, which is
	// the local files' key for the music folders.
	SetInSearch(ctx context.Context, key string, on bool) error
	// Remove deletes the server with key, its credentials and its songs in the queue.
	Remove(ctx context.Context, key string) error
}

// BackendReader reads where credentials are kept, which the Sources view names. Its calls run
// outside the update loop.
type BackendReader interface {
	// Backend reads the secrets.backend setting: keyring or file.
	Backend(ctx context.Context) (string, error)
}

// sourcesAdmin changes the sources the Sources view lists through the accounts. It reads the music
// folders and where credentials are kept, which its cards show.
type sourcesAdmin struct {
	SourceAccounts
	BackendReader
	MusicLibrary
}

// sourcesLineup is the lineup as the Sources view counts from and changes it.
type sourcesLineup struct {
	// lineup holds the sources.
	lineup *lineup
}

// The accounts manager changes the sources. The admin serves the Sources view. The lineup counts
// the view's cards and takes in its changes. The session, which reads where credentials are kept,
// is checked where app hands it in.
var (
	_ SourceAccounts     = (*accounts.Manager)(nil)
	_ sourcesview.Admin  = sourcesAdmin{SourceAccounts: nil, BackendReader: nil, MusicLibrary: nil}
	_ sourcesview.Lineup = sourcesLineup{lineup: nil}
)

// newSourcesAdmin returns the admin of the Sources view, from the accounts, the reader of where
// credentials are kept and the music library the options hold.
//
// Parameters:
//   - opts: the options.
//
// Returns:
//   - sourcesAdmin: the admin.
func newSourcesAdmin(opts *Options) sourcesAdmin {
	return sourcesAdmin{SourceAccounts: opts.Accounts, BackendReader: opts.Backend, MusicLibrary: opts.Library}
}

// Albums returns how many albums the source with key lists, once a listing has counted them.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether a listing of the source has told it.
func (a sourcesLineup) Albums(key string) (int, bool) {
	return a.lineup.total(key)
}

// Drop removes the source with key and reports whether the active source changed.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - bool: whether the removed source was the active one.
func (a sourcesLineup) Drop(key string) bool {
	return a.lineup.drop(key)
}

// MarkInSearch records whether a search of every source asks the source with key.
//
// Parameters:
//   - key: the key of the source.
//   - on: whether the source is in search.
func (a sourcesLineup) MarkInSearch(key string, on bool) {
	a.lineup.markInSearch(key, on)
}

// Playlists returns the count the own listing of the source with key gives it, which its card
// shows. The count is how many playlists a source that keeps playlists alone lists, such as
// YouTube.
//
// Parameters:
//   - key: the key of the source.
//
// Returns:
//   - int: the count, or 0 when it is not known.
//   - bool: whether a listing of the source has told it.
func (a sourcesLineup) Playlists(key string) (int, bool) {
	src, ok := a.lineup.byKey(key)
	if !ok {
		return 0, false
	}

	return a.lineup.ownTotal(&src)
}

// Report sets the status of the source with key from the outcome of a call made for it in the
// current generation, as a test is.
//
// Parameters:
//   - key: the key of the source.
//   - err: the call's error, or nil.
func (a sourcesLineup) Report(key string, err error) {
	a.lineup.noted(key, err)
}

// newSourcesView returns the Sources view of the sources in a lineup, with the first card
// focused and no details read yet.
//
// Parameters:
//   - sources: the lineup, whose sources the cards show.
//   - admin: changes the sources and reads their details.
//   - run: turns work into a command that runs outside the update loop.
//   - log: receives the failures of the calls.
//
// Returns:
//   - *sourcesview.State: the view.
func newSourcesView(sources *lineup, admin sourcesview.Admin, run runFunc, log *zerolog.Logger) *sourcesview.State {
	return sourcesview.New(sourcesview.Deps{
		Sources: func() []sourcecard.Source { return cardSources(sources) }, Lineup: sourcesLineup{lineup: sources},
		Admin: admin, Run: run, Log: log, Kinds: addKinds(),
	})
}

// addKinds returns the kinds the account dialog adds, in its order, as the add source menu lists
// them.
//
// Returns:
//   - []sourcesview.AddKind: each kind with its label.
func addKinds() []sourcesview.AddKind {
	declared := accountdialog.Kinds()
	kinds := make([]sourcesview.AddKind, 0, len(declared))

	for i := range declared {
		kinds = append(kinds, sourcesview.AddKind{Name: declared[i].Name, Label: declared[i].Label})
	}

	return kinds
}

// cardSources returns every source of a lineup as the Sources view shows them, in display
// order.
//
// Parameters:
//   - sources: the lineup.
//
// Returns:
//   - []sourcesview.Source: the sources.
func cardSources(sources *lineup) []sourcecard.Source {
	shown := make([]sourcecard.Source, 0, len(sources.list))

	for i := range sources.list {
		src := &sources.list[i]

		shown = append(shown, sourcecard.Source{
			Test: src.Test, Err: src.Err, Key: src.Key, Name: src.Name, Kind: src.Kind, Host: src.Host,
			Status: src.Status, InSearch: src.InSearch, Local: src.Key == source.LocalKey,
		})
	}

	return shown
}

// drawSourcesTab draws the Sources view's panel, with the add source menu over it while it is
// open.
//
// Parameters:
//   - cv: the canvas to draw on.
//   - area: where the panel goes, including its border.
//   - vw: the TUI state, which holds the Sources view.
//   - pal: the styles to draw with.
func drawSourcesTab(cv *canvas.Canvas, area *layout.Rect, vw *view, pal *style.Palette) {
	look := sourcesview.Look{
		Zones: &sourcesview.Zones{AddSource: addSourceZone{}, MenuBox: menuBoxZone{}, MenuItem: menuItem},
	}

	sourcesview.Draw(cv, area, vw.sources, &look, pal)
}

// sourcesAsk handles what the Sources view asks the model for: the add source menu, the sign-in
// flow of a server and the edit of a source, and the changes it made to the source list.
//
// Parameters:
//   - msg: the message.
//
// Returns:
//   - tea.Cmd: the command the menu, flow or dialog starts as it opens, or the commands for the
//     new active source's first pages, or nil.
//   - bool: whether the message was such an ask or change.
func (m *Model) sourcesAsk(msg tea.Msg) (tea.Cmd, bool) {
	switch msg := msg.(type) {
	case sourcesview.AddAskMsg:
		return m.openAddMenu(), true
	case signin.AgainMsg:
		return m.withSecrets(signInFlow(msg.Key)), true
	case sourcesview.EditAskMsg:
		return m.openEdit(msg.Key), true
	case sourcesview.ChangedMsg:
		return m.sourcesChanged(msg), true
	default:
		return nil, false
	}
}
