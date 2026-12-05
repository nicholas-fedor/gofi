// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"encoding/json"
	"io"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/secrets"
)

// report is one play report the fake server received.
type report struct {
	// body is the decoded JSON body, or nil for a request without one.
	body map[string]any
	// method and path name the call.
	method, path string
	// query is the raw query.
	query string
}

// reports returns a client of a fake server that records each play report and answers 204,
// or 404 for the item missing.
//
// Parameters:
//   - t: the test.
//
// Returns:
//   - *Client: the client, logged in with the test token.
//   - func() []report: the recorded reports, in order.
func reports(t *testing.T) (*Client, func() []report) {
	t.Helper()

	var (
		mu   sync.Mutex
		seen []report
	)

	server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
		raw, err := io.ReadAll(r.Body)
		assert.NoError(t, err)

		var body map[string]any
		if len(raw) > 0 {
			assert.NoError(t, json.Unmarshal(raw, &body))
		}

		mu.Lock()
		seen = append(seen, report{body: body, method: r.Method, path: r.URL.Path, query: r.URL.RawQuery})
		mu.Unlock()

		if r.URL.Path == "/UserPlayedItems/missing" || body["ItemId"] == "missing" {
			http.NotFound(w, r)

			return
		}

		w.WriteHeader(http.StatusNoContent)
	})

	client, err := New(server.URL, jellyfintest.ServerDevice, secrets.New(jellyfintest.ServerToken), httpx.NewClient())
	require.NoError(t, err)

	return client, func() []report {
		mu.Lock()
		defer mu.Unlock()

		return append([]report(nil), seen...)
	}
}

// TestReportProgressAndStopped covers the progress and stop reports. Each posts the item with
// its position in ticks, including a position of 0. Jellyfin needs the position so a stop
// counts no play. Neither posts a start report, which Jellyfin counts as a play at once. An item
// the server does not have is not found.
func TestReportProgressAndStopped(t *testing.T) {
	t.Parallel()

	client, seen := reports(t)

	require.NoError(t, client.ReportProgress(t.Context(), "item-1", 0))
	require.NoError(t, client.ReportStopped(t.Context(), "item-1", 90*time.Second))
	require.ErrorIs(t, client.ReportProgress(t.Context(), "missing", time.Second), ErrNotFound)

	got := seen()
	require.Len(t, got, 3)

	assert.Equal(t, http.MethodPost, got[0].method)
	assert.Equal(t, "/Sessions/Playing/Progress", got[0].path)
	assert.Equal(t, map[string]any{
		"ItemId": "item-1", "PositionTicks": float64(0), "IsPaused": false, "CanSeek": true,
		"PlayMethod": "DirectStream",
	}, got[0].body)

	assert.Equal(t, "/Sessions/Playing/Stopped", got[1].path)
	assert.InDelta(t, float64(900_000_000), got[1].body["PositionTicks"], 0, "90 s is 900 million ticks")

	for _, call := range got {
		assert.NotEqual(t, "/Sessions/Playing", call.path, "a start report counts a play at once")
	}
}

// TestMarkPlayed covers counting a play. It posts the user's item with when it was played in
// UTC. Jellyfin needs that time to add one to the play count. An item the server does not have
// is not found.
func TestMarkPlayed(t *testing.T) {
	t.Parallel()

	client, seen := reports(t)
	at := time.Date(2026, time.October, 10, 14, 30, 5, 0, time.FixedZone("EDT", -4*3600))

	require.NoError(t, client.MarkPlayed(t.Context(), jellyfintest.CatalogUserID, "item-1", at))
	require.ErrorIs(t, client.MarkPlayed(t.Context(), jellyfintest.CatalogUserID, "missing", at), ErrNotFound)

	got := seen()
	require.Len(t, got, 2)
	assert.Equal(t, http.MethodPost, got[0].method)
	assert.Equal(t, "/UserPlayedItems/item-1", got[0].path)
	assert.Equal(t, "datePlayed=2026-10-10T18%3A30%3A05Z&userId="+jellyfintest.CatalogUserID, got[0].query)
	assert.Nil(t, got[0].body)
}

// TestUserData covers reading the user's data of an item: its play count and the date it was last
// played, which Jellyfin sends as null for an item never played. An item the server does not have
// is not found.
func TestUserData(t *testing.T) {
	t.Parallel()

	// tests lists what the server answers for the item and what UserData makes of it.
	tests := []struct {
		// wantErr is the error UserData returns, or nil.
		wantErr error
		// wantLast is the last play LastPlayed reads from the answer.
		wantLast time.Time
		// name names the case.
		name string
		// item is the item asked for.
		item string
		// body is the server's answer.
		body string
		// want is the data UserData returns.
		want UserData
	}{
		{
			name: "played", item: "item-1",
			body:     `{"PlayCount":8,"LastPlayedDate":"2026-10-10T12:00:00.0000000Z","Played":true,"Key":"item-1"}`,
			want:     UserData{LastPlayedDate: "2026-10-10T12:00:00.0000000Z", PlayCount: 8},
			wantLast: time.Date(2026, time.October, 10, 12, 0, 0, 0, time.UTC),
		},
		{
			name: "never played", item: "item-1", body: `{"PlayCount":0,"LastPlayedDate":null,"Played":false}`,
			want: UserData{LastPlayedDate: "", PlayCount: 0},
		},
		{name: "missing", item: "missing", wantErr: ErrNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/UserItems/item-1/UserData" || r.URL.Query().Get("userId") != jellyfintest.CatalogUserID {
					http.NotFound(w, r)

					return
				}

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.body))
			})

			data, err := newClient(t, server, jellyfintest.ServerToken).UserData(
				t.Context(), jellyfintest.CatalogUserID, tt.item,
			)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, data)
			assert.True(t, tt.wantLast.Equal(data.LastPlayed()))
		})
	}
}
