// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// Seeker is a source whose items open partway through, such as a media server's songs. Those
// stream forward only, so they seek by opening again at the new position.
type Seeker interface {
	// OpenAt returns ref's stream from offset, or from a point before it the stream allows.
	// [media.Stream.Start] says where the stream starts. It fails with an error wrapping
	// [media.ErrNotSeekable] when the item cannot open partway through. The caller closes the
	// stream.
	OpenAt(ctx context.Context, ref string, offset time.Duration) (*media.Stream, error)
}

// Seekable is a source whose items open from their start and partway through, as every library
// server's songs do.
type Seekable interface {
	Source
	Seeker
}
