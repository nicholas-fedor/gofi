// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"cmp"
	"context"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// AlbumTracks returns an album's tracks in the server's order, which is by disc and then by
// track. Each track's Ref is its rating key, and tracks without a file are left out. Each
// track's AlbumRef is album, also for a track the server lists without its album's rating key.
// The listing carries no streams, so the tracks' own metadata is looked up in one more call.
// That call gives each track its bit depth, sample rate and gain data.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - album: the album's rating key.
//
// Returns:
//   - []catalog.Track: the playable tracks.
//   - error: [pms.ErrBadKey] for a ref that is not a rating key, [pms.ErrNotFound] for an
//     album the server does not have, or the call failure.
func (s *server) AlbumTracks(ctx context.Context, album string) ([]catalog.Track, error) {
	tracks, err := s.children(ctx, album)
	if err != nil {
		return nil, err
	}

	err = s.fillStreams(ctx, tracks)
	if err != nil {
		return nil, err
	}

	listed := catalog.Playable(tracks, s.track)

	for i := range listed {
		listed[i].AlbumRef = cmp.Or(listed[i].AlbumRef, album)
	}

	return listed, nil
}

// Search finds the artists, albums and tracks that match query across every library, through
// one hubs search. The tracks it returns without their files are looked up together in one
// more call, and tracks still without a file are left out.
//
// The hubs search finds every kind in the one call, so a search of one kind sends the same
// call, and its caller keeps the one kind.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - query: the words to match. A blank query sends no request.
//   - _: the kind of match asked for, which the hubs search cannot narrow.
//   - limit: the most artists, albums and tracks to return. Below 1 sends no request.
//
// Returns:
//   - catalog.Results: the matches, in the server's order.
//   - error: the call failure.
func (s *server) Search(ctx context.Context, query string, _ catalog.Kind, limit int) (catalog.Results, error) {
	if strings.TrimSpace(query) == "" || limit < 1 {
		return catalog.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, nil
	}

	hubs, err := WithRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Hub, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.Search(callCtx, query, limit)
	})
	if err != nil {
		return catalog.Results{}, err
	}

	found := map[string][]pms.Metadata{}

	for i := range hubs {
		found[hubs[i].Type] = append(found[hubs[i].Type], hubs[i].Metadata...)
	}

	tracks := catalog.Window(found[pms.ItemTrack], 0, limit)

	err = s.fillFiles(ctx, tracks)
	if err != nil {
		return catalog.Results{}, err
	}

	return catalog.Results{
		Artists:   catalog.Convert(catalog.Window(found[pms.ItemArtist], 0, limit), s.artist),
		Albums:    catalog.Convert(catalog.Window(found[pms.ItemAlbum], 0, limit), s.album),
		Tracks:    catalog.Playable(tracks, s.track),
		Playlists: nil,
	}, nil
}

// album turns an album into a listed album.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - catalog.Album: the album, whose Ref is its rating key.
func (s *server) album(album *pms.Metadata) catalog.Album {
	return catalog.Album{
		Source: s.key, Ref: string(album.RatingKey), Title: album.Title, Artist: album.ParentTitle,
		Genre: album.Genre(), Added: album.Added(), Year: album.Year, Tracks: album.LeafCount,
		Duration: album.Length(),
	}
}

// artist turns an artist into a listed artist. Its album count is 0, because Plex counts an
// artist's tracks, not its albums.
//
// Parameters:
//   - artist: the artist.
//
// Returns:
//   - catalog.Artist: the artist, whose Ref is its rating key.
func (s *server) artist(artist *pms.Metadata) catalog.Artist {
	return catalog.Artist{Source: s.key, Ref: string(artist.RatingKey), Name: artist.Title, Albums: 0}
}

// children returns an item's children: an artist's albums or an album's tracks. It renews the
// token once when the server refuses it.
//
// Parameters:
//   - ctx: bounds the call, within the API timeout.
//   - key: the item's rating key.
//
// Returns:
//   - []pms.Metadata: the children.
//   - error: [pms.ErrBadKey], [pms.ErrNotFound], or the call failure.
func (s *server) children(ctx context.Context, key string) ([]pms.Metadata, error) {
	children, err := WithRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Metadata, error) {
		callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
		defer cancel()

		return server.Children(callCtx, key)
	})
	if err != nil {
		return nil, err
	}

	return children, nil
}

// track turns a track into a listed track.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - catalog.Track: the track, whose Ref is its rating key and whose AlbumRef is its album's
//     rating key.
//   - bool: whether the track can be played, which takes a file.
func (s *server) track(track *pms.Metadata) (catalog.Track, bool) {
	part, ok := track.File()

	return catalog.Track{
		Source: s.key, Ref: string(track.RatingKey), Title: track.Title, Artist: track.Artist(),
		Album: track.ParentTitle, AlbumRef: string(track.ParentRatingKey), Genre: track.Genre(),
		Format: plexFormat(track), Gain: plexGain(track), Year: track.ReleaseYear(), Disc: track.ParentIndex,
		Number: track.Index, Duration: track.Length(),
	}, ok && part.Key != "" && track.RatingKey != ""
}

// plexGain returns the gain data of a track's first file, from the server's loudness analysis
// on its audio stream. It holds the track and album peaks and the track and album gains in dB
// to -18 LUFS, the ReplayGain reference. The server lists streams for a track's own metadata
// and not in listings. So a track has gain data once its own metadata filled in its files, as
// album tracks and search results do.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - audio.Gain: the gain data, with every value missing for a track without an analyzed
//     audio stream.
func plexGain(track *pms.Metadata) audio.Gain {
	part, ok := track.File()
	if !ok {
		return audio.Gain{}
	}

	stream := part.AudioStream()

	return audio.NewGain(stream.Gain.Get(), stream.Peak.Get(), stream.AlbumGain.Get(), stream.AlbumPeak.Get())
}

// plexFormat returns how a track's first file is encoded. The codec is the one its encoding
// names, or else its audio stream's or its container. The bit depth and sample rate are its
// audio stream's. The bitrate is the encoding's, or else its audio stream's. Listings carry the
// encoding's codec and bitrate but no streams. So the bit depth and sample rate are 0 for a
// track whose own metadata did not fill in its files, such as one of a page of every track.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - audio.Format: the format, or the zero format for a track without a file.
func plexFormat(track *pms.Metadata) audio.Format {
	file, ok := track.FileMedia()
	if !ok {
		return audio.Format{Codec: "", BitDepth: 0, SampleRate: 0, Bitrate: 0}
	}

	part := file.Part[0]
	stream := part.AudioStream()

	return audio.Format{
		Codec:    strings.ToUpper(cmp.Or(file.AudioCodec, stream.Codec, part.Container)),
		BitDepth: stream.BitDepth, SampleRate: stream.SamplingRate,
		Bitrate: max(cmp.Or(file.Bitrate, stream.Bitrate), 0),
	}
}
