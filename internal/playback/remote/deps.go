// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package remote

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/playback"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
)

// Controller is the part of the playback controller the methods drive.
type Controller interface {
	Player
	Queuer
	playback.Subscriber
}

// Player is the transport part of the playback controller.
type Player interface {
	// Toggle pauses or resumes.
	Toggle(ctx context.Context) error
	// Pause pauses.
	Pause(ctx context.Context) error
	// Resume resumes, or starts the queue when stopped.
	Resume(ctx context.Context) error
	// Stop stops and keeps the queue.
	Stop(ctx context.Context) error
	// Next skips to the next entry.
	Next(ctx context.Context) error
	// Prev restarts the entry or goes back one.
	Prev(ctx context.Context) error
	// Seek moves the position of the current entry.
	Seek(ctx context.Context, pos time.Duration) error
	// SetVolume sets the gain from 0 to 1.
	SetVolume(ctx context.Context, volume float64) error
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode queue.Repeat) error
	// SetShuffle turns shuffle on or off.
	SetShuffle(ctx context.Context, on bool) error
}

// Queuer is the queue part of the playback controller.
type Queuer interface {
	Editor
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

// PathResolver turns the file paths clients name into queue items.
type PathResolver interface {
	// Items returns an item for each path, in order.
	Items(ctx context.Context, paths []string) ([]queue.Item, error)
}

// StationResolver turns the radio station a client names into its queue item.
type StationResolver interface {
	// Station returns the item for the radio station with name.
	Station(ctx context.Context, name string) (queue.Item, error)
}

// LinkResolver reads what the links clients name hold, as the source registry does.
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
	// Paths turns file paths into queue items.
	Paths PathResolver
	// Stations turns a station's name into its queue item.
	Stations StationResolver
	// Links reads what links name.
	Links LinkResolver
}

// The playback controller is what the methods drive, the queue edits of [Editor] included.
var _ Controller = (*playback.Controller)(nil)
