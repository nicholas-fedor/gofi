// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package addto

import (
	"context"
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/playlists"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// listedMsg delivers the playlists the Add to playlist menu lists, which it opens on while nothing
// else covers the screen.
type listedMsg struct {
	// Err is why the playlists could not be listed, or nil.
	Err error
	// Editor changes the playlists of the row's server, or is nil when the menu lists none.
	Editor source.PlaylistEditor
	// Request is what the menu adds.
	Request addRequest
	// Server is the name of the row's server, or "".
	Server string
	// Names are the names of gofi's own playlists.
	Names []string
	// Lists are the playlists of the row's server that the user can add to.
	Lists []catalog.Playlist
}

// addedMsg reports how adding to a playlist went, which the menu reports and follows by having the
// playlists listed again.
type addedMsg struct {
	// Err is why nothing was added, or nil.
	Err error
	// Name is the playlist's name.
	Name string
	// Body says what was added, such as Mezzanine · 11 tracks.
	Body string
}

// add adds what a request names to one of gofi's own playlists, outside the update loop.
//
// Parameters:
//   - name: the playlist's name.
//   - request: what to add.
//
// Returns:
//   - tea.Cmd: the add, which delivers an addedMsg, or nil while gofi keeps no playlists.
func (m *Menu) add(name string, request addRequest) tea.Cmd {
	lib := m.lib
	if lib == nil {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		items, err := request.Load(ctx)
		if err != nil {
			return addedMsg{Err: err, Name: name, Body: ""}
		}

		added, err := lib.Add(ctx, name, items)
		if err != nil {
			return addedMsg{Err: fmt.Errorf("add to playlist: %w", err), Name: name, Body: ""}
		}

		return addedMsg{Err: nil, Name: added.Playlist.Name, Body: request.body(len(items))}
	})
}

// addTo adds what a request names to one of the row's server's playlists, outside the update loop.
//
// Parameters:
//   - chosen: the playlist's entry.
//   - request: what to add.
//
// Returns:
//   - tea.Cmd: the add, which delivers an addedMsg.
func (m *Menu) addTo(chosen entry, request addRequest) tea.Cmd {
	editor := m.editor

	return m.run(func(ctx context.Context) tea.Msg {
		refs, err := request.refs(ctx)
		if err == nil {
			err = editor.AddToPlaylist(ctx, chosen.ref, refs)
		}

		if err != nil {
			return addedMsg{Err: fmt.Errorf("add to playlist: %w", err), Name: chosen.name, Body: ""}
		}

		return addedMsg{Err: nil, Name: chosen.name, Body: request.body(len(refs))}
	})
}

// ask lists the playlists the menu offers for a request. Those are gofi's own, and those of the
// request's server that the user can add to. The menu opens on the request once they have listed.
//
// Parameters:
//   - request: what the menu adds.
//
// Returns:
//   - tea.Cmd: the listing, which delivers a listedMsg, or nil while there is nothing to add to.
func (m *Menu) ask(request addRequest) tea.Cmd {
	lib := m.lib
	server, editable := m.serverOf(request.Source)

	if lib == nil && !editable {
		return nil
	}

	return m.run(func(ctx context.Context) tea.Msg {
		listed := listedMsg{Err: nil, Editor: nil, Request: request, Server: "", Names: nil, Lists: nil}

		if lib != nil {
			all, err := lib.List(ctx, playlists.DefaultSort)
			if err != nil {
				listed.Err = fmt.Errorf("list playlists: %w", err)

				return listed
			}

			for i := range all {
				listed.Names = append(listed.Names, all[i].Name)
			}
		}

		if editable {
			lists, err := changeable(ctx, &server)
			if err != nil {
				listed.Err = fmt.Errorf("list %s playlists: %w", server.Name, err)

				return listed
			}

			listed.Editor, listed.Server, listed.Lists = server.Editor, server.Name, lists
		}

		return listed
	})
}

// askNew asks for the New playlist dialog of an entry that creates a playlist. One of gofi's own is
// created and then what the menu adds goes into it. A playlist on the row's server is created with
// what the menu adds in it.
//
// Parameters:
//   - kind: the entry's kind, newOwn or newServer.
//
// Returns:
//   - tea.Cmd: the ask.
func (m *Menu) askNew(kind entryKind) tea.Cmd {
	request := m.adding

	if kind != newServer {
		return ask.Ask(ask.NewPlaylistMsg{
			Create: nil, Then: func(name string) tea.Cmd { return m.add(name, request) },
		})
	}

	editor, count := m.editor, 0

	return ask.Ask(ask.NewPlaylistMsg{
		Create: func(ctx context.Context, name string) error {
			refs, err := request.refs(ctx)
			if err != nil {
				return err
			}

			count = len(refs)

			_, err = editor.CreatePlaylist(ctx, name, refs)

			return err //nolint:wrapcheck // The dialog says what failed.
		},
		Then: func(name string) tea.Cmd {
			return func() tea.Msg { return addedMsg{Err: nil, Name: name, Body: request.body(count)} }
		},
	})
}

// serverOf returns the source with a key when its playlists take changes and list.
//
// Parameters:
//   - key: the source's key, or "".
//
// Returns:
//   - source.Connection: the source.
//   - bool: whether the source changes and lists its playlists.
func (m *Menu) serverOf(key string) (source.Connection, bool) {
	if key == "" {
		return source.Connection{}, false //nolint:exhaustruct // The zero connection names no source.
	}

	src, ok := m.sources(key)

	return src, ok && src.Editor != nil && src.Lists != nil
}

// refs loads the request's items and returns the Refs of those from its source.
//
// Parameters:
//   - ctx: bounds the load.
//
// Returns:
//   - []string: the Refs, in order.
//   - error: the failure to load the items.
func (r *addRequest) refs(ctx context.Context) ([]string, error) {
	items, err := r.Load(ctx)
	if err != nil {
		return nil, err
	}

	refs := make([]string, 0, len(items))

	for i := range items {
		if items[i].Source == r.Source {
			refs = append(refs, items[i].Ref)
		}
	}

	return refs, nil
}

// changeable lists the playlists of a server that the user can add to, in the server's default
// order.
//
// Parameters:
//   - ctx: bounds the listing.
//   - server: the server.
//
// Returns:
//   - []catalog.Playlist: the playlists whose entries the user can change.
//   - error: the listing's failure.
func changeable(ctx context.Context, server *source.Connection) ([]catalog.Playlist, error) {
	order := catalog.OfferedPlaylistSorts(server.PlaylistSorts)[0]
	lister := server.Lists

	page := func(ctx context.Context, offset int) (catalog.Page[catalog.Playlist], error) {
		query := catalog.PlaylistQuery{Offset: offset, Limit: listPage, Sort: order, Reversed: false}

		return lister.Playlists(ctx, query)
	}

	all, err := catalog.Collect(ctx, listPage, page)
	if err != nil {
		return nil, err
	}

	return slices.DeleteFunc(all, func(playlist catalog.Playlist) bool { return !playlist.EntriesEditable() }), nil
}
