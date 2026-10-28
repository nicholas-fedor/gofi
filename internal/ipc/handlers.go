// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"
	"encoding/json"
	"maps"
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
