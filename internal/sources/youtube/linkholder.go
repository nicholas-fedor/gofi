// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// linker reads what a pasted link names, as [Source.Link] does.
type linker interface {
	// Link returns the tracks a link names and the index of the one to play first.
	Link(ctx context.Context, raw string) ([]media.Track, int, error)
}

// LinkHolder holds the YouTube source that reads the links remote commands name: the first one
// startup registered, or else the first one added while gofi runs. It is safe for concurrent
// use, since the socket's commands read it while an add fills it.
type LinkHolder struct {
	// src reads the links, or is nil while no YouTube source plays.
	src linker
	// mu guards src.
	mu sync.Mutex
}

// errNoLinks is the failure to play links while no YouTube source is on.
var errNoLinks = errors.New("no source plays links: turn YouTube on with gofi source add youtube")

// NewLinkHolder returns a holder of no source yet.
//
// Returns:
//   - *LinkHolder: the holder.
func NewLinkHolder() *LinkHolder {
	return &LinkHolder{src: nil, mu: sync.Mutex{}}
}

// Links returns the queue items the links remote commands name, from the YouTube source the
// holder holds.
//
// Parameters:
//   - ctx: bounds the runs of yt-dlp.
//   - links: the links, in order.
//
// Returns:
//   - []playback.Item: the items, in order.
//   - int: the index of the one to play first, the start the first link names.
//   - error: errNoLinks while no YouTube source is on, or the first link's failure.
func (h *LinkHolder) Links(ctx context.Context, links []string) ([]playback.Item, int, error) {
	paste := h.current()
	if paste == nil {
		return nil, 0, errNoLinks
	}

	var (
		items []playback.Item
		start int
	)

	for i, raw := range links {
		// The source's error names the link's host alone, so it never repeats a signed URL the
		// user pasted.
		tracks, at, err := paste.Link(ctx, raw)
		if err != nil {
			return nil, 0, fmt.Errorf("link %d: %w", i+1, err)
		}

		if i == 0 {
			start = at
		}

		for j := range tracks {
			items = append(items, playback.ItemOf(tracks[j]))
		}
	}

	return items, start, nil
}

// Offer makes src read the links while no source does, and leaves the source that already
// does.
//
// Parameters:
//   - src: the YouTube source, or nil, which changes nothing.
func (h *LinkHolder) Offer(src *Source) {
	if src == nil {
		return
	}

	h.hold(src)
}

// current returns the source that reads the links.
//
// Returns:
//   - linker: the source, or nil while none plays, or for a nil holder.
//
//nolint:ireturn // The holder hands back the source it holds.
func (h *LinkHolder) current() linker {
	if h == nil {
		return nil
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	return h.src
}

// hold makes src read the links while no source does.
//
// Parameters:
//   - src: the source that reads links.
func (h *LinkHolder) hold(src linker) {
	if h == nil || src == nil {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.src == nil {
		h.src = src
	}
}
