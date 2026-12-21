// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// extensions records the OpenSubsonic extensions a server supports, once it is asked.
type extensions struct {
	// client calls the server.
	client *api.Client
	// names lists the extensions, once known.
	names []string
	// mu guards names and known.
	mu sync.Mutex
	// known reports whether the server was asked.
	known bool
}

// newExtensions returns the record of the extensions of client's server, which asks the server on
// first use.
//
// Parameters:
//   - client: the server's client.
//
// Returns:
//   - *extensions: the record.
func newExtensions(client *api.Client) *extensions {
	return &extensions{client: client, names: nil, mu: sync.Mutex{}, known: false}
}

// has reports whether the server supports an OpenSubsonic extension, asking it on first use. A
// server without the OpenSubsonic extensions supports none.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the extension's name, such as transcodeOffset.
//
// Returns:
//   - bool: whether it does.
//   - error: the call failure. A server that has no extensions to list is no failure. A failed call
//     records nothing, and the next use makes the call again.
func (e *extensions) has(ctx context.Context, name string) (bool, error) {
	e.mu.Lock()

	known, names := e.known, e.names
	e.mu.Unlock()

	if !known {
		listed, err := e.client.Extensions(ctx)

		var apiErr *api.APIError

		switch {
		case errors.As(err, &apiErr):
			// A server that is not OpenSubsonic has no extensions.
		case err != nil:
			return false, err
		default:
			names = listed
		}

		e.mu.Lock()

		e.known, e.names = true, names
		e.mu.Unlock()
	}

	return slices.Contains(names, name), nil
}
