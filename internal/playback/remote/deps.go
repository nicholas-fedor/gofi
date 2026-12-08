// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/playback/sleep"
)

// Controller is the part of the playback controller the methods drive.
type Controller interface {
	playback.Transport
	Editor
	playback.Subscriber
	// State returns the playback state.
	State(ctx context.Context) (playback.State, error)
	// Play replaces the queue with items and plays the one at start.
	Play(ctx context.Context, items []queue.Item, start int) error
	// Add appends items to the queue.
	Add(ctx context.Context, items []queue.Item) error
	// Remove deletes a queue entry.
	Remove(ctx context.Context, id uint64) error
	// Jump plays a queue entry.
	Jump(ctx context.Context, id uint64) error
	// SetSleep sets the sleep timer, or turns it off with the zero timer.
	SetSleep(ctx context.Context, timer sleep.Timer) error
}

// Editor rearranges the queue in place and leaves the current entry as it is. The playback
// controller implements it for the methods, and [Remote] implements it for commands.
type Editor interface {
	// Move moves an entry by offset places in play order, up when offset is negative.
	Move(ctx context.Context, id uint64, offset int) error
	// Clear removes every entry except the current one.
	Clear(ctx context.Context) error
	// Reshuffle shuffles the entries up next once.
	Reshuffle(ctx context.Context) error
}

// FolderExpander turns the files and folders clients name into the files to queue, a folder
// into the audio files a scan of it would read.
type FolderExpander interface {
	// Expand returns the files, in the order named.
	Expand(ctx context.Context, paths []string) ([]string, error)
}

// PathResolver turns the paths of the files that clients name into the tracks that play them.
type PathResolver interface {
	// FileTracks returns a track for each path, in order.
	FileTracks(ctx context.Context, paths []string) ([]catalog.Track, error)
}

// StationResolver turns the radio station a client names into its queue item.
type StationResolver interface {
	// Station returns the item for the radio station with name.
	Station(ctx context.Context, name string) (queue.Item, error)
}

// LinkResolver reads the tracks behind the links that clients name, as the source registry does.
type LinkResolver interface {
	// Links returns the tracks the links name, such as a YouTube video or the videos of a
	// playlist, in order, and the index of the one to play first.
	Links(ctx context.Context, links []string) ([]catalog.Track, int, error)
}

// Deps is what the methods serve: the controller they drive and what turns the files, folders,
// stations and links clients name into queue items.
type Deps struct {
	// Ctrl is the controller.
	Ctrl Controller
	// Folders turns the files and folders clients name into the files to queue.
	Folders FolderExpander
	// Paths turns file paths into tracks.
	Paths PathResolver
	// Stations turns a station's name into its queue item.
	Stations StationResolver
	// Links reads what links name.
	Links LinkResolver
}

// The playback controller is what the methods drive, the queue edits of [Editor] included.
var _ Controller = (*playback.Controller)(nil)
