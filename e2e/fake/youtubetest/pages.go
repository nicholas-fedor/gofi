// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtubetest

import (
	"strconv"
	"time"
)

// object is a JSON object of the API's answers.
type object = map[string]any

// Video is a video the API's answers describe.
type Video struct {
	// ID is the video ID.
	ID string
	// Title is the title.
	Title string
	// Channel is the channel.
	Channel string
	// Description is the video's description, which the player alone gives.
	Description string
	// Clock is the length as the listings show it, such as 4:05.
	Clock string
	// Seconds is the length in seconds, which the player gives.
	Seconds int
}

// What the answers repeat.
const (
	// keyContents is the key of a list's entries.
	keyContents = "contents"
	// keyText is the key of a text.
	keyText = "text"
	// opusRate is the bits per second the formats have.
	opusRate = 128000
	// stereo is how many channels the formats have.
	stereo = 2
	// thumbWidth is the thumbnails' width in pixels.
	thumbWidth = 720
	// thumbHeight is the thumbnails' height in pixels.
	thumbHeight = 404
)

// AlertPage returns the page of a playlist that YouTube does not show, with an alert in its place.
//
// Parameters:
//   - kind: the alert's type, such as ERROR.
//   - says: what YouTube tells the viewer.
//
// Returns:
//   - map[string]any: the answer to [EndpointBrowse].
func AlertPage(kind, says string) map[string]any {
	alert := object{"type": kind, keyText: object{"runs": []any{object{keyText: says}}}}

	return object{"alerts": []any{object{"alertRenderer": alert}}}
}

// AudioFormat returns a stereo audio format of the player.
//
// Parameters:
//   - itag: the format's ID.
//   - mime: the MIME type, such as [OpusType].
//   - address: the media's address.
//   - size: the file's size.
//
// Returns:
//   - map[string]any: the format, for a test to change.
func AudioFormat(itag int, mime, address string, size int) map[string]any {
	return object{
		"itag": itag, "mimeType": mime, "url": address, "contentLength": strconv.Itoa(size),
		"approxDurationMs": strconv.FormatInt(int64(youtubeLength*time.Second/time.Millisecond), 10),
		"averageBitrate":   opusRate, "audioChannels": stereo,
	}
}

// ListedPlaylist returns a playlist as a search shows it.
//
// Parameters:
//   - id: the playlist ID.
//   - title: the title.
//   - owner: the channel that made it.
//   - videos: how many videos it has.
//
// Returns:
//   - map[string]any: the entry of [SearchPage].
func ListedPlaylist(id, title, owner string, videos int) map[string]any {
	badge := object{"thumbnailBadgeViewModel": object{keyText: strconv.Itoa(videos) + " videos"}}
	front := object{"thumbnailViewModel": object{
		"image":    object{"sources": thumbnails(id)},
		"overlays": []any{object{"thumbnailOverlayBadgeViewModel": object{"thumbnailBadges": []any{badge}}}},
	}}

	return lockup(id, "PLAYLIST", title, owner, object{
		"collectionThumbnailViewModel": object{"primaryThumbnail": front},
	})
}

// MixPage returns a page of a mix.
//
// Parameters:
//   - videos: the videos around the one that plays.
//
// Returns:
//   - map[string]any: the answer to [EndpointNext].
func MixPage(videos ...Video) map[string]any {
	entries := make([]any, 0, len(videos))
	for i := range videos {
		entries = append(entries, object{"playlistPanelVideoRenderer": videos[i].renderer()})
	}

	return object{keyContents: object{"twoColumnWatchNextResults": object{
		"playlist": object{"playlist": object{keyContents: entries}},
	}}}
}

// PlayerPage returns a video as the player describes it.
//
// Parameters:
//   - video: the video.
//   - formats: its audio formats, such as [AudioFormat]'s.
//
// Returns:
//   - map[string]any: the answer to [EndpointPlayer].
func PlayerPage(video *Video, formats ...map[string]any) map[string]any {
	return object{
		"playabilityStatus": object{"status": "OK"},
		"streamingData":     object{"adaptiveFormats": formats},
		"videoDetails": object{
			"videoId": video.ID, "title": video.Title, "author": video.Channel, "isLive": false,
			"lengthSeconds": strconv.Itoa(video.Seconds), "shortDescription": video.Description,
			"thumbnail": object{"thumbnails": thumbnails(video.ID)},
		},
	}
}

// RefusedPage returns a video the player refuses.
//
// Parameters:
//   - status: YouTube's word for the refusal, such as ERROR or LOGIN_REQUIRED.
//   - reason: what YouTube tells the viewer.
//
// Returns:
//   - map[string]any: the answer to [EndpointPlayer].
func RefusedPage(status, reason string) map[string]any {
	return object{"playabilityStatus": object{"status": status, "reason": reason}}
}

// PlaylistPage returns the first page of a playlist, which has no later one.
//
// Parameters:
//   - videos: the playlist's videos.
//
// Returns:
//   - map[string]any: the answer to [EndpointBrowse].
func PlaylistPage(videos ...Video) map[string]any {
	entries := make([]any, 0, len(videos))
	for i := range videos {
		entries = append(entries, videos[i].listed())
	}

	section := object{"itemSectionRenderer": object{keyContents: entries}}
	tab := object{"tabRenderer": object{"content": object{"sectionListRenderer": object{keyContents: []any{section}}}}}

	return object{keyContents: object{"twoColumnBrowseResultsRenderer": object{"tabs": []any{tab}}}}
}

// SearchPage returns the first page of a search, which has no later one.
//
// Parameters:
//   - entries: what the search finds, from [SearchedVideo] or [ListedPlaylist].
//
// Returns:
//   - map[string]any: the answer to [EndpointSearch].
func SearchPage(entries ...map[string]any) map[string]any {
	section := object{"itemSectionRenderer": object{keyContents: entries}}

	return object{keyContents: object{"twoColumnSearchResultsRenderer": object{
		"primaryContents": object{"sectionListRenderer": object{keyContents: []any{section}}},
	}}}
}

// SearchedVideo returns a video as a search shows it.
//
// Parameters:
//   - video: the video.
//
// Returns:
//   - map[string]any: the entry of [SearchPage].
func SearchedVideo(video *Video) map[string]any {
	return object{"videoRenderer": video.renderer()}
}

// listed returns the video as a playlist shows it.
//
// Returns:
//   - map[string]any: the entry.
func (v *Video) listed() map[string]any {
	badge := object{"thumbnailBadgeViewModel": object{keyText: v.Clock}}

	return lockup(v.ID, "VIDEO", v.Title, v.Channel, object{"thumbnailViewModel": object{
		"image":    object{"sources": thumbnails(v.ID)},
		"overlays": []any{object{"thumbnailBottomOverlayViewModel": object{"badges": []any{badge}}}},
	}})
}

// renderer returns the video as a search and a mix show it.
//
// Returns:
//   - map[string]any: the video.
func (v *Video) renderer() map[string]any {
	return object{
		"videoId": v.ID, "title": object{"runs": []any{object{keyText: v.Title}}},
		"shortBylineText": object{"runs": []any{object{keyText: v.Channel}}},
		"lengthText":      object{"simpleText": v.Clock}, "thumbnail": object{"thumbnails": thumbnails(v.ID)},
	}
}

// lockup returns a video or a playlist as YouTube's newer pages show both.
//
// Parameters:
//   - id: its ID.
//   - kind: VIDEO or PLAYLIST.
//   - title: its title.
//   - owner: its channel.
//   - picture: its picture.
//
// Returns:
//   - map[string]any: the entry.
func lockup(id, kind, title, owner string, picture map[string]any) map[string]any {
	row := object{"metadataParts": []any{object{keyText: object{"content": owner}}}}

	return object{"lockupViewModel": object{
		"contentId": id, "contentType": "LOCKUP_CONTENT_TYPE_" + kind, "contentImage": picture,
		"metadata": object{"lockupMetadataViewModel": object{
			"title":    object{"content": title},
			"metadata": object{"contentMetadataViewModel": object{"metadataRows": []any{row}}},
		}},
	}}
}

// thumbnails returns the thumbnail of a video or a playlist.
//
// Parameters:
//   - id: its ID.
//
// Returns:
//   - []any: the one size.
func thumbnails(id string) []any {
	return []any{object{
		"url": "https://i.ytimg.com/vi/" + id + "/hq720.jpg", "width": thumbWidth, "height": thumbHeight,
	}}
}
