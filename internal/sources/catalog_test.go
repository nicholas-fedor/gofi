// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package sources

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/playback"
)

// TestTrackItem covers Item carrying a track's source key, ref, album ref and the display
// metadata the player shows, its format and track number among them, into the queue item
// unchanged, whatever form the refs take, with unknown metadata left at its zero value rather
// than filled in. A disc past the first is kept, and disc 1 is not, because only a later disc
// says the album has several.
func TestTrackItem(t *testing.T) {
	t.Parallel()

	// tests lists each track and the queue item it should give.
	tests := []struct {
		// name names the case.
		name string
		// track is the track Item is called on.
		track Track
		// want is the item Item should return.
		want playback.Item
	}{
		{
			name: "server track with full metadata",
			track: Track{
				Source: "navidrome:3", Ref: "tr-1", Title: "Blue in Green", Artist: "Miles Davis",
				Album: "Kind of Blue", AlbumRef: "al-7", Genre: "Jazz", Format: media.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100},
				Year: 1959, Disc: 1, Number: 3, Duration: 5*time.Minute + 37*time.Second,
			},
			want: playback.Item{
				Source: "navidrome:3", Ref: "tr-1", Title: "Blue in Green", Artist: "Miles Davis",
				Album: "Kind of Blue", AlbumRef: "al-7", Format: media.Format{Codec: "FLAC", BitDepth: 16, SampleRate: 44100},
				Year: 1959, Number: 3, Duration: 5*time.Minute + 37*time.Second,
			},
		},
		{
			name: "track on a later disc",
			track: Track{
				Source: "jellyfin:2", Ref: "it-9", Title: "Teardrop", Album: "Mezzanine", Disc: 2, Number: 4,
				Duration: 5*time.Minute + 29*time.Second,
			},
			want: playback.Item{
				Source: "jellyfin:2", Ref: "it-9", Title: "Teardrop", Album: "Mezzanine", Disc: 2, Number: 4,
				Duration: 5*time.Minute + 29*time.Second,
			},
		},
		{
			name: "local file keeps its path as the ref",
			track: Track{
				Source: "local", Ref: "/music/Kind of Blue/01 So What.flac", Title: "So What",
				Artist: "Miles Davis", Album: "Kind of Blue", AlbumRef: "Miles Davis\x1fKind of Blue", Year: 0,
				Duration: 9*time.Minute + 22*time.Second,
			},
			want: playback.Item{
				Source: "local", Ref: "/music/Kind of Blue/01 So What.flac", Title: "So What",
				Artist: "Miles Davis", Album: "Kind of Blue", AlbumRef: "Miles Davis\x1fKind of Blue", Year: 0,
				Duration: 9*time.Minute + 22*time.Second,
			},
		},
		{
			name: "unknown metadata stays empty",
			track: Track{
				Source: "plex:7", Ref: "/library/parts/42/1700000000/file.flac", Title: "", Artist: "",
				Album: "", Year: 0, Duration: 0,
			},
			want: playback.Item{
				Source: "plex:7", Ref: "/library/parts/42/1700000000/file.flac", Title: "", Artist: "",
				Album: "", Year: 0, Duration: 0,
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, tt.track.Item())
		})
	}
}
