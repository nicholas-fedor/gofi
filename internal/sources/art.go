// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"context"
	"errors"
	"io"
)

// ArtFetcher fetches the cover art of a source's albums. A source that has cover art
// implements it, and one that has none, such as internet radio, leaves it out.
//
// The album refs it takes are the opaque refs [Browser.Albums] returns. A source attaches its
// credentials only to the request it makes for the image, and never returns or keeps a URL that
// carries them.
//
//nolint:iface // ArtFetcher is a plug-in contract. Its implementers and consumers live in other packages.
type ArtFetcher interface {
	// Art returns the cover image of the album whose Ref is album, as the source stores it or
	// scaled down to about [ArtSize] pixels a side. The caller closes the image.
	//
	// Parameters:
	//   - ctx: bounds the requests and reads.
	//   - album: the Ref of the album.
	//
	// Returns:
	//   - [io.ReadCloser]: the encoded image, such as a JPEG or a PNG. A larger image than
	//     [ArtLimit] bytes is not a cover the art cache keeps.
	//   - string: the media type the source gives the image, such as image/jpeg, or "" when it
	//     gives none. The image's own bytes decide how it decodes.
	//   - error: [ErrNoArt] when the album has no cover art, or the failure to fetch it.
	Art(ctx context.Context, album string) (io.ReadCloser, string, error)
}

// Cover art limits that every [ArtFetcher] and the art cache share.
const (
	// ArtSize is the side in pixels a source asks its server to scale cover art to, and the
	// largest side the art cache keeps.
	ArtSize = 600
	// ArtLimit is the most bytes of one cover image a source downloads and the art cache reads.
	ArtLimit = 16 << 20
)

// ErrNoArt is returned by [ArtFetcher.Art] for an album that has no cover art, so callers can
// remember the answer. Every other failure, such as a timeout, is worth asking again.
var ErrNoArt = errors.New("no cover art")
