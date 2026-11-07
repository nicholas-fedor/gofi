// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"context"
	"fmt"
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
)

// Login is what a Subsonic server that accepted a login reports.
type Login struct {
	// Software is what the server says about itself.
	Software Software
	// Albums is how many albums the server holds, or [TotalUnknown] when it does not
	// say.
	Albums int
}

// LogIn logs in to a Subsonic server and reads what it says about itself and how many
// albums it holds. It stores nothing, so the add flows can test a login before adding the
// server.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - rawURL: the server address.
//   - auth: the credentials, a salted token or an API key.
//   - client: the HTTP client.
//
// Returns:
//   - Login: what the server reports.
//   - error: [ErrBadURL], a login failure such as [ErrBadCredentials], or the
//     call failure.
func LogIn(ctx context.Context, rawURL string, auth Auth, client *http.Client) (Login, error) {
	server, err := New(rawURL, auth, client)
	if err != nil {
		return Login{}, err
	}

	pingCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
	defer cancel()

	about, err := server.Ping(pingCtx)
	if err != nil {
		return Login{}, fmt.Errorf("log in: %w", err)
	}

	// A server that will not count its albums still accepted the login, so the count is only
	// left unknown.
	_, total, err := server.AlbumList(pingCtx, catalog.SortAdded, 0, 1)
	if err != nil {
		total = TotalUnknown
	}

	return Login{Software: about, Albums: total}, nil
}
