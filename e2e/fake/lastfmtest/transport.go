// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package lastfmtest

import (
	"net/http"

	"github.com/nicholas-fedor/gofi/internal/httpx/httpxtest"
)

// Client returns an HTTP client that hands each request straight to the fake, in memory. Tests
// in a synctest bubble use it, because time there stands still while a goroutine waits on a
// network connection.
//
// Returns:
//   - *[http.Client]: the client.
func (f *Fake) Client() *http.Client {
	return &http.Client{Transport: httpxtest.Transport{Handler: http.HandlerFunc(f.serve)}}
}
