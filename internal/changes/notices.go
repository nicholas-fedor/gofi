// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package changes

import (
	"context"
	"sync"
)

// Notice is a notification for the terminal to show.
type Notice struct {
	// Title is the title line.
	Title string
	// Body is the text under the title, or "".
	Body string
}

// Notices hands notifications to the terminals that show a TUI now. A notice matters only at the
// moment it is sent. With no terminal attached, Notices drops it.
//
// Notices is safe for concurrent use.
type Notices struct {
	// subs are the subscriptions, each buffering the latest notice it has not taken.
	subs map[chan Notice]struct{}
	// mu guards subs and the sends to them.
	mu sync.Mutex
}

// NewNotices returns notices with no subscription.
//
// Returns:
//   - *Notices: the notices.
func NewNotices() *Notices {
	return &Notices{subs: map[chan Notice]struct{}{}, mu: sync.Mutex{}}
}

// Send hands a notice to each subscription without waiting for any. A subscription that has not
// taken the last one gets this one in its place.
//
// Parameters:
//   - title: the title line.
//   - body: the text under the title, or "".
func (n *Notices) Send(title, body string) {
	n.mu.Lock()
	defer n.mu.Unlock()

	for sub := range n.subs {
		select {
		case <-sub:
		default:
		}

		sub <- Notice{Title: title, Body: body}
	}
}

// Subscribe follows the notices sent from now on until the context ends. A program subscribes as it
// starts on its terminal.
//
// Parameters:
//   - ctx: the lifetime of the subscription.
//
// Returns:
//   - <-chan Notice: the notices, which is never closed.
func (n *Notices) Subscribe(ctx context.Context) <-chan Notice {
	sub := make(chan Notice, 1)

	n.mu.Lock()

	n.subs[sub] = struct{}{}
	n.mu.Unlock()

	context.AfterFunc(ctx, func() {
		n.mu.Lock()
		defer n.mu.Unlock()

		delete(n.subs, sub)
	})

	return sub
}
