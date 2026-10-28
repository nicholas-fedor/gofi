// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package ipc

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/source/accounts"
)

// SourcePicker puts the sources of the instance in search or leaves them out.
type SourcePicker interface {
	// SetInSearch records whether a search of every source asks the source called name, or the
	// music folders for local in any case, and returns what the instance calls it.
	SetInSearch(ctx context.Context, name string, on bool) (string, error)
}

// searchParams puts a source in search or leaves it out.
type searchParams struct {
	// Name is the source's name, or local for the music folders.
	Name string `json:"name"`
	// On puts the source in search.
	On bool `json:"on"`
}

// nameResult names what a call changed.
type nameResult struct {
	// Name is the name the instance gives it.
	Name string `json:"name"`
}

// The accounts' search picker puts the sources the commands name in search.
var _ SourcePicker = (*accounts.SearchPicker)(nil)

// SetInSearch puts a source of the instance in search or leaves it out. Nothing reaches a server
// or the secrets store.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the source's name, or local in any case for the music folders.
//   - on: whether the source is in search.
//
// Returns:
//   - string: what the instance calls the source, such as local.
//   - error: the call failure, a [CodeInvalidParams] error for a name no source has.
func (c *Client) SetInSearch(ctx context.Context, name string, on bool) (string, error) {
	var result nameResult

	err := c.call(ctx, methodSourceSearch, searchParams{Name: name, On: on}, &result)
	if err != nil {
		return "", err
	}

	return result.Name, nil
}

// sourceHandlers returns the handlers of the source methods.
//
// Returns:
//   - map[string]RawHandler: the handlers by method name.
func (s *Server) sourceHandlers() map[string]RawHandler {
	return map[string]RawHandler{
		methodSourceSearch: withResult(s.sourceSearch),
	}
}

// sourceSearch puts a source in search or leaves it out.
//
// Parameters:
//   - ctx: cancellation for the write.
//   - params: the source's name and whether it is in search.
//
// Returns:
//   - nameResult: what the instance calls the source.
//   - error: the lookup or write failure.
func (s *Server) sourceSearch(ctx context.Context, params searchParams) (nameResult, error) {
	name, err := s.keeper.SetInSearch(ctx, params.Name, params.On)
	if err != nil {
		return nameResult{}, keepError("set source in search", err)
	}

	return nameResult{Name: name}, nil
}
