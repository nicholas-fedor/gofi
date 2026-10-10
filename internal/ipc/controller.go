// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// Controller is the part of the playback controller the server drives.
type Controller interface {
	Player
	Queuer
	Subscriber
}

// Subscriber streams playback snapshots.
type Subscriber interface {
	// Subscribe delivers the latest snapshot until ctx is canceled, then closes the channel.
	Subscribe(ctx context.Context) (<-chan playback.State, error)
}

// Player is the transport part of the playback controller.
type Player interface {
	Toggle(ctx context.Context) error
	Pause(ctx context.Context) error
	Resume(ctx context.Context) error
	Stop(ctx context.Context) error
	Next(ctx context.Context) error
	Prev(ctx context.Context) error
	Seek(ctx context.Context, pos time.Duration) error
	SetVolume(ctx context.Context, volume float64) error
	SetRepeat(ctx context.Context, mode playback.Repeat) error
	SetShuffle(ctx context.Context, on bool) error
}

// Queuer is the queue part of the playback controller.
type Queuer interface {
	Editor
	State(ctx context.Context) (playback.State, error)
	Play(ctx context.Context, items []playback.Item, start int) error
	Add(ctx context.Context, items []playback.Item) error
	Remove(ctx context.Context, id uint64) error
	Jump(ctx context.Context, id uint64) error
}

// Resolver turns what clients name into queue items.
type Resolver interface {
	// Items returns an item for each path, in order.
	Items(ctx context.Context, paths []string) ([]playback.Item, error)
	// Station returns the item for the radio station with name.
	Station(ctx context.Context, name string) (playback.Item, error)
	// Links returns the items the links name, such as a YouTube video or the videos of a
	// playlist, in order, and the index of the one to play first.
	Links(ctx context.Context, links []string) ([]playback.Item, int, error)
}
