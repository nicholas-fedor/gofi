// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package active

import (
	"context"

	tea "charm.land/bubbletea/v2"

	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/ask"
)

// TracksMsg reports how loading an album's tracks for play or add went, and how the controller
// call that followed went.
type TracksMsg struct {
	// LoadErr is why the tracks could not be loaded, or nil.
	LoadErr error
	// PlayErr is why the controller refused the tracks, or nil. It says nothing about the source.
	PlayErr error
	// Key is the key of the source the tracks were asked of.
	Key string
	// Gen is the generation of the sources the key was pressed in.
	Gen uint64
	// Playlist reports whether the tracks were a playlist's, which a failure to load them names.
	Playlist bool
}

// tracksLoader loads the tracks of what a key acts on outside the update loop, as the load of an
// album's tracks does, and reports the outcome as a [TracksMsg].
type tracksLoader struct {
	// run turns the load into a command that runs outside the update loop.
	run ask.Run
	// playlist reports whether the tracks are a playlist's.
	playlist bool
}

// LoadPlaylistItems returns the load of a playlist's tracks, which runs outside the update loop,
// as the tracks of an album load.
//
// The load's outcome comes back as a [TracksMsg] for the source with key in generation gen, which
// names the playlist when its tracks do not load.
//
// Parameters:
//   - run: turns the load into a command that runs outside the update loop.
//
// Returns:
//   - func: the load. Its items loads the tracks as queue items, and act hands them to the
//     controller.
func LoadPlaylistItems(run ask.Run) func(
	key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
	act func(ctx context.Context, items []queue.Item) error,
) tea.Cmd {
	return tracksLoader{run: run, playlist: true}.load
}

// loadItems returns the load of the tracks of what a key acts on, which runs outside the update
// loop, as the load of an album's tracks does.
//
// The load's outcome comes back as a [TracksMsg] for the source with key in generation gen, so
// the load sets the source's status.
//
// Parameters:
//   - run: turns the load into a command that runs outside the update loop.
//
// Returns:
//   - func: the load. Its items loads the tracks as queue items, and act hands them to the
//     controller.
func loadItems(run ask.Run) func(
	key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
	act func(ctx context.Context, items []queue.Item) error,
) tea.Cmd {
	return tracksLoader{run: run, playlist: false}.load
}

// load loads the tracks with items and hands them to act, outside the update loop.
//
// Parameters:
//   - key: the key of the source the tracks come from.
//   - gen: the generation the key was pressed in.
//   - items: loads the tracks as queue items.
//   - act: hands the items to the controller.
//
// Returns:
//   - tea.Cmd: the command, which delivers a [TracksMsg].
func (l tracksLoader) load(
	key string, gen uint64, items func(ctx context.Context) ([]queue.Item, error),
	act func(ctx context.Context, items []queue.Item) error,
) tea.Cmd {
	return l.run(func(ctx context.Context) tea.Msg {
		loaded, err := items(ctx)
		if err != nil {
			return TracksMsg{LoadErr: err, PlayErr: nil, Key: key, Gen: gen, Playlist: l.playlist}
		}

		return TracksMsg{LoadErr: nil, PlayErr: act(ctx, loaded), Key: key, Gen: gen, Playlist: l.playlist}
	})
}
