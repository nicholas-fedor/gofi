// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package subsonic

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source"
)

// threeGroups is a getArtists answer with three index groups in the server's order. The Beatles
// sorts under B because the server ignores the leading article, so it comes before Björk and
// the raw names are out of order. The # group comes last, although +44 sorts first by raw name.
// The answer holds fields gofi does not read, and one artist without an album count.
const threeGroups = `{"subsonic-response":{"status":"ok","version":"1.16.1","type":"navidrome",
	"openSubsonic":true,"artists":{"ignoredArticles":"The El La Los Las Le Les","index":[
		{"name":"A","artist":[
			{"id":"ar3","name":"Air","coverArt":"ar-ar3","albumCount":4,"artistImageUrl":"https://x/a.jpg"}
		]},
		{"name":"B","artist":[
			{"id":"ar1","name":"The Beatles","albumCount":13,"starred":"2024-01-01T00:00:00Z"},
			{"id":"ar2","name":"Björk","albumCount":10}
		]},
		{"name":"#","artist":[
			{"id":"ar9","name":"+44"}
		]}
	]}}}`

// TestArtists covers getArtists being asked without a music folder. The index groups are joined
// in the server's order rather than sorted again. It also covers indexes that hold no artists.
func TestArtists(t *testing.T) {
	t.Parallel()

	air := Artist{ID: "ar3", Name: "Air", AlbumCount: 4}
	beatles := Artist{ID: "ar1", Name: "The Beatles", AlbumCount: 13}
	bjork := Artist{ID: "ar2", Name: "Björk", AlbumCount: 10}
	plus44 := Artist{ID: "ar9", Name: "+44", AlbumCount: 0}

	// tests lists what the server answers and what Artists makes of it.
	tests := []struct {
		// name names the case.
		name string
		// body is the server's answer.
		body string
		// want is the list Artists returns.
		want []Artist
	}{
		{
			name: "groups joined in the server's order", body: threeGroups,
			want: []Artist{air, beatles, bjork, plus44},
		},
		{
			name: "one group",
			body: `{"subsonic-response":{"status":"ok","artists":{"index":[
				{"name":"B","artist":[{"id":"ar1","name":"The Beatles","albumCount":13},
				{"id":"ar2","name":"Björk","albumCount":10}]}]}}}`,
			want: []Artist{beatles, bjork},
		},
		{
			name: "empty index",
			body: `{"subsonic-response":{"status":"ok","artists":{"ignoredArticles":"The","index":[]}}}`,
			want: nil,
		},
		{
			name: "no index at all",
			body: `{"subsonic-response":{"status":"ok","artists":{"ignoredArticles":"The"}}}`,
			want: nil,
		},
		{
			name: "groups without artists",
			body: `{"subsonic-response":{"status":"ok","artists":{"index":[{"name":"A"},{"name":"B","artist":[]}]}}}`,
			want: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := fakeServer(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/rest/getArtists", r.URL.Path)
				assert.NotContains(t, r.URL.Query(), "musicFolderId")
				writeJSON(w, tt.body)
			})

			got, err := newClient(t, server, testPassword).Artists(t.Context())
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// TestArtistsLargeIndex covers a library of 12,000 artists across 24 groups arriving through a
// single request, every artist kept in the server's order.
func TestArtistsLargeIndex(t *testing.T) {
	t.Parallel()

	const (
		// groups is how many index letters the library spans.
		groups = 24
		// perGroup is how many artists each letter holds.
		perGroup = 500
	)

	var body strings.Builder

	body.WriteString(`{"subsonic-response":{"status":"ok","artists":{"index":[`)

	want := make([]Artist, 0, groups*perGroup)

	for group := range groups {
		if group > 0 {
			body.WriteString(",")
		}

		fmt.Fprintf(&body, `{"name":"%c","artist":[`, 'A'+group)

		for item := range perGroup {
			artist := Artist{
				ID:         fmt.Sprintf("ar%05d", len(want)),
				Name:       fmt.Sprintf("%c Artist %03d", 'A'+group, item),
				AlbumCount: item % 7,
			}

			if item > 0 {
				body.WriteString(",")
			}

			fmt.Fprintf(&body, `{"id":%q,"name":%q,"albumCount":%d}`, artist.ID, artist.Name, artist.AlbumCount)

			want = append(want, artist)
		}

		body.WriteString("]}")
	}

	body.WriteString("]}}}")

	var requests atomic.Int32

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		writeJSON(w, body.String())
	})

	got, err := newClient(t, server, testPassword).Artists(t.Context())
	require.NoError(t, err)
	assert.Len(t, got, 12_000)
	assert.Equal(t, want, got)
	assert.Equal(t, int32(1), requests.Load(), "the whole index takes one request")
}

// TestArtistsErrors covers Artists passing on the Subsonic error envelope, a refused login, an
// HTTP failure and a body that is not Subsonic JSON. It also covers Artists refusing an answer
// without the artist index. No artists come back beside the error.
func TestArtistsErrors(t *testing.T) {
	t.Parallel()

	// tests lists the failures a server can answer with and the error Artists returns.
	tests := []struct {
		// wantErr is the error Artists returns.
		wantErr error
		// name names the case.
		name string
		// password is the password the client logs in with.
		password string
		// body is the server's answer.
		body string
		// status is the HTTP status the server answers with.
		status int
	}{
		{
			name: "server error", password: testPassword, status: http.StatusOK,
			body:    `{"subsonic-response":{"status":"failed","error":{"code":50,"message":"not authorized"}}}`,
			wantErr: source.ErrNotAllowed,
		},
		{
			name: "refused login", password: "wrong", status: http.StatusOK, body: "", wantErr: ErrBadCredentials,
		},
		{
			name: "HTTP failure", password: testPassword, status: http.StatusBadGateway, body: "down",
			wantErr: ErrBadResponse,
		},
		{
			name: "not Subsonic JSON", password: testPassword, status: http.StatusOK, body: "<html>",
			wantErr: ErrBadResponse,
		},
		{
			name: "no artist index", password: testPassword, status: http.StatusOK,
			body: `{"subsonic-response":{"status":"ok"}}`, wantErr: ErrBadResponse,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
				_, _ = w.Write([]byte(tt.body))
			})

			got, err := newClient(t, server, tt.password).Artists(t.Context())
			require.ErrorIs(t, err, tt.wantErr)
			assert.Nil(t, got)
		})
	}
}

// TestArtistsServerMessage covers a generic server error reaching the caller with the method,
// the server's code and its message.
func TestArtistsServerMessage(t *testing.T) {
	t.Parallel()

	server := fakeServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"database locked"}}}`)
	})

	_, err := newClient(t, server, testPassword).Artists(t.Context())

	var apiErr *APIError
	require.ErrorAs(t, err, &apiErr)
	assert.Equal(t, "getArtists: server error 0: database locked", err.Error())
}
