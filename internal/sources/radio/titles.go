// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package radio

import (
	"context"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/sources"
)

// TitleSetter shows what a station says is on air, as the playback controller does.
type TitleSetter interface {
	// SetStreamTitle shows title for the stream ref of source.
	SetStreamTitle(ctx context.Context, source, ref, title string) error
}

// Titles passes station titles from stream readers to whoever shows them. Set never blocks, so
// readers on read-ahead goroutines can call it. Next waits for the latest title, so a slow
// receiver only misses titles that were already out of date.
type Titles struct {
	// signal wakes Next. It holds at most one wake-up.
	signal chan struct{}
	// ref is the station whose title is waiting.
	ref string
	// title is the waiting title.
	title string
	// mu guards ref and title.
	mu sync.Mutex
}

// NewTitles returns an empty title box.
//
// Returns:
//   - *Titles: the box.
func NewTitles() *Titles {
	return &Titles{signal: make(chan struct{}, 1), ref: "", title: "", mu: sync.Mutex{}}
}

// Forward hands each title to ctrl until ctx ends or ctrl takes no more titles, as a stopped
// controller does once the run is ending.
//
// Parameters:
//   - ctx: cancellation for the forwarding.
//   - ctrl: shows the titles, such as the playback controller.
func (t *Titles) Forward(ctx context.Context, ctrl TitleSetter) {
	for {
		ref, title, ok := t.Next(ctx)
		if !ok {
			return
		}

		err := ctrl.SetStreamTitle(ctx, sources.RadioKey, ref, title)
		if err != nil {
			return
		}
	}
}

// Next waits for the latest title.
//
// Parameters:
//   - ctx: ends the wait.
//
// Returns:
//   - string: the station's reference.
//   - string: the title.
//   - bool: false when ctx ended first.
//
//nolint:nonamedreturns // Same-type returns need names.
func (t *Titles) Next(ctx context.Context) (ref, title string, ok bool) {
	select {
	case <-ctx.Done():
		return "", "", false
	case <-t.signal:
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	return t.ref, t.title, true
}

// Set records a station's title and wakes Next, without blocking.
//
// Parameters:
//   - ref: the station's reference.
//   - title: the title.
func (t *Titles) Set(ref, title string) {
	t.mu.Lock()

	t.ref, t.title = ref, title
	t.mu.Unlock()

	select {
	case t.signal <- struct{}{}:
	default:
		// A wake-up is already waiting, and Next will read this title.
	}
}
