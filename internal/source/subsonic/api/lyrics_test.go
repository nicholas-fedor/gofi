// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"math"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
)

// TestLyrics covers a song's structured lyrics through getLyricsBySongId:
//   - a synced set with its offset beside a set that is not synced.
//   - a song without lyrics.
//   - a song the server does not have.
//   - an answer without the list.
func TestLyrics(t *testing.T) {
	t.Parallel()

	// tests lists what the server answers for song s1 and what Lyrics makes of it.
	tests := []struct {
		// wantErr is the error Lyrics returns, or nil.
		wantErr error
		// name names the case.
		name string
		// body is the server's answer.
		body string
		// want is the sets Lyrics returns.
		want []StructuredLyrics
	}{
		{
			name: "sets",
			body: `{"subsonic-response":{"status":"ok","lyricsList":{"structuredLyrics":[
				{"lang":"eng","offset":-100,"synced":true,"line":[{"start":0,"value":"It's bugging me"},
				 {"start":2000,"value":"Grating me"}]},
				{"lang":"und","synced":false,"line":[{"value":"It's bugging me"}]}]}}}`,
			want: []StructuredLyrics{
				{
					Line:   []LyricLine{{Value: "It's bugging me", Start: 0}, {Value: "Grating me", Start: 2000}},
					Offset: -100, Synced: true,
				},
				{Line: []LyricLine{{Value: "It's bugging me", Start: 0}}, Offset: 0, Synced: false},
			},
		},
		{name: "none", body: `{"subsonic-response":{"status":"ok","lyricsList":{}}}`, want: nil},
		{
			name:    "unknown song",
			body:    `{"subsonic-response":{"status":"failed","error":{"code":70,"message":"not found"}}}`,
			wantErr: ErrNotFound,
		},
		{name: "no list", body: `{"subsonic-response":{"status":"ok"}}`, wantErr: errBadResponse},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/rest/getLyricsBySongId", r.URL.Path)
				assert.Equal(t, "s1", r.URL.Query().Get("id"))
				subsonictest.WriteJSON(w, tt.body)
			})

			sets, err := newClient(t, server, subsonictest.ServerPassword).Lyrics(t.Context(), "s1")
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, sets)
		})
	}
}

// TestPlainLyrics covers the lyrics getLyrics finds by artist and title, as plain text. An answer
// without lyrics, or with an empty lyrics element, has none, and a failure passes on.
func TestPlainLyrics(t *testing.T) {
	t.Parallel()

	// tests lists what the server answers and what PlainLyrics makes of it.
	tests := []struct {
		// wantErr is the error PlainLyrics returns, or nil.
		wantErr error
		// name names the case.
		name string
		// body is the server's answer.
		body string
		// want is the text PlainLyrics returns.
		want string
	}{
		{
			name: "found",
			body: `{"subsonic-response":{"status":"ok","lyrics":{"artist":"Metallica","title":"Blitzkrieg",
				"value":"Let us have peace\nLet us have life"}}}`,
			want: "Let us have peace\nLet us have life",
		},
		{name: "empty", body: `{"subsonic-response":{"status":"ok","lyrics":{}}}`, want: ""},
		{name: "missing", body: `{"subsonic-response":{"status":"ok"}}`, want: ""},
		{
			name:    "failure",
			body:    `{"subsonic-response":{"status":"failed","error":{"code":0,"message":"broken"}}}`,
			wantErr: &APIError{Message: "broken", Code: 0},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := subsonictest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				assert.Equal(t, "/rest/getLyrics", r.URL.Path)
				assert.Equal(t, "Metallica", r.URL.Query().Get("artist"))
				assert.Equal(t, "Blitzkrieg", r.URL.Query().Get("title"))
				subsonictest.WriteJSON(w, tt.body)
			})

			text, err := newClient(t, server, subsonictest.ServerPassword).PlainLyrics(t.Context(), "Metallica", "Blitzkrieg")
			if tt.wantErr != nil {
				var apiErr *APIError

				require.ErrorAs(t, err, &apiErr)
				assert.Equal(t, tt.wantErr, apiErr)
			} else {
				require.NoError(t, err)
			}

			assert.Equal(t, tt.want, text)
		})
	}
}

// TestLyricTimes covers turning milliseconds into times. A line's start is 0 when it is negative or
// too long for a duration, and a set's offset may go either way.
func TestLyricTimes(t *testing.T) {
	t.Parallel()

	assert.Equal(t, 1500*time.Millisecond, LyricLine{Value: "", Start: 1500}.At())
	assert.Zero(t, LyricLine{Value: "", Start: -10}.At())
	assert.Zero(t, LyricLine{Value: "", Start: math.MaxInt64}.At())

	assert.Equal(t, -100*time.Millisecond, (&StructuredLyrics{Line: nil, Offset: -100, Synced: true}).Shift())
	assert.Equal(t, 250*time.Millisecond, (&StructuredLyrics{Line: nil, Offset: 250, Synced: true}).Shift())
}
