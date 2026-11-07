// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package detail

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/nicholas-fedor/gofi/internal/media"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/ui/tui/designtest"
	widget "github.com/nicholas-fedor/gofi/internal/ui/tui/widget/detail"
)

// TestDetailText covers the meta row and the footer for albums whose source reports some, all or
// none of the year, the track count and the length.
func TestDetailText(t *testing.T) {
	t.Parallel()

	// short is a track shorter than a minute, whose length rounds up to one minute.
	short := media.Track{
		Source: source.LocalKey, Ref: "single/1", Title: "Intro", Artist: "", Album: "", Year: 0, Duration: 45 * time.Second,
	}

	// tests lists each album, its tracks once loaded, and the text it shows.
	tests := []struct {
		name   string
		album  media.Album
		tracks []media.Track
		meta   string
		footer string
		loaded bool
	}{
		{"board", designtest.DetailAlbum(), designtest.DetailTracks(), "1998  ·  Trip hop  ·  11 tracks  ·  63 min", "11 tracks · 63:23", true},
		{"unknown while loading", media.Album{Source: source.LocalKey, Ref: "x", Title: "X"}, nil, "", "", false},
		{
			"summed once loaded",
			media.Album{Source: source.LocalKey, Ref: "x", Title: "X", Year: 12},
			[]media.Track{short},
			"1 track  ·  1 min", "1 track · 0:45", true,
		},
		{
			"empty album",
			media.Album{Source: source.LocalKey, Ref: "x", Title: "X", Year: 2001},
			nil,
			"2001  ·  0 tracks", "0 tracks", true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			list := widget.List{Tracks: tt.tracks, Loaded: tt.loaded}

			assert.Equal(t, tt.meta, detailMeta(&tt.album, &list))
			assert.Equal(t, tt.footer, detailFooter(&tt.album, &list))
		})
	}
}
