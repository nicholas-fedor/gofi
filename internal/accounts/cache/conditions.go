// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package cache

import (
	"context"
	"slices"
	"sync"
)

// condition reports whether an answer made under it may still be given.
type condition func() bool

// recorder collects the conditions of the answer that one call to a source makes. It is safe for concurrent
// use, since a source may make several requests at once.
type recorder struct {
	// conditions has what was collected.
	conditions []condition
	// mu guards conditions.
	mu sync.Mutex
}

// recorderKey is the context key of a call's recorder.
type recorderKey struct{}

// While ties the answer that a source makes to a condition. The cache [Wrap] puts in front of the source gives
// the answer again only while the condition is true. [Kept.Load] and [Kept.Renew] tie the answer to the
// freshness of their value themselves.
//
// Parameters:
//   - ctx: the context of the call to the source.
//   - holds: reports whether the condition is true. It must be quick and must not call the source.
func While(ctx context.Context, holds func() bool) {
	call, ok := ctx.Value(recorderKey{}).(*recorder)
	if !ok {
		return
	}

	call.mu.Lock()
	defer call.mu.Unlock()

	call.conditions = append(call.conditions, holds)
}

// recording returns the context to call a source with, which collects the conditions of its answer.
//
// Parameters:
//   - ctx: the context of the caller.
//
// Returns:
//   - [context.Context]: the context.
func recording(ctx context.Context) context.Context {
	return context.WithValue(ctx, recorderKey{}, &recorder{conditions: nil, mu: sync.Mutex{}})
}

// recorded returns the conditions of a call's answer.
//
// Parameters:
//   - ctx: the context the call was made with. The call has ended.
//
// Returns:
//   - []condition: the conditions, or nil for an answer without any.
func recorded(ctx context.Context) []condition {
	call, ok := ctx.Value(recorderKey{}).(*recorder)
	if !ok {
		return nil
	}

	call.mu.Lock()
	defer call.mu.Unlock()

	return slices.Clone(call.conditions)
}
