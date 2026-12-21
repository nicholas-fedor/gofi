// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"net/http"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/source/subsonic/api"
)

// TestExtensionsHas covers the record of a server's extensions.
//
// An OpenSubsonic server's list answers each name, and a server that refuses the call supports
// none. Either answer is kept, so the server is asked once. A failed call is not kept, and the next
// use makes the call again.
func TestExtensionsHas(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// status and body are the server's answer to the listing.
		status int
		body   string
		// wantLyrics is whether the record says the server has the songLyrics extension.
		wantLyrics bool
		// wantErr reports whether each use fails.
		wantErr bool
		// wantCalls is how many listings two uses send.
		wantCalls int32
	}{
		{
			name: "listed", status: http.StatusOK, wantLyrics: true, wantCalls: 1,
			body: `{"subsonic-response":{"status":"ok","openSubsonicExtensions":[{"name":"songLyrics","versions":[1]}]}}`,
		},
		{
			name: "refused", status: http.StatusOK, wantCalls: 1,
			body: `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"Unknown method"}}}`,
		},
		{name: "failed", status: http.StatusBadGateway, body: "down", wantErr: true, wantCalls: 2},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			var calls atomic.Int32

			server := subsonictest.NewServer(t, func(resp http.ResponseWriter, req *http.Request) {
				assert.Equal(t, "/rest/getOpenSubsonicExtensions", req.URL.Path)
				calls.Add(1)
				resp.WriteHeader(tt.status)
				subsonictest.WriteJSON(resp, tt.body)
			})

			auth, err := api.TokenAuth(subsonictest.ServerUser, secrets.New(subsonictest.ServerPassword))
			require.NoError(t, err)

			client, err := api.New(server.URL+"/", auth, httpx.NewClient())
			require.NoError(t, err)

			record := newExtensions(client)

			for range 2 {
				has, err := record.has(t.Context(), songLyrics)
				assert.Equal(t, tt.wantErr, err != nil, "%+v", err)
				assert.Equal(t, tt.wantLyrics, has)
			}

			assert.Equal(t, tt.wantCalls, calls.Load())

			hasOther, _ := record.has(t.Context(), transcodeOffset)
			assert.False(t, hasOther, "the record answers only the names listed")
		})
	}
}
