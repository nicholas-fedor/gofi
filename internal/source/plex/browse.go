// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package plex

import (
	"cmp"
	"context"
	"math/rand/v2"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/source/plex/pms"
)

// Albums returns one page of the albums of every music library, in the order query.Sort
// names, one of [AlbumSorts]. Each library's albums come in that order. The libraries come in
// the server's order, and every page walks them afresh. The albums are in order within each
// library but not across the libraries. When query.Artist is set, the page lists that artist's
// albums. One call returns them whole and in the server's own order, so gofi sorts them itself.
// Otherwise a genre or a decade keeps the listing to its albums, in the same order. A random
// listing is one sample drawn from every library. Each library gives up to a page of random
// albums, and a page of them is kept after they are shuffled together.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the page, whose Artist is an artist's rating key, or "" for every album. Its Genre
//     is a genre as the server's genre listing names it.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many the libraries hold together, how
//     many the artist has, or how many a random sample holds.
//   - error: [catalog.ErrBadAlbumQuery] or [catalog.ErrUnsupportedSort] before any call,
//     an error for an artist that is not a rating key, [pms.ErrNotFound] for an artist
//     the server does not have, or the call failure.
func (s *server) Albums(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	err := catalog.CheckAlbumQuery(query)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	switch {
	case catalog.PastSample(query):
		return catalog.AfterSample(), nil
	case query.Artist != "":
		return s.artistAlbums(ctx, query)
	case query.Sort == catalog.SortRandom:
		return s.sample(ctx, query)
	default:
		listed, walkErr := s.walk(ctx, "albums", listerOf((*pms.MediaServer).Albums, query), catalog.ListQuery{
			Offset: query.Offset, Limit: query.Limit,
		})
		if walkErr != nil {
			return catalog.Page[catalog.Album]{}, walkErr
		}

		return catalog.Page[catalog.Album]{Items: catalog.Convert(listed.Items, s.album), Total: listed.Total}, nil
	}
}

// AlbumTracks returns an album's tracks in the server's order, which is by disc and then by
// track. Each track's Ref is its rating key, and tracks without a file are left out. Each
// track's AlbumRef is album, also for a track the server lists without its album's rating key.
// The listing has no streams. The tracks' own metadata is looked up in one more call, which
// gives each track its bit depth, sample rate and gain data.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - album: the album's rating key.
//
// Returns:
//   - []catalog.Track: the playable tracks.
//   - error: an error for a ref that is not a rating key, [pms.ErrNotFound] for an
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

// Search finds the artists, albums and tracks that match query in every music library, through a
// hubs search of each library, one after another. A server may leave its music out of a search
// across its libraries. The matches of each kind keep the libraries' order, up to limit. The tracks found
// without their files are looked up together in one more call, and tracks still without a file
// are left out.
//
// A hubs search finds every kind in the one call and takes no kind to narrow it. A search of
// artists or of albums sends the hubs searches alone and finds no tracks, and its caller keeps the
// one kind. A search of playlists sends no request, since gofi shows no Plex playlists among the
// matches.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - query: the words to match. A blank query sends no request.
//   - kind: the kind of match asked for, or [catalog.KindAll] for every kind.
//   - limit: the most artists, albums and tracks to return. Below 1 sends no request.
//
// Returns:
//   - catalog.Results: the matches, in the server's order.
//   - error: the call failure.
func (s *server) Search(ctx context.Context, query string, kind catalog.Kind, limit int) (catalog.Results, error) {
	if strings.TrimSpace(query) == "" || limit < 1 || kind == catalog.KindPlaylists {
		return catalog.Results{Artists: nil, Albums: nil, Tracks: nil, Playlists: nil}, nil
	}

	found, err := s.searchSections(ctx, query, limit)
	if err != nil {
		return catalog.Results{}, err
	}

	results := catalog.Results{
		Artists:   catalog.Convert(catalog.PageItems(found[pms.ItemArtist], 0, limit), s.artist),
		Albums:    catalog.Convert(catalog.PageItems(found[pms.ItemAlbum], 0, limit), s.album),
		Tracks:    nil,
		Playlists: nil,
	}

	if kind == catalog.KindArtists || kind == catalog.KindAlbums {
		return results, nil
	}

	tracks := catalog.PageItems(found[pms.ItemTrack], 0, limit)

	err = s.fillFiles(ctx, tracks)
	if err != nil {
		return catalog.Results{}, err
	}

	results.Tracks = catalog.Playable(tracks, s.track)

	return results, nil
}

// searchSections sends a hubs search to each music library and gathers the matches by type.
//
// Parameters:
//   - ctx: bounds the calls, each within the API timeout.
//   - query: the words to match.
//   - limit: the most matches of each type each library returns.
//
// Returns:
//   - map[string][]pms.Metadata: the matches by type, in the libraries' order.
//   - error: the first call failure.
func (s *server) searchSections(ctx context.Context, query string, limit int) (map[string][]pms.Metadata, error) {
	sections, err := s.musicSections(ctx)
	if err != nil {
		return nil, err
	}

	found := map[string][]pms.Metadata{}

	for i := range sections {
		hubs, searchErr := withRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Hub, error) {
			callCtx, cancel := context.WithTimeout(ctx, httpx.APITimeout)
			defer cancel()

			return server.Search(callCtx, sections[i].Key, query, limit)
		})
		if searchErr != nil {
			return nil, searchErr
		}

		for j := range hubs {
			found[hubs[j].Type] = append(found[hubs[j].Type], hubs[j].Metadata...)
		}
	}

	return found, nil
}

// artistAlbums returns one page of an artist's albums from the whole list one call returns.
// gofi sorts them in query.Sort's order.
//
// Parameters:
//   - ctx: bounds the call.
//   - query: the page, already checked, whose Artist is the artist's rating key.
//
// Returns:
//   - catalog.Page[catalog.Album]: the albums, and how many the artist has, or how many a
//     random sample holds.
//   - error: an error for a ref that is not a rating key, [pms.ErrNotFound], or the call failure.
func (s *server) artistAlbums(
	ctx context.Context, query catalog.AlbumQuery,
) (catalog.Page[catalog.Album], error) {
	albums, err := s.children(ctx, query.Artist)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	return catalog.SortedPage(catalog.Convert(albums, s.played), query, s.articles())
}

// played turns an album into a listed album with its play count, for the orders gofi applies
// itself.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - catalog.PlayedAlbum: the album, whose Ref is its rating key.
func (s *server) played(album *pms.Metadata) catalog.PlayedAlbum {
	return catalog.PlayedAlbum{Album: s.album(album), Plays: album.ViewCount}
}

// sample returns a random sample of the albums of every music library, or of a genre's or a
// decade's albums. It asks each library for up to query.Limit random albums. It shuffles them
// together and keeps query.Limit of them, so a sample can hold albums of every library rather
// than only of the first. A small library's albums make up more of a sample than their share of
// every album.
//
// Parameters:
//   - ctx: bounds the calls, each within its own timeout.
//   - query: the listing, already checked, whose order is random.
//
// Returns:
//   - catalog.Page[catalog.Album]: the sample, whose total is its size.
//   - error: the call failure.
func (s *server) sample(ctx context.Context, query catalog.AlbumQuery) (catalog.Page[catalog.Album], error) {
	sections, err := s.musicSections(ctx)
	if err != nil {
		return catalog.Page[catalog.Album]{}, err
	}

	var drawn []pms.Metadata

	for _, section := range sections {
		list := listerOf((*pms.MediaServer).Albums, query)

		listed, listErr := s.sectionPage(ctx, "albums", list, section.Key, catalog.ListQuery{
			Offset: 0, Limit: query.Limit,
		})
		if listErr != nil {
			return catalog.Page[catalog.Album]{}, listErr
		}

		drawn = append(drawn, listed.Items...)
	}

	rand.Shuffle(len(drawn), func(i, j int) { drawn[i], drawn[j] = drawn[j], drawn[i] })

	return catalog.Sample(catalog.Convert(catalog.PageItems(drawn, 0, query.Limit), s.album)), nil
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
		Source: s.key, Ref: string(album.RatingKey), Title: album.Title, SortTitle: album.TitleSort,
		Artist:    album.ParentTitle,
		ArtistRef: string(album.ParentRatingKey), Genre: album.Genre(), Added: album.Added(), Year: album.Year,
		Tracks: album.LeafCount, Duration: album.Length(),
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
//   - error: an error for a ref that is not a rating key, [pms.ErrNotFound], or the call failure.
func (s *server) children(ctx context.Context, key string) ([]pms.Metadata, error) {
	children, err := withRefresh(ctx, s, func(server *pms.MediaServer) ([]pms.Metadata, error) {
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
		ArtistRef: string(track.GrandparentRatingKey), Album: track.ParentTitle,
		AlbumRef: string(track.ParentRatingKey), Genre: track.Genre(),
		Format: plexFormat(track), Gain: plexGain(track), Year: track.ReleaseYear(), Disc: track.ParentIndex,
		Number: track.Index, Duration: track.Length(),
	}, ok && part.Key != "" && track.RatingKey != ""
}

// plexGain returns the gain data of a track's first file, from the server's loudness analysis
// on its audio stream. It holds the track and album peaks and the track and album gains in dB
// to -18 LUFS, the ReplayGain reference. The server lists streams for a track's own metadata
// and not in listings. A track has gain data once its own metadata filled in its files, as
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
// audio stream's. The bitrate is the encoding's, or else its audio stream's. Listings have the
// encoding's codec and bitrate but no streams. The bit depth and sample rate are 0 for a track
// whose own metadata did not fill in its files, such as one of a page of every track.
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
