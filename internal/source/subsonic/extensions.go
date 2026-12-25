// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/nicholas-fedor/gofi/internal/cause"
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
	// known reports whether names is what the server answered.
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
// server that lacks the method to list them, or refuses it to the user, supports none.
//
// Parameters:
//   - ctx: bounds the call.
//   - name: the extension's name, such as transcodeOffset.
//
// Returns:
//   - bool: whether it does.
//   - error: the call failure. A server that lacks or refuses the method is no failure. Only
//     Subsonic's own answer is recorded. After any other, the next use asks again.
func (e *extensions) has(ctx context.Context, name string) (bool, error) {
	e.mu.Lock()

	known, names := e.known, e.names
	e.mu.Unlock()

	if !known {
		listed, err := e.client.Extensions(ctx)

		_, answered := errors.AsType[*api.APIError](err)
		kind := cause.Of(err)

		switch {
		case err == nil:
			names = listed
		case answered && (kind == cause.NotFound || kind == cause.Forbidden):
			// The server has no extensions this user can use.
		case kind == cause.NotFound:
			// A proxy may send this answer while the server is down.
			return false, nil
		default:
			return false, err
		}

		e.mu.Lock()

		e.known, e.names = true, names
		e.mu.Unlock()
	}

	return slices.Contains(names, name), nil
}
