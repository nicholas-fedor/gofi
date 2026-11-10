// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// TestServerLookupMedia covers:
//   - Looking items up in batches of at most the bound, one request per batch.
//   - An item the server does not have left out.
//   - A batch below 1 sending one key a request.
//   - No keys sending no request.
//
// The token travels in the headers, since the fake refuses one in the URL.
func TestServerLookupMedia(t *testing.T) {
	t.Parallel()

	server, count, _ := countedServer(t, [2]int{2, 0})
	ctx := t.Context()

	media, err := server.lookupMedia(ctx, []string{"330", "331", "399", "332", "333"}, 2)
	require.NoError(t, err)
	assert.Len(t, media, 4, "the item the server lacks is left out")
	assert.Equal(t, "/library/parts/332/1/file.flac", media["332"][0].Part[0].Key)

	for _, path := range []string{"/library/metadata/330,331", "/library/metadata/399,332", "/library/metadata/333"} {
		assert.Equal(t, 1, count.calls(path), path)
	}

	media, err = server.lookupMedia(ctx, []string{"320", "330"}, 0)
	require.NoError(t, err)
	assert.Len(t, media, 1, "an album has no file")
	assert.Equal(t, 1, count.calls("/library/metadata/320"))
	assert.Equal(t, 1, count.calls("/library/metadata/330"), "a batch below 1 sends one key a request")

	before := count.total()

	media, err = server.lookupMedia(ctx, nil, plexBatch)
	require.NoError(t, err)
	assert.Empty(t, media)
	assert.Equal(t, before, count.total(), "no keys send no request")
}

// TestServerFillStreams covers each track taking the files of its own metadata, matched by rating
// key rather than by place. So the track the server lacks between two it has keeps the files it
// was listed with. The one after it gets its own gain data.
func TestServerFillStreams(t *testing.T) {
	t.Parallel()

	server, _, _ := countedServer(t, [2]int{2, 0})
	listed := []pms.Media{{Part: []pms.Part{{Key: "/library/parts/399/1/file.flac"}}}}
	tracks := []pms.Metadata{
		{RatingKey: "330", Title: "Track 3-0-1"},
		{RatingKey: "399", Title: "Gone", Media: listed},
		{RatingKey: "331", Title: "Track 3-0-2"},
		{RatingKey: "", Title: "No key"},
	}

	require.NoError(t, server.fillStreams(t.Context(), tracks))

	assert.Equal(t, plexAnalyzed, plexGain(&tracks[0]))
	assert.Equal(t, listed, tracks[1].Media, "a track the server lacks keeps its listed files")
	assert.Equal(t, plexAnalyzedSecond, plexGain(&tracks[2]), "each track gets its own streams")
	assert.Equal(t, plexStreamed, plexFormat(&tracks[2]))
	assert.Empty(t, tracks[3].Media)
}
