// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"

	"github.com/nicholas-fedor/gofi/internal/catalog"
)

// Linker reads what a link the user names holds, such as a YouTube video or the videos of a
// playlist.
type Linker interface {
	// Link returns the tracks a link names, in order, and the index of the one to play first.
	//
	// Parameters:
	//   - ctx: bounds the reads.
	//   - raw: the link, as the user gave it.
	//
	// Returns:
	//   - []catalog.Track: the tracks.
	//   - int: the index of the track to play first.
	//   - error: the failure to read the link, which never repeats a signed URL.
	Link(ctx context.Context, raw string) ([]catalog.Track, int, error)
}

// ErrNoLinks is returned for links while no listed source reads them.
var ErrNoLinks = errors.New("no source plays links: turn YouTube on with gofi source add youtube")
