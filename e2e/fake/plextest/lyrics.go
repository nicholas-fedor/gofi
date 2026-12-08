// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plextest

import (
	"net/http"
	"strconv"
	"strings"
)

// The lyrics of the generated tracks. The first track of each album has a lyrics stream of LRC
// text, whose ID is the track's rating key, and the second has none.
const (
	// lyricsCodec is the codec of every lyrics stream, which is also its file extension.
	lyricsCodec = "lrc"
	// streamLyrics is the stream type of lyrics.
	streamLyrics = 4
	// lyricsTrack is the number on its album of each track with lyrics.
	lyricsTrack = 1
	// streamsPath starts the path of a stream.
	streamsPath = "/library/streams/"
)

// LyricsLRC returns the LRC text of every track's lyrics stream: an artist tag and three lines
// sung 1, 2.5 and 4 seconds in.
//
// Returns:
//   - string: the text.
func LyricsLRC() string {
	return "[ar:Massive Attack]\n[00:01.00]Love, love is a verb\n[00:02.50]Love is a doing word\n[00:04.00]Teardrop\n"
}

// withLyrics returns a copy of a track's encodings with a lyrics stream on the first file of a
// track with lyrics, as the server lists an item's own metadata.
//
// Parameters:
//   - media: the encodings, with their audio streams.
//   - ratingKey: the track's rating key, which is the lyrics stream's ID.
//   - number: the track's number on its album.
//
// Returns:
//   - []fakeMedia: the copy, or media itself for a track without lyrics or files.
func withLyrics(media []fakeMedia, ratingKey string, number int) []fakeMedia {
	id, err := strconv.Atoi(ratingKey)
	if number != lyricsTrack || err != nil || len(media) == 0 || len(media[0].Part) == 0 {
		return media
	}

	lyrical := append([]fakeMedia(nil), media...)
	parts := append([]fakePart(nil), lyrical[0].Part...)

	parts[0].Stream = append(append([]fakeStream(nil), parts[0].Stream...), fakeStream{
		Codec: lyricsCodec, Gain: "", AlbumGain: "", Peak: "", AlbumPeak: "", StreamType: streamLyrics, BitDepth: 0,
		SamplingRate: 0, ID: id,
	})
	lyrical[0].Part = parts

	return lyrical
}

// serveStream answers a lyrics stream, /library/streams/<id>.lrc, with [LyricsLRC] as plain text.
// It answers 404 for any other stream or extension. The caller holds mu.
//
// Parameters:
//   - resp: the response.
//   - req: the request.
func (f *Fake) serveStream(resp http.ResponseWriter, req *http.Request) {
	key, ok := strings.CutSuffix(strings.TrimPrefix(req.URL.Path, streamsPath), "."+lyricsCodec)
	match, known := f.library.items[key]

	if !ok || !known || match.item.Type != "track" || match.item.Index != lyricsTrack {
		http.NotFound(resp, req)

		return
	}

	resp.Header().Set("Content-Type", "text/plain; charset=utf-8")
	reply(resp, LyricsLRC())
}
