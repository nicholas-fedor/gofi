// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package api

import (
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
)

// TestLyrics covers reading an item's lyrics. Synced lines come in ticks with an offset, and lines
// that are not synced have no start. An item without lyrics gives a 404.
func TestLyrics(t *testing.T) {
	t.Parallel()

	// tests lists what the server answers for the item and what Lyrics makes of it.
	tests := []struct {
		// wantErr is the error Lyrics returns, or nil.
		wantErr error
		// name names the case.
		name string
		// item is the item asked for.
		item string
		// body is the server's answer.
		body string
		// want is what Lyrics returns.
		want Lyrics
	}{
		{
			name: "synced", item: "item-1",
			body: `{"Metadata":{"IsSynced":true,"Offset":2500000},
				"Lyrics":[{"Text":"Sweet dreams","Start":10000000},{"Text":"","Start":40000000,"Cues":null}]}`,
			want: Lyrics{
				Metadata: LyricMetadata{Offset: new(int64(2500000)), IsSynced: new(true)},
				Lyrics:   []LyricLine{{Start: new(int64(10000000)), Text: "Sweet dreams"}, {Start: new(int64(40000000)), Text: ""}},
			},
		},
		{
			name: "plain", item: "item-1", body: `{"Metadata":{"IsSynced":false},"Lyrics":[{"Text":"Sweet dreams"}]}`,
			want: Lyrics{
				Metadata: LyricMetadata{Offset: nil, IsSynced: new(false)},
				Lyrics:   []LyricLine{{Start: nil, Text: "Sweet dreams"}},
			},
		},
		{name: "none", item: "missing", wantErr: ErrNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			server := jellyfintest.NewServer(t, func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/Audio/item-1/Lyrics" {
					http.NotFound(w, r)

					return
				}

				writeJSON(w, tt.body)
			})

			lyrics, err := newClient(t, server, jellyfintest.ServerToken).Lyrics(t.Context(), tt.item)
			require.ErrorIs(t, err, tt.wantErr)
			assert.Equal(t, tt.want, lyrics)
		})
	}
}

// TestLyricTimes covers turning ticks into times. It takes a line's start, a line without one, and
// the offset with or without a value. A start is never before the item starts.
func TestLyricTimes(t *testing.T) {
	t.Parallel()

	at, timed := LyricLine{Start: new(int64(15000000)), Text: ""}.At()
	assert.Equal(t, 1500*time.Millisecond, at)
	assert.True(t, timed)

	at, timed = LyricLine{Start: new(int64(-10)), Text: ""}.At()
	assert.Zero(t, at)
	assert.True(t, timed)

	at, timed = LyricLine{Start: nil, Text: ""}.At()
	assert.Zero(t, at)
	assert.False(t, timed)

	assert.Equal(t, -250*time.Millisecond, LyricMetadata{Offset: new(int64(-2500000)), IsSynced: nil}.Shift())
	assert.Zero(t, LyricMetadata{Offset: nil, IsSynced: nil}.Shift())
}
