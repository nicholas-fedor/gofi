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
// readers on read-ahead goroutines can call it. Each station keeps its latest title until Next
// takes it, so a slow receiver only misses titles that were already out of date, and a station
// opened ahead of time for gapless playback cannot push out the title of the one on air.
type Titles struct {
	// signal wakes Next. It holds at most one wake-up.
	signal chan struct{}
	// pending holds each station's latest title that Next has not taken, by its reference.
	pending map[string]string
	// order lists the stations with a title in pending, the longest waiting first.
	order []string
	// mu guards pending and order.
	mu sync.Mutex
}

// NewTitles returns an empty title box.
//
// Returns:
//   - *Titles: the box.
func NewTitles() *Titles {
	return &Titles{signal: make(chan struct{}, 1), pending: map[string]string{}, order: nil, mu: sync.Mutex{}}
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

// Next waits for a station's latest title, taking the station that has waited longest first.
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
	for {
		ref, title, ok = t.take()
		if ok {
			return ref, title, true
		}

		select {
		case <-ctx.Done():
			return "", "", false
		case <-t.signal:
		}
	}
}

// Set records a station's title and wakes Next, without blocking.
//
// Parameters:
//   - ref: the station's reference.
//   - title: the title.
func (t *Titles) Set(ref, title string) {
	t.mu.Lock()

	if _, waiting := t.pending[ref]; !waiting {
		t.order = append(t.order, ref)
	}

	t.pending[ref] = title
	t.mu.Unlock()

	select {
	case t.signal <- struct{}{}:
	default:
		// A wake-up is already waiting, and Next will take this title.
	}
}

// take takes the title of the station that has waited longest.
//
// Returns:
//   - string: the station's reference.
//   - string: the title.
//   - bool: false when no title waits.
//
//nolint:nonamedreturns // Same-type returns need names.
func (t *Titles) take() (ref, title string, ok bool) {
	t.mu.Lock()
	defer t.mu.Unlock()

	if len(t.order) == 0 {
		return "", "", false
	}

	ref, t.order = t.order[0], t.order[1:]
	title = t.pending[ref]
	delete(t.pending, ref)

	return ref, title, true
}
