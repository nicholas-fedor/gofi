// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package tui

import "sync"

// linkHolder holds the YouTube source that reads the links remote commands name: the first one
// startup registered, or else the first one the add flow adds while gofi runs. It is safe for
// concurrent use, since the socket's commands read it while the add flow fills it.
type linkHolder struct {
	// src reads the links, or is nil while no YouTube source plays.
	src linker
	// mu guards src.
	mu sync.Mutex
}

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
