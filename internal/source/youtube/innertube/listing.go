// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package innertube

import (
	"strconv"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/format"
)

// Video is a video as a listing or its own page shows it.
type Video struct {
	// ID is the video ID.
	ID string
	// Title is the title as posted.
	Title string
	// Channel is the channel that posted it, or the channels that posted it together.
	Channel string
	// Thumbnails are its thumbnails, the largest last.
	Thumbnails []Thumbnail
	// Duration is its length, or 0 for a live video.
	Duration time.Duration
	// Upcoming reports whether it is a premiere or a live video that has not started.
	Upcoming bool
	// Locked reports whether it plays for the channel's members or for Premium alone.
	Locked bool
}

// Playlist is a playlist as a search shows it.
type Playlist struct {
	// ID is the playlist ID.
	ID string
	// Title is its title.
	Title string
	// Owner is the channel that made it, or "" for one YouTube made.
	Owner string
	// Thumbnails are its thumbnails, the largest last.
	Thumbnails []Thumbnail
	// Count is how many videos it has, or 0 when YouTube does not say.
	Count int
}

// Thumbnail is a picture of a video or a playlist.
type Thumbnail struct {
	// URL is the image.
	URL string `json:"url"`
	// Width is its width in pixels.
	Width int `json:"width"`
	// Height is its height in pixels.
	Height int `json:"height"`
}

// The badges of the videos an anonymous viewer cannot play.
const (
	// badgeMembers marks a video for the channel's members.
	badgeMembers = "BADGE_STYLE_TYPE_MEMBERS_ONLY"
	// badgePremium marks a video for Premium.
	badgePremium = "BADGE_STYLE_TYPE_PREMIUM"
)

// token returns the token of the page an entry leads to.
//
// Returns:
//   - string: the token, or "" for an entry that is no link to a page.
func (i *item) token() string {
	if found := i.ContinuationItemRenderer.ContinuationEndpoint.ContinuationCommand.Token; found != "" {
		return found
	}

	return i.ContinuationItemViewModel.ContinuationCommand.InnertubeCommand.ContinuationCommand.Token
}

// video returns the video an entry shows.
//
// Returns:
//   - Video: the video.
//   - bool: whether the entry is a video with an ID and a title.
func (i *item) video() (Video, bool) {
	if i.VideoRenderer.VideoID != "" {
		return i.VideoRenderer.video()
	}

	return i.LockupViewModel.video()
}

// video returns the video.
//
// Returns:
//   - Video: the video.
//   - bool: whether it has an ID and a title.
func (v *videoRenderer) video() (Video, bool) {
	locked := false

	for i := range v.Badges {
		style := v.Badges[i].MetadataBadgeRenderer.Style

		locked = locked || style == badgeMembers || style == badgePremium
	}

	// A live video has no length.
	length, _ := format.ParseClock(v.LengthText.String())

	found := Video{
		ID: v.VideoID, Title: v.Title.String(), Channel: v.ShortBylineText.String(),
		Thumbnails: v.Thumbnail.Thumbnails, Duration: length, Upcoming: v.UpcomingEventData != nil, Locked: locked,
	}

	return found, found.ID != "" && found.Title != ""
}

// String returns the whole text.
//
// Returns:
//   - string: the text.
func (t text) String() string {
	if t.SimpleText != "" {
		return t.SimpleText
	}

	var whole strings.Builder

	for i := range t.Runs {
		whole.WriteString(t.Runs[i].Text)
	}

	return whole.String()
}

// count reads how many videos a playlist's badge says it has.
//
// Parameters:
//   - badge: the badge, such as 1,204 videos.
//
// Returns:
//   - int: the count, or 0 for a badge without one, such as Mix.
func count(badge string) int {
	number, _, _ := strings.Cut(badge, " ")

	found, err := strconv.Atoi(strings.ReplaceAll(number, ",", ""))
	if err != nil {
		return 0
	}

	return found
}

// nextPage returns the request for a later page of a listing.
//
// Parameters:
//   - token: the page's token.
//
// Returns:
//   - *request: the request, or nil for no token.
func nextPage(token string) *request {
	if token == "" {
		return nil
	}

	var ask request

	ask.Continuation = token

	return &ask
}

// gather reads the pages of a listing until it has as many entries as asked for.
//
// Parameters:
//   - first: asks for the first page.
//   - limit: the most entries.
//   - page: reads the page of a request. It returns the page's entries and the request for the
//     next one, or nil for the last page.
//
// Returns:
//   - []T: the entries.
//   - error: a page's failure, or an error for a first page without entries.
func gather[T any](first *request, limit int, page func(ask *request) ([]T, *request, error)) ([]T, error) {
	var all []T

	for ask := first; ask != nil && len(all) < limit; {
		found, next, err := page(ask)
		if err != nil {
			return nil, err
		}

		all = append(all, found...)

		// An empty page ends the listing, whatever it leads to.
		if len(found) == 0 {
			break
		}

		ask = next
	}

	if len(all) == 0 {
		return nil, errUnreadable
	}

	return all[:min(limit, len(all))], nil
}
