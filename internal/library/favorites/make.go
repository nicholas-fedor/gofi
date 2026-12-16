// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package favorites

import (
	"cmp"
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/library/availability"
	"github.com/nicholas-fedor/gofi/internal/library/stations"
	"github.com/nicholas-fedor/gofi/internal/playback/queue"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// addressMark is what every address a ref could hold contains, as a scheme's end.
const addressMark = "://"

// Current returns the favorite of a queue item of a kind: the track itself, its album or its
// artist. A radio stream's item, whose ref is the stream's address, is its station, as a track or a
// station. The station is found by that address among the stations the user added.
//
// Parameters:
//   - ctx: bounds the station's lookup.
//   - item: the queue item, such as the current one.
//   - kind: what of it to mark.
//
// Returns:
//   - Favorite: the favorite.
//   - error: [stations.ErrNotAdded] for a station the user did not add, [ErrNoAlbum] or a
//     refusal for an item that cannot be a favorite of the kind, or the lookup failure.
func (l *Library) Current(ctx context.Context, item *queue.Item, kind Kind) (Favorite, error) {
	if item.Source != source.RadioKey {
		return fromItem(item, kind)
	}

	if kind != KindTrack && kind != KindStation {
		return Favorite{}, fmt.Errorf("%w: a radio stream has no %s", errNotKept, kind)
	}

	station, err := stations.FindURL(ctx, l.db, item.Ref)
	if err != nil {
		return Favorite{}, fmt.Errorf("find station: %w", err)
	}

	return FromStation(&station), nil
}

// station returns the favorite of the station the user added with a name.
//
// Parameters:
//   - ctx: bounds the lookup.
//   - name: the station's name.
//
// Returns:
//   - Favorite: the favorite.
//   - error: [stations.ErrNoStation], or the lookup failure.
func (l *Library) station(ctx context.Context, name string) (Favorite, error) {
	station, err := stations.Find(ctx, l.db, name)
	if err != nil {
		return Favorite{}, fmt.Errorf("find station: %w", err)
	}

	return FromStation(&station), nil
}

// fromItem returns the favorite of a queue item of a kind: the track itself, its album or its
// artist.
//
// An artist is kept by its ref in its source, as the source lists its artists, or by its name when
// the item does not know the ref.
//
// Parameters:
//   - item: the queue item.
//   - kind: [KindTrack], [KindAlbum] or [KindArtist].
//
// Returns:
//   - Favorite: the favorite.
//   - error: [ErrNoAlbum] or a refusal for an item that has no album or no artist. A refusal for
//     a radio stream, which is a station, for the album or artist of a podcast episode and for a
//     station kind. A refusal of any other kind.
func fromItem(item *queue.Item, kind Kind) (Favorite, error) {
	fav := Favorite{
		Added: time.Time{}, Source: item.Source, Ref: item.Ref, Title: item.Title,
		Artist: item.Artist, ArtistRef: item.ArtistRef, Album: item.Album, AlbumRef: item.AlbumRef, Year: item.Year,
		Duration: item.Duration, Kind: kind, Availability: availability.Available,
	}

	switch kind {
	case KindTrack:
	case KindAlbum:
		if item.AlbumRef == "" {
			return Favorite{}, ErrNoAlbum
		}

		fav.Ref, fav.Title, fav.Duration = item.AlbumRef, item.Album, 0
	case KindArtist:
		if item.Artist == "" {
			return Favorite{}, errNoArtist
		}

		fav.Ref, fav.Title, fav.Artist, fav.ArtistRef = cmp.Or(item.ArtistRef, item.Artist), item.Artist, "", ""
		fav.Album, fav.AlbumRef, fav.Year, fav.Duration = "", "", 0, 0
	case KindStation:
		return Favorite{}, fmt.Errorf("%w: only a radio stream is a station", errNotKept)
	case AnyKind:
		return Favorite{}, errBadKind
	default:
		return Favorite{}, errBadKind
	}

	err := check(&fav)
	if err != nil {
		return Favorite{}, err
	}

	return fav, nil
}

// FromAlbum returns the favorite of an album a source lists, with its length when the source
// gives it.
//
// Parameters:
//   - album: the album.
//
// Returns:
//   - Favorite: the favorite.
func FromAlbum(album *catalog.Album) Favorite {
	return Favorite{
		Added: time.Time{}, Source: album.Source, Ref: album.Ref, Title: album.Title,
		Artist: album.Artist, ArtistRef: album.ArtistRef, Album: album.Title, AlbumRef: album.Ref, Year: album.Year,
		Duration: album.Duration, Kind: KindAlbum, Availability: availability.Available,
	}
}

// fromArtist returns the favorite of an artist a source lists.
//
// Parameters:
//   - artist: the artist.
//
// Returns:
//   - Favorite: the favorite.
func fromArtist(artist *catalog.Artist) Favorite {
	return Favorite{
		Added: time.Time{}, Source: artist.Source, Ref: artist.Ref, Title: artist.Name,
		Artist: "", ArtistRef: "", Album: "", AlbumRef: "", Year: 0, Duration: 0, Kind: KindArtist,
		Availability: availability.Available,
	}
}

// FromStation returns the favorite of a station the user added. The favorite keeps its ID and its
// name, never its stream URL.
//
// Parameters:
//   - station: the station.
//
// Returns:
//   - Favorite: the favorite.
func FromStation(station *stations.Station) Favorite {
	return Favorite{
		Added: time.Time{}, Source: source.RadioKey, Ref: strconv.FormatInt(station.ID, 10), Title: station.Name,
		Artist: "", ArtistRef: "", Album: "", AlbumRef: "", Year: 0, Duration: 0, Kind: KindStation,
		Availability: availability.Available,
	}
}

// check refuses a favorite that gofi does not keep. It refuses:
//   - one of no kind, of no source or of gofi's own playlists.
//   - one with no ref or an address for its ref.
//   - a radio stream as anything but a station.
//   - a station by anything but its ID.
//   - the album or artist of a podcast episode.
//
// Parameters:
//   - fav: the favorite.
//
// Returns:
//   - error: a refusal of the kind, a refusal of an address or a refusal of what cannot be a
//     favorite, or nil.
func check(fav *Favorite) error {
	switch {
	case fav.Kind < KindTrack || fav.Kind > KindStation:
		return errBadKind
	case fav.Source == "" || fav.Source == source.PlaylistsKey || fav.Ref == "":
		return fmt.Errorf("%w: it names no source", errNotKept)
	case strings.Contains(fav.Ref, addressMark):
		return errAddress
	default:
		return checkKind(fav)
	}
}

// checkKind refuses a favorite of a kind its source has none of. It refuses:
//   - a radio stream as anything but a station.
//   - a station by anything but its ID.
//   - the album or artist of a podcast episode.
//
// Parameters:
//   - fav: the favorite, of a kind and a source.
//
// Returns:
//   - error: a refusal of what cannot be a favorite, or nil.
func checkKind(fav *Favorite) error {
	switch {
	case fav.Kind == KindStation:
		id, err := strconv.ParseInt(fav.Ref, 10, 64)
		if fav.Source != source.RadioKey || err != nil || id <= 0 {
			return fmt.Errorf("%w: a station is one of your stations", errNotKept)
		}

		return nil
	case fav.Source == source.RadioKey:
		return fmt.Errorf("%w: a radio stream is a station", errNotKept)
	case fav.Source == source.PodcastKey && fav.Kind != KindTrack:
		return fmt.Errorf("%w: a podcast episode is a track", errNotKept)
	default:
		return nil
	}
}

// cleanRef returns an album or artist ref a favorite keeps.
//
// Parameters:
//   - ref: the album or artist ref.
//
// Returns:
//   - string: ref, or "" when it is an address.
func cleanRef(ref string) string {
	if strings.Contains(ref, addressMark) {
		return ""
	}

	return ref
}

// AsAlbum returns the album a favorite album shows as.
//
// Returns:
//   - catalog.Album: the album, under the favorite's source and ref.
func (f *Favorite) AsAlbum() catalog.Album {
	return catalog.Album{
		Added: f.Added, Source: f.Source, Ref: f.Ref, Title: f.Title, SortTitle: "", Artist: f.Artist,
		ArtistRef: f.ArtistRef,
		Genre:     "", Year: f.Year, Tracks: 0, Duration: f.Duration,
	}
}

// AsTrack returns the track a favorite of any kind shows as. The track has its title, its artist,
// its album and its length, under its own source and ref.
//
// Returns:
//   - catalog.Track: the track.
func (f *Favorite) AsTrack() catalog.Track {
	return catalog.Track{
		Source: f.Source, Ref: f.Ref, Title: f.Title, Artist: f.Artist, ArtistRef: f.ArtistRef, Album: f.Album,
		AlbumRef: f.AlbumRef, Genre: "", Format: audio.Format{}, Gain: audio.Gain{}, Year: f.Year, Disc: 0, Number: 0,
		Duration: f.Duration,
	}
}
