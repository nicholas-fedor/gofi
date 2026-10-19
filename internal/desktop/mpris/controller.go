// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package mpris

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// ArtFinder returns the file that holds the cover of an album, such as the art cache's Path,
// once the cover is kept on disk. It never fetches anything, so it may be called on every
// snapshot.
//
// Parameters:
//   - source: the key of the album's source, such as "local" or "navidrome:3".
//   - album: the album's ref in its source.
//
// Returns:
//   - string: the cover's path.
//   - bool: whether a file holds the cover now.
type ArtFinder func(source, album string) (string, bool)

// App is gofi serve as the media controls raise and quit it.
type App interface {
	// Raise opens the TUI.
	Raise(ctx context.Context) error
	// Quit stops gofi serve.
	Quit()
}

// Controller is the part of the playback controller the media controls watch and drive.
type Controller interface {
	Player
	Subscriber
}

// Subscriber streams playback snapshots.
type Subscriber interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
}

// Player is the transport part of the playback controller.
type Player interface {
	// Toggle pauses when playing and resumes otherwise.
	Toggle(ctx context.Context) error
	// Pause pauses output.
	Pause(ctx context.Context) error
	// Resume resumes output, or starts the current entry when stopped.
	Resume(ctx context.Context) error
	// Stop stops output and keeps the queue.
	Stop(ctx context.Context) error
	// Next plays the following entry.
	Next(ctx context.Context) error
	// Prev restarts the current entry or plays the preceding one.
	Prev(ctx context.Context) error
	// Seek moves the current entry to pos.
	Seek(ctx context.Context, pos time.Duration) error
	// SetVolume sets the output gain from 0 to 1.
	SetVolume(ctx context.Context, volume float64) error
	// SetRepeat sets the repeat mode.
	SetRepeat(ctx context.Context, mode playback.Repeat) error
	// SetShuffle turns shuffle mode on or off.
	SetShuffle(ctx context.Context, on bool) error
}
