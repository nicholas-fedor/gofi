// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import (
	"context"
	"fmt"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/ipc"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// linkHolder holds the YouTube source that reads the links remote commands name: the first one
// startup registered, or else the first one the add flow adds while gofi runs. It is safe for
// concurrent use, since the socket's commands read it while the add flow fills it.
type linkHolder struct {
	// src reads the links, or is nil while no YouTube source plays.
	src linker
	// mu guards src.
	mu sync.Mutex
}

// The holder resolves the links remote commands name.
var _ ipc.LinkResolver = (*linkHolder)(nil)

// newLinkHolder returns a holder of src.
//
// Parameters:
//   - src: the source that reads the links, or nil for none yet.
//
// Returns:
//   - *linkHolder: the holder.
func newLinkHolder(src linker) *linkHolder {
	return &linkHolder{src: src, mu: sync.Mutex{}}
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
func (h *linkHolder) Links(ctx context.Context, links []string) ([]playback.Item, int, error) {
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
			items = append(items, tracks[j].Item())
		}
	}

	return items, start, nil
}

// current returns the source that reads the links.
//
// Returns:
//   - linker: the source, or nil while none plays, or for a nil holder.
//
//nolint:ireturn // The holder hands back the source it holds.
func (h *linkHolder) current() linker {
	if h == nil {
		return nil
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	return h.src
}

// offer makes src read the links while no source does, and leaves the source that already
// does.
//
// Parameters:
//   - src: the YouTube source.
func (h *linkHolder) offer(src linker) {
	if h == nil || src == nil {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	if h.src == nil {
		h.src = src
	}
}
