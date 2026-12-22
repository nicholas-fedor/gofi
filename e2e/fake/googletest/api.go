// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package googletest

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// The fake library.
const (
	// apiPrefix starts every path of the YouTube Data API.
	apiPrefix = "/youtube/v3/"
	// pagePrefix starts the fake's page tokens, which end with the page's offset.
	pagePrefix = "page-"
	// playlistPrefix starts the IDs of the account's own playlists.
	playlistPrefix = "PLfake"
	// likedVideosIndex numbers LL in its videos' IDs.
	likedVideosIndex = 998
	// likedMusicIndex numbers LM in its videos' IDs.
	likedMusicIndex = 999
	// videoLength is every video's length as the API writes it.
	videoLength = "PT3M5S"
	// PrivateTitle is the title of the first video of every playlist, which the account cannot
	// watch.
	PrivateTitle = "Private video"
	// defaultPage is the size of a page when the request gives none.
	defaultPage = 5
	// smallWidth is the width of the smallest image of a playlist or a video.
	smallWidth = 120
	// smallHeight is the small thumbnail's height in pixels.
	smallHeight = 90
	// mediumWidth is the width of the middle image.
	mediumWidth = 320
	// mediumHeight is the medium thumbnail's height in pixels.
	mediumHeight = 180
	// largeWidth is the width of the largest image.
	largeWidth = 480
	// largeHeight is the large thumbnail's height in pixels.
	largeHeight = 360
)

// PlaylistID returns the ID of the account's playlist number n.
//
// Parameters:
//   - n: the playlist's number, from 0.
//
// Returns:
//   - string: such as PLfake0003.
func PlaylistID(n int) string {
	return fmt.Sprintf("%s%04d", playlistPrefix, n)
}

// VideoID returns the ID of video n of a playlist.
//
// Parameters:
//   - playlist: the playlist's number, or 998 for LL and 999 for LM.
//   - n: the video's number in the playlist, from 0.
//
// Returns:
//   - string: an 11-character video ID.
func VideoID(playlist, n int) string {
	return fmt.Sprintf("vid%03d%05d", playlist, n)
}

// api answers a request of the YouTube Data API.
//
// Parameters:
//   - resp: receives the answer.
//   - req: the request, whose bearer token is checked.
func (f *Fake) api(resp http.ResponseWriter, req *http.Request) {
	switch {
	case f.access == "" || req.Header.Get("Authorization") != "Bearer "+f.access:
		apiError(resp, http.StatusUnauthorized, "authError", "Request had invalid authentication credentials.")
	case f.opts.Disabled:
		apiError(resp, http.StatusForbidden, "accessNotConfigured",
			"YouTube Data API v3 has not been used in project 123 before or it is disabled.")
	case f.opts.Quota:
		apiError(resp, http.StatusForbidden, "quotaExceeded", "The request cannot be completed because you have "+
			"exceeded your quota.")
	default:
		f.resource(resp, req, strings.TrimPrefix(req.URL.Path, apiPrefix))
	}
}

// resource answers a request for one resource of the API.
//
// Parameters:
//   - resp: receives the answer.
//   - req: the request, whose query chooses the items and the page.
//   - resource: the resource's name, such as playlists.
func (f *Fake) resource(resp http.ResponseWriter, req *http.Request, resource string) {
	query := req.URL.Query()

	switch resource {
	case "channels":
		f.channels(resp)
	case "playlists":
		if ids := query.Get("id"); ids != "" {
			f.playlistsByID(resp, strings.Split(ids, ","))

			return
		}

		f.ownPlaylists(resp, offset(query.Get("pageToken")), limit(query.Get("maxResults")))
	case "playlistItems":
		f.items(resp, query.Get("playlistId"), offset(query.Get("pageToken")), limit(query.Get("maxResults")))
	case "videos":
		f.videos(resp, strings.Split(query.Get("id"), ","))
	default:
		apiError(resp, http.StatusNotFound, "notFound", "Not Found")
	}
}

// channels answers channels.list for the account.
//
// Parameters:
//   - resp: receives the answer.
func (f *Fake) channels(resp http.ResponseWriter) {
	items := []any{}

	if f.opts.Channel != "" {
		items = append(items, map[string]any{
			"snippet":        map[string]any{"title": f.opts.Channel},
			"contentDetails": map[string]any{"relatedPlaylists": map[string]any{"likes": LikedVideos}},
		})
	}

	reply(resp, http.StatusOK, map[string]any{"items": items})
}

// playlistsByID answers playlists.list for playlists named by ID.
//
// Parameters:
//   - resp: receives the answer.
//   - ids: the playlist IDs. One the account does not have is left out.
func (f *Fake) playlistsByID(resp http.ResponseWriter, ids []string) {
	items := []any{}

	for _, id := range ids {
		switch {
		case id == LikedMusic && !f.opts.NoLikedMusic:
			items = append(items, f.playlist(id, "Liked music"))
		case id == LikedVideos:
			items = append(items, f.playlist(id, "Liked videos"))
		case f.own(id) >= 0:
			items = append(items, f.playlist(id, "Playlist "+strconv.Itoa(f.own(id))))
		default:
			// The API leaves out a playlist it does not have.
		}
	}

	reply(resp, http.StatusOK, map[string]any{"items": items})
}

// ownPlaylists answers one page of playlists.list for the account's own playlists. An account
// without a channel gets the 404 the API answers for it.
//
// Parameters:
//   - resp: receives the answer.
//   - from: the index of the page's first playlist.
//   - size: the most playlists on the page.
func (f *Fake) ownPlaylists(resp http.ResponseWriter, from, size int) {
	if f.opts.Channel == "" {
		apiError(resp, http.StatusNotFound, "channelNotFound", "The channel specified in the channelId parameter "+
			"can't be found.")

		return
	}

	last := min(from+size, f.opts.Playlists)
	items := make([]any, 0, max(last-from, 0))

	for index := from; index < last; index++ {
		items = append(items, f.playlist(PlaylistID(index), "Playlist "+strconv.Itoa(index)))
	}

	reply(resp, http.StatusOK, page(items, from+size, f.opts.Playlists))
}

// items answers one page of playlistItems.list.
//
// Parameters:
//   - resp: receives the answer.
//   - playlist: the playlist's ID.
//   - from: the index of the page's first item.
//   - size: the most items on the page.
func (f *Fake) items(resp http.ResponseWriter, playlist string, from, size int) {
	number := f.own(playlist)

	switch {
	case playlist == LikedVideos:
		number = likedVideosIndex
	case playlist == LikedMusic && !f.opts.NoLikedMusic:
		number = likedMusicIndex
	case number < 0:
		apiError(resp, http.StatusNotFound, "playlistNotFound", "The playlist identified with the request's "+
			"playlistId parameter cannot be found.")

		return
	default:
		// One of the account's own playlists.
	}

	last := min(from+size, f.opts.Items)
	items := make([]any, 0, max(last-from, 0))

	for index := from; index < last; index++ {
		title, channel := fmt.Sprintf("Video %d-%d", number, index), fmt.Sprintf("Artist %d - Topic", number)
		if index == 0 {
			title, channel = PrivateTitle, ""
		}

		items = append(items, map[string]any{
			"snippet": map[string]any{
				"title": title, "videoOwnerChannelTitle": channel, "thumbnails": thumbnails(VideoID(number, index)),
			},
			"contentDetails": map[string]any{"videoId": VideoID(number, index)},
		})
	}

	reply(resp, http.StatusOK, page(items, from+size, f.opts.Items))
}

// videos answers videos.list with every video's length, leaving out the videos the options name
// gone.
//
// Parameters:
//   - resp: receives the answer.
//   - ids: the video IDs.
func (f *Fake) videos(resp http.ResponseWriter, ids []string) {
	items := make([]any, 0, len(ids))

	for _, id := range ids {
		if slices.Contains(f.opts.Gone, id) {
			continue
		}

		items = append(items, map[string]any{"id": id, "contentDetails": map[string]any{"duration": videoLength}})
	}

	reply(resp, http.StatusOK, map[string]any{"items": items})
}

// playlist returns a playlist as the API writes it.
//
// Parameters:
//   - id: the playlist ID.
//   - title: its title.
//
// Returns:
//   - map[string]any: the playlist.
func (f *Fake) playlist(id, title string) map[string]any {
	return map[string]any{
		"id":             id,
		"snippet":        map[string]any{"title": title, "channelTitle": f.opts.Channel, "thumbnails": thumbnails(id)},
		"contentDetails": map[string]any{"itemCount": f.opts.Items},
	}
}

// own returns the number of one of the account's own playlists.
//
// Parameters:
//   - id: the playlist ID.
//
// Returns:
//   - int: its number, or -1 for an ID that is not one of them.
func (f *Fake) own(id string) int {
	digits, ok := strings.CutPrefix(id, playlistPrefix)
	if !ok {
		return -1
	}

	number, err := strconv.Atoi(digits)
	if err != nil || number >= f.opts.Playlists {
		return -1
	}

	return number
}

// page returns one page of a listing, with the token of the next one while there is more.
//
// Parameters:
//   - items: the page's items.
//   - next: the offset of the next page.
//   - total: how many items the listing holds.
//
// Returns:
//   - map[string]any: the page.
func page(items []any, next, total int) map[string]any {
	body := map[string]any{"items": items, "pageInfo": map[string]any{"totalResults": total}}
	if next < total {
		body["nextPageToken"] = pagePrefix + strconv.Itoa(next)
	}

	return body
}

// thumbnails returns the images of a playlist or a video, in the API's three common sizes.
//
// Parameters:
//   - id: the playlist or video ID.
//
// Returns:
//   - map[string]any: the images by size.
func thumbnails(id string) map[string]any {
	image := func(width, height int) map[string]any {
		return map[string]any{
			"url": fmt.Sprintf("https://i.ytimg.com/vi/%s/%dx%d.jpg", id, width, height), "width": width,
			"height": height,
		}
	}

	return map[string]any{
		"default": image(smallWidth, smallHeight), "medium": image(mediumWidth, mediumHeight),
		"high": image(largeWidth, largeHeight),
	}
}

// offset reads a page token.
//
// Parameters:
//   - token: the token, or "" for the first page.
//
// Returns:
//   - int: the page's offset.
func offset(token string) int {
	number, err := strconv.Atoi(strings.TrimPrefix(token, pagePrefix))
	if err != nil {
		return 0
	}

	return max(number, 0)
}

// limit reads the size of a page.
//
// Parameters:
//   - text: the maxResults parameter.
//
// Returns:
//   - int: the size, or 5 when the request names none.
func limit(text string) int {
	number, err := strconv.Atoi(text)
	if err != nil || number < 1 {
		return defaultPage
	}

	return number
}

// apiError answers with an error of the YouTube Data API.
//
// Parameters:
//   - resp: the response.
//   - status: the HTTP status.
//   - reason: the reason.
//   - message: the message.
func apiError(resp http.ResponseWriter, status int, reason, message string) {
	reply(resp, status, map[string]any{"error": map[string]any{
		"code": status, "message": message, "errors": []any{map[string]any{"reason": reason, "message": message}},
	}})
}
