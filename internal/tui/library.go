// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/library"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
	playlistsview "github.com/nicholas-fedor/gofi/internal/tui/panel/playlists"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/addto"
	"github.com/nicholas-fedor/gofi/internal/tui/panel/playlists/detail"
)

// ownPlaylists is gofi's own playlists as both the Playlists view and the Add to playlist menu
// read and change them.
type ownPlaylists interface {
	detail.Library
	addto.Library
}

// tracksMsg reports how loading an album's tracks for play or add went, and how the controller
// call that followed went.
type tracksMsg struct {
	// loadErr is why the tracks could not be loaded, or nil.
	loadErr error
	// playErr is why the controller refused the tracks, or nil. It says nothing about the source.
	playErr error
	// key is the key of the source the tracks were asked of.
	key string
	// gen is the generation of the lineup the key was pressed in.
	gen uint64
	// playlist reports whether the tracks were a playlist's, which a failure to load them names.
	playlist bool
}

// landTracks takes in the outcome of loading an album's tracks for play or add. The load sets the
// source's status, as a page of albums does. Either failure is logged and shows as a toast.
//
// Parameters:
//   - msg: the outcome.
//
// Returns:
//   - tea.Cmd: nil, since an error toast has no timer.
func (m *Model) landTracks(msg *tracksMsg) tea.Cmd {
	m.lineup.Report(msg.gen, msg.key, msg.loadErr)

	switch {
	case msg.loadErr != nil && msg.playlist:
		m.log.Warn().Err(msg.loadErr).Str("source", msg.key).Msg("could not load playlist")

		return m.view.toasts.Fail(msg.loadErr, ask.PlaylistTitle)
	case msg.loadErr != nil:
		m.log.Warn().Err(msg.loadErr).Str("source", msg.key).Msg("could not load album")

		return m.view.toasts.Fail(msg.loadErr, ask.AlbumTitle)
	case msg.playErr != nil:
		m.log.Warn().Err(msg.playErr).Msg("playback command failed")

		return m.view.toasts.Fail(msg.playErr, ask.PlayTitle)
	default:
		// The album plays or joins the queue.
		return nil
	}
}

// loadPlaylistItems loads a playlist's tracks with items and hands them to act, outside the update
// loop, as the tracks of an album load. The outcome comes back as a tracksMsg for the source
// with key in generation gen, which names the playlist when its tracks do not load.
//
// Parameters:
//   - key: the key of the source the tracks come from.
//   - gen: the generation the key was pressed in.
//   - items: loads the tracks as queue items.
//   - act: hands the items to the controller.
//
// Returns:
//   - tea.Cmd: the command.
func (m *Model) loadPlaylistItems(
	key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
	act func(ctx context.Context, items []queue.Item) error,
) tea.Cmd {
	return m.run(func(ctx context.Context) tea.Msg {
		loaded, err := items(ctx)
		if err != nil {
			return tracksMsg{loadErr: err, playErr: nil, key: key, gen: gen, playlist: true}
		}

		return tracksMsg{loadErr: nil, playErr: act(ctx, loaded), key: key, gen: gen, playlist: true}
	})
}

// ownLibrary returns gofi's own playlists as the Playlists view and the Add to playlist menu edit
// them.
//
// Parameters:
//   - opts: the model's options.
//
// Returns:
//   - ownPlaylists: the playlists, or nil while gofi keeps none.
//
//nolint:ireturn,iface // A missing library must reach the view and the menu as a nil interface.
func ownLibrary(opts *modelOptions) ownPlaylists {
	if opts.Playlists == nil {
		return nil
	}

	return opts.Playlists
}

// ownLists returns gofi's own lists: Favorites and Recently played while gofi keeps them, and the
// user's playlists.
//
// Parameters:
//   - opts: gofi's own playlists, or nil for none, and the favorites and the plays.
//
// Returns:
//   - *library.Lists: the lists, or nil without playlists.
func ownLists(opts *modelOptions) *library.Lists {
	if opts.Playlists == nil {
		return nil
	}

	return library.NewLists(opts.Playlists, opts.Favorites, opts.History)
}

// playlistSources returns the sources the Playlists view lists, in the order of its source menu.
//
// Returns:
//   - []playlistsview.Source: the sources.
func (m *Model) playlistSources() []playlistsview.Source {
	listed := m.follower.PlaylistSources()
	offered := make([]playlistsview.Source, 0, len(listed))

	for i := range listed {
		src := &listed[i]

		count, counted := m.follower.PlaylistTotal(src.Key)

		offered = append(offered, playlistsview.Source{
			Lists: src.Lists, Warm: src.Warm, Refresh: src.Refresh, Key: src.Key, Name: src.Name, Count: count,
			Status: src.Status, Counted: counted,
		})
	}

	return offered
}
