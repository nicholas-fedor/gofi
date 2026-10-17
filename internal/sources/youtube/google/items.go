// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package google

import (
	"context"
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Item is a video of a playlist, as the YouTube Data API lists it.
type Item struct {
	// Video is the video ID.
	Video string
	// Title is the video's title, which is Private video or Deleted video for one the account
	// cannot watch.
	Title string
	// Channel is the channel that posted the video, or "".
	Channel string
	// Thumbnails are its images, the largest last.
	Thumbnails []Thumbnail
}

// ItemPage is one page of a playlist's videos.
type ItemPage struct {
	// Next is the token of the next page, or "" for the last.
	Next string
	// Items are the videos.
	Items []Item
}

// isoDuration is the form of a video's length: days, then hours, minutes and seconds.
var isoDuration = regexp.MustCompile(`^P(?:(\d+)D)?(?:T(?:(\d+)H)?(?:(\d+)M)?(?:(\d+(?:\.\d+)?)S)?)?$`)

// Items reads one page of a playlist's videos, [PageSize] at a time.
//
// Parameters:
//   - ctx: bounds the calls.
//   - playlist: the playlist ID.
//   - token: the token of the page, or "" for the first.
//
// Returns:
//   - ItemPage: the page.
//   - error: [ErrNotFound] for a playlist the API does not have, or as the calls fail.
func (s *Session) Items(ctx context.Context, playlist, token string) (ItemPage, error) {
	query := url.Values{partParam: {listParts}, "playlistId": {playlist}, "maxResults": {strconv.Itoa(PageSize)}}
	if token != "" {
		query.Set("pageToken", token)
	}

	var answer itemList

	err := s.get(ctx, "playlistItems", query, &answer)
	if err != nil {
		return ItemPage{}, fmt.Errorf("list the YouTube playlist %s: %w", playlist, err)
	}

	items := make([]Item, 0, len(answer.Items))

	for i := range answer.Items {
		item := &answer.Items[i]

		items = append(items, Item{
			Video: item.ContentDetails.VideoID, Title: item.Snippet.Title,
			Channel: item.Snippet.VideoOwnerChannelTitle, Thumbnails: item.Snippet.Thumbnails.sorted(),
		})
	}

	return ItemPage{Next: answer.NextPageToken, Items: items}, nil
}

// Durations reads the lengths of videos.
//
// Parameters:
//   - ctx: bounds the call.
//   - videos: the video IDs, at most [PageSize].
//
// Returns:
//   - map[string]time.Duration: each video's length by its ID, 0 for a video whose length the
//     API does not give, such as a live stream's, and without the videos the API leaves out, as
//     it does deleted and private ones.
//   - error: as the call fails.
func (s *Session) Durations(ctx context.Context, videos []string) (map[string]time.Duration, error) {
	lengths := make(map[string]time.Duration, len(videos))
	if len(videos) == 0 {
		return lengths, nil
	}

	query := url.Values{
		partParam: {"contentDetails"}, "id": {strings.Join(videos, ",")}, "maxResults": {strconv.Itoa(PageSize)},
	}

	var answer videoList

	err := s.get(ctx, "videos", query, &answer)
	if err != nil {
		return nil, fmt.Errorf("read the lengths of YouTube videos: %w", err)
	}

	for i := range answer.Items {
		length, ok := parseDuration(answer.Items[i].ContentDetails.Duration)
		if !ok {
			length = 0
		}

		lengths[answer.Items[i].ID] = max(length, 0)
	}

	return lengths, nil
}

// parseDuration reads a length as ISO 8601 writes it, such as PT1H2M3S.
//
// Parameters:
//   - text: the length.
//
// Returns:
//   - [time.Duration]: the length.
//   - bool: whether text is a length.
func parseDuration(text string) (time.Duration, bool) {
	match := isoDuration.FindStringSubmatch(text)
	if match == nil {
		return 0, false
	}

	units := []time.Duration{24 * time.Hour, time.Hour, time.Minute, time.Second}

	var total time.Duration

	for i, unit := range units {
		if match[i+1] == "" {
			continue
		}

		count, err := strconv.ParseFloat(match[i+1], 64)
		if err != nil {
			return 0, false
		}

		total += time.Duration(count * float64(unit))
	}

	return total, true
}
