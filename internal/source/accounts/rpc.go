// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package accounts

import (
	"context"

	"github.com/nicholas-fedor/gofi/internal/ipc"
)

// Picker puts the sources in search of every source or leaves them out, as gofi source search
// asks: the running gofi's [SearchPicker], or [Remote] through its socket. Nothing it takes or
// returns holds a credential.
type Picker interface {
	// SetInSearch records whether a search of every source asks the source called name. The name
	// local in any case means the music folders. It returns what gofi calls the source.
	SetInSearch(ctx context.Context, name string, on bool) (string, error)
}

// Remote puts the sources of the running gofi in search over its socket. Its failure is the
// running gofi's or the connection's. The running gofi answers the caller's mistake with an
// [*ipc.Error] that is [ipc.CodeInvalidParams].
type Remote struct {
	// Client is the connection to the running gofi.
	Client *ipc.Client
}

// searchParams puts a source in search or leaves it out.
type searchParams struct {
	// Name is the source's name, or local for the music folders.
	Name string `json:"name"`
	// On puts the source in search.
	On bool `json:"on"`
}

// nameResult names the source a call changed.
type nameResult struct {
	// Name is the name the running gofi gives it.
	Name string `json:"name"`
}

// searchMethod puts a source in search or leaves it out.
var searchMethod = ipc.Method[searchParams, nameResult]{Name: "source.search"}

// The running gofi's picker and its socket both put the sources in search.
var (
	_ Picker = (*SearchPicker)(nil)
	_ Picker = Remote{Client: nil}
)

// ServeSearch registers the source method of the running gofi, which puts its sources in search
// through picker.
//
// Parameters:
//   - reg: the server.
//   - picker: the running gofi's search picker.
func ServeSearch(reg ipc.Registrar, picker Picker) {
	ipc.Register(reg, searchMethod, func(ctx context.Context, params searchParams) (nameResult, error) {
		name, err := picker.SetInSearch(ctx, params.Name, params.On)
		if err != nil {
			return nameResult{}, ipc.Fail("set source in search", err)
		}

		return nameResult{Name: name}, nil
	})
}

// SetInSearch puts a source of the running gofi in search or leaves it out. Nothing reaches a
// server or the secrets store.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the source's name, or local in any case for the music folders.
//   - on: whether the source is in search.
//
// Returns:
//   - string: what the running gofi calls the source, such as local.
//   - error: the call failure, or a [ipc.CodeInvalidParams] error for a name no source has.
func (r Remote) SetInSearch(ctx context.Context, name string, on bool) (string, error) {
	result, err := ipc.Call(ctx, r.Client, searchMethod, searchParams{Name: name, On: on})
	if err != nil {
		return "", err //nolint:wrapcheck // The running gofi says what failed.
	}

	return result.Name, nil
}
