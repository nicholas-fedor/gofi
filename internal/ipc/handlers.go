// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"

	"github.com/nicholas-fedor/gofi/internal/playback"
)

// handlers returns the handler of the settings, source and station methods.
//
// Returns:
//   - map[string]RawHandler: the handlers by method name.
func (s *Server) handlers() map[string]RawHandler {
	methods := map[string]RawHandler{}

	maps.Copy(methods, s.configHandlers())
	maps.Copy(methods, s.sourceHandlers())
	maps.Copy(methods, s.stationHandlers())

	return methods
}

// playItems replaces the queue with items, plays the one at start, and waits until the entry
// opens or nothing does, as the server's player plays.
//
// Parameters:
//   - ctx: cancellation for the call and the wait.
//   - items: the items to queue.
//   - start: the index of the item to play first.
//
// Returns:
//   - error: the controller failure, or the failures of the entries that would not open when
//     none did.
func (s *Server) playItems(ctx context.Context, items []playback.Item, start int) error {
	_, err := s.player.Play(ctx, items, start)

	return err //nolint:wrapcheck // The player says what failed.
}

// failed wraps a controller failure with what was being done.
//
// Parameters:
//   - action: what the call was doing.
//   - err: the failure, or nil.
//
// Returns:
//   - error: the wrapped failure, or nil.
func failed(action string, err error) error {
	if err == nil {
		return nil
	}

	return fmt.Errorf("%s: %w", action, err)
}

// withParams adapts a call that takes decoded params to a handler.
//
// Parameters:
//   - fn: the call.
//
// Returns:
//   - RawHandler: the handler, which rejects params that do not decode into P.
func withParams[P any](fn func(ctx context.Context, params P) error) RawHandler {
	return func(ctx context.Context, raw json.RawMessage) (any, error) {
		var params P

		err := json.Unmarshal(raw, &params)
		if err != nil {
			return nil, &Error{Message: "invalid params", Code: CodeInvalidParams}
		}

		return nil, fn(ctx, params)
	}
}
