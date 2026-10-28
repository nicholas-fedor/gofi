// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// PathResolver turns the file paths clients name into queue items.
type PathResolver interface {
	// Items returns an item for each path, in order.
	Items(ctx context.Context, paths []string) ([]playback.Item, error)
}

// StationResolver turns the radio station a client names into its queue item.
type StationResolver interface {
	// Station returns the item for the radio station with name.
	Station(ctx context.Context, name string) (playback.Item, error)
}

// LinkResolver reads what the links clients name hold, as the source registry does.
type LinkResolver interface {
	// Links returns the tracks the links name, such as a YouTube video or the videos of a
	// playlist, in order, and the index of the one to play first.
	Links(ctx context.Context, links []string) ([]media.Track, int, error)
}

// Resolver turns what clients name into queue items.
type Resolver interface {
	PathResolver
	StationResolver
	LinkResolver
}

// Resolvers is the [Resolver] of an instance whose paths, stations and links each have their
// own resolver.
type Resolvers struct {
	PathResolver
	StationResolver
	LinkResolver
}

// The resolvers together turn what clients name into queue items.
var _ Resolver = Resolvers{PathResolver: nil, StationResolver: nil, LinkResolver: nil}
