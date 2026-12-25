// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"cmp"
	"context"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/refusal"
)

// Listing is the start of a playlist's videos.
type Listing struct {
	// Thumbnails are the playlist's own thumbnails, or none for a mix.
	Thumbnails []Thumbnail
	// Videos are the videos, in the playlist's order.
	Videos []Video
}

// Mixes.
const (
	// mixPrefix starts the ID of a mix, which YouTube makes around a video or an artist.
	mixPrefix = "RD"
	// curatedPrefix starts the ID of a playlist YouTube Music keeps, which has a page as any other.
	curatedPrefix = "RDCLAK"
	// mixLimit is the most different videos gofi reads of a mix. A mix has no end, and each later
	// page repeats more of the ones before.
	mixLimit = 50
)

// alertError is the type of the alert that YouTube shows in place of a page.
const alertError = "ERROR"

// music is the YouTube Music website, which has the pages of the albums.
var music = app{
	Name: "WEB_REMIX", Version: "1.20260707.12.00", Language: language, DeviceMake: "", DeviceModel: "", OSName: "",
	OSVersion: "", Visitor: "", id: "67", agent: site.agent, identified: false,
}

// Playlist reads the videos of a playlist, a YouTube Music album, or a mix. A playlist's page has
// 100 videos, and a mix gives its first 50 different ones at most.
//
// Parameters:
//   - ctx: bounds the requests, one for each page and one more for an album.
//   - playlist: the playlist, mix, or album ID.
//   - video: the video a mix starts from, or "" for the mix's own start.
//   - limit: the most videos.
//
// Returns:
//   - Listing: the videos an anonymous viewer sees, and the playlist's thumbnails.
//   - error: a request's failure, what [refusal.Of] reads in YouTube's reason for a playlist it does not
//     show, [refusal.ErrUnavailable] for an album that does not exist, or an error when gofi finds no
//     video in the answer.
func (c *Client) Playlist(ctx context.Context, playlist, video string, limit int) (Listing, error) {
	if strings.HasPrefix(playlist, mixPrefix) && !strings.HasPrefix(playlist, curatedPrefix) {
		videos, err := c.mix(ctx, playlist, video, min(limit, mixLimit))

		return Listing{Thumbnails: nil, Videos: videos}, err
	}

	if strings.HasPrefix(playlist, links.AlbumPrefix) {
		var err error

		playlist, err = c.albumPlaylist(ctx, playlist)
		if err != nil {
			return Listing{}, err
		}
	}

	var (
		first      request
		thumbnails []Thumbnail
	)

	first.BrowseID = links.PlaylistPrefix + playlist

	videos, err := gather(&first, limit, func(ask *request) ([]Video, *request, error) {
		var answer browseAnswer

		err := c.post(ctx, &site, endpointBrowse, ask, &answer)
		if err != nil {
			return nil, nil, err
		}

		if ask == &first {
			err = answer.refused()
			if err != nil {
				return nil, nil, err
			}

			thumbnails = answer.Microformat.MicroformatDataRenderer.Thumbnail.Thumbnails
		}

		entries, next := answer.entries()

		return readAll(entries, (*item).video), nextPage(next), nil
	})

	return Listing{Thumbnails: thumbnails, Videos: videos}, err
}

// albumPlaylist returns the playlist with a YouTube Music album's songs.
//
// Parameters:
//   - ctx: bounds the request.
//   - album: the ID of the album's page.
//
// Returns:
//   - string: the playlist ID.
//   - error: the request's failure, [refusal.ErrUnavailable] for an album that does not exist, or an error
//     for a page without a playlist.
func (c *Client) albumPlaylist(ctx context.Context, album string) (string, error) {
	var (
		ask    request
		answer browseAnswer
	)

	ask.BrowseID = album

	err := c.post(ctx, &music, endpointBrowse, &ask, &answer)
	if err != nil {
		return "", err
	}

	about := &answer.Microformat.MicroformatDataRenderer

	// YouTube gives no reason for an album that does not exist. The page has no address and is kept out of
	// search engines.
	if about.URLCanonical == "" && about.Noindex {
		return "", fmt.Errorf("read the album: %w", refusal.ErrUnavailable)
	}

	found, err := links.Parse(about.URLCanonical)
	if err != nil || found.Playlist == "" {
		return "", fmt.Errorf("%w: the album has no playlist", errUnreadable)
	}

	return found.Playlist, nil
}

// mix reads the different videos of a mix, page by page from the last video of the page before.
//
// Parameters:
//   - ctx: bounds the requests.
//   - playlist: the mix's ID.
//   - video: the video it starts from, or "" for the mix's own start.
//   - limit: the most videos.
//
// Returns:
//   - []Video: the videos, each one once.
//   - error: a request's failure, or an error for a mix without videos.
func (c *Client) mix(ctx context.Context, playlist, video string, limit int) ([]Video, error) {
	seen := map[string]bool{}

	var first request

	first.VideoID, first.PlaylistID = video, playlist

	return gather(&first, limit, func(ask *request) ([]Video, *request, error) {
		var answer mixAnswer

		err := c.post(ctx, &site, endpointNext, ask, &answer)
		if err != nil {
			return nil, nil, err
		}

		var fresh []Video

		contents := answer.Contents.TwoColumnWatchNextResults.Playlist.Playlist.Contents
		for i := range contents {
			found, ok := contents[i].PlaylistPanelVideoRenderer.video()
			if !ok {
				continue
			}

			// The next page starts from the last video of this one.
			ask.VideoID = found.ID

			if !seen[found.ID] {
				seen[found.ID] = true
				fresh = append(fresh, found)
			}
		}

		return fresh, ask, nil
	})
}

// entries returns the entries of the page.
//
// Returns:
//   - []item: the entries.
//   - string: the token of the next page of the playlist, or "" for the last one.
func (a *browseAnswer) entries() ([]item, string) {
	var found []item

	for i := range a.OnResponseReceivedActions {
		found = append(found, a.OnResponseReceivedActions[i].AppendContinuationItemsAction.ContinuationItems...)
	}

	tabs := a.Contents.TwoColumnBrowseResultsRenderer.Tabs

	// A later page repeats none of the first page's sections, so one of the two is empty.
	if len(found) == 0 && len(tabs) > 0 {
		sections := tabs[0].TabRenderer.Content.SectionListRenderer.Contents
		if len(sections) > 0 {
			found = sections[0].ItemSectionRenderer.Contents
		}
	}

	if len(found) == 0 {
		return nil, ""
	}

	// The link to the next page is the last entry.
	return found, found[len(found)-1].token()
}

// refused returns why YouTube shows no playlist on the page.
//
// Returns:
//   - error: what [refusal.Of] reads in YouTube's reason, an error with a reason it does not know, or nil for
//     a page without one.
func (a *browseAnswer) refused() error {
	for i := range a.Alerts {
		alert := &a.Alerts[i].AlertRenderer
		if alert.Type == alertError {
			reason := alert.Text.String()

			return fmt.Errorf("%w: %s", cmp.Or(refusal.Of(reason), errUnreadable), reason)
		}
	}

	return nil
}

// readAll reads what the entries of a page show.
//
// Parameters:
//   - entries: the entries.
//   - read: returns what an entry shows, and whether gofi reads it.
//
// Returns:
//   - []T: what the entries that gofi reads show, in order.
func readAll[T any](entries []item, read func(entry *item) (T, bool)) []T {
	found := make([]T, 0, len(entries))

	for i := range entries {
		if one, ok := read(&entries[i]); ok {
			found = append(found, one)
		}
	}

	return found
}
