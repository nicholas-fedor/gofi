// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"strings"

	"github.com/nicholas-fedor/gofi/internal/audio"
	"github.com/nicholas-fedor/gofi/internal/catalog"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/innertube"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
)

// entry is a video or a playlist as yt-dlp prints it, and what YouTube itself answers takes the same
// form. It is an entry of a flat listing, such as a search result, or the fields of one video.
//
//nolint:tagliatelle // The fields match yt-dlp's info dictionary.
type entry struct {
	// Type is "url" for an entry of a flat listing, "playlist" for a playlist, or "" for a video.
	Type string `json:"_type"`
	// IEKey is the extractor of a flat entry. It is "Youtube" for a video and "YoutubeTab" for a
	// playlist or channel.
	IEKey string `json:"ie_key"`
	// ID is the video or playlist ID.
	ID string `json:"id"`
	// URL is the entry's page, for a flat entry.
	URL string `json:"url"`
	// Title is the video's or playlist's title.
	Title string `json:"title"`
	// Track is the song's title, for a YouTube Music song.
	Track string `json:"track"`
	// Artist is the song's artists, for a YouTube Music song.
	Artist string `json:"artist"`
	// Album is the song's album, for a YouTube Music song.
	Album string `json:"album"`
	// Channel is the channel that posted the video or made the playlist.
	Channel string `json:"channel"`
	// Uploader is who posted it, when the channel is not given.
	Uploader string `json:"uploader"`
	// LiveStatus says whether the video is live, such as is_live or is_upcoming.
	LiveStatus string `json:"live_status"`
	// Availability says who may watch it, such as public or needs_auth.
	Availability string `json:"availability"`
	// Thumbnails are the video's or playlist's thumbnails, the best last.
	Thumbnails []thumbnail `json:"thumbnails"`
	// Entries are a playlist's videos.
	Entries []entry `json:"entries"`
	// Artists are the song's artists one by one, for a YouTube Music song.
	Artists []string `json:"artists"`
	// Duration is the length in seconds, or 0 when unknown.
	Duration float64 `json:"duration"`
	// ReleaseYear is the song's release year, or 0.
	ReleaseYear int `json:"release_year"`
	// PlaylistCount is how many videos a playlist holds, or 0 when unknown.
	PlaylistCount int `json:"playlist_count"`
}

// thumbnail is one of a video's thumbnails.
type thumbnail struct {
	// URL is the image.
	URL string `json:"url"`
	// Width is the image width, or 0 when unknown.
	Width int `json:"width"`
	// Height is the image height, or 0 when unknown.
	Height int `json:"height"`
}

// Kinds of entries in yt-dlp's flat listings, and the states that keep a video from playing.
const (
	// extractorVideo is the extractor of a video entry.
	extractorVideo = "Youtube"
	// extractorTab is the extractor of a playlist or channel entry.
	extractorTab = "YoutubeTab"
	// topicSuffix ends the name of a channel YouTube makes for an artist's songs.
	topicSuffix = " - Topic"
	// liveUpcoming marks a live video that has not started.
	liveUpcoming = "is_upcoming"
	// availabilityMembers marks a video for the members of a channel.
	availabilityMembers = "subscriber_only"
)

var (
	// lockedAvailability lists the availabilities an anonymous viewer cannot play.
	lockedAvailability = []string{"needs_auth", "premium_only", availabilityMembers}
	// placeholderTitles are the titles a flat listing gives a video its viewer cannot see at all.
	// No account plays such a video but its owner's, whose listing names it.
	placeholderTitles = []string{"[Private video]", "[Deleted video]"}
)

// isPlaylist reports whether a flat entry is a playlist, which a video or a channel is not.
//
// Returns:
//   - bool: whether the entry is a playlist.
func (e *entry) isPlaylist() bool {
	return e.IEKey == extractorTab && links.PlaylistID.MatchString(e.ID) && strings.Contains(e.URL, "list=")
}

// isVideo reports whether an entry is a video its viewer can play.
//
// Such an entry has a video ID, from the video extractor or no extractor at all. It is not a live
// video yet to start, one hidden from the viewer, or one of an availability the viewer cannot play.
//
// Parameters:
//   - locked: the availabilities the viewer cannot play, such as needs_auth, premium_only, and
//     subscriber_only for an anonymous viewer.
//
// Returns:
//   - bool: whether the entry plays.
func (e *entry) isVideo(locked []string) bool {
	if !links.VideoID.MatchString(e.ID) || (e.IEKey != "" && e.IEKey != extractorVideo) {
		return false
	}

	return e.LiveStatus != liveUpcoming && !containsString(placeholderTitles, e.Title) &&
		!containsString(locked, e.Availability)
}

// playlist returns the playlist a flat entry or a listing names.
//
// Parameters:
//   - key: the key of the source that lists the playlist.
//
// Returns:
//   - catalog.Playlist: the playlist, whose Ref is its ID.
func (e *entry) playlist(key string) catalog.Playlist {
	return catalog.Playlist{
		Source: key, Ref: e.ID, Title: e.Title, Owner: firstOf(owner(e.Channel), owner(e.Uploader)),
		Count: e.PlaylistCount, Duration: 0,
		Smart: false, ReadOnly: false,
	}
}

// track returns the track that plays the video. A YouTube Music song has its song title, artists,
// and album. Any other video is titled as posted, by its channel without the " - Topic" YouTube
// adds to the channels it makes for artists.
//
// Parameters:
//   - key: the key of the source the track plays from.
//
// Returns:
//   - catalog.Track: the track, whose Ref and AlbumRef are the video ID.
func (e *entry) track(key string) catalog.Track {
	title := firstOf(e.Track, e.Title)
	artist := firstOf(e.Artist, strings.Join(e.Artists, ", "), owner(e.Channel), owner(e.Uploader))

	// A length yt-dlp leaves out is 0, and one too long for a Duration is the longest.
	length, _ := audio.SecondsTime(e.Duration)

	return catalog.Track{
		Source: key, Ref: e.ID, Title: title, Artist: artist, ArtistRef: "", Album: e.Album, AlbumRef: e.ID, Genre: "",
		Format: audio.Format{}, Gain: audio.Gain{}, Year: e.ReleaseYear, Disc: 0, Number: 0,
		Duration: length,
	}
}

// tracks returns the videos of a listing its viewer can play, in order.
//
// Parameters:
//   - key: the key of the source the tracks play from.
//   - locked: the availabilities the viewer cannot play.
//
// Returns:
//   - []catalog.Track: the tracks.
func (e *entry) tracks(key string, locked []string) []catalog.Track {
	found := make([]catalog.Track, 0, len(e.Entries))

	for i := range e.Entries {
		if e.Entries[i].isVideo(locked) {
			found = append(found, e.Entries[i].track(key))
		}
	}

	return found
}

// detailsEntry returns the entry of a video YouTube itself describes.
//
// Parameters:
//   - details: the video, and the song it plays.
//
// Returns:
//   - entry: the video.
func detailsEntry(details *innertube.Details) entry {
	found := videoEntry(&details.Video)

	found.Track, found.Album = details.Song.Title, details.Song.Album
	found.Artists, found.ReleaseYear = details.Song.Artists, details.Song.Year

	return found
}

// firstOf returns the first text that is not blank.
//
// Parameters:
//   - texts: the candidates, in order.
//
// Returns:
//   - string: the first one with more than space, trimmed, or "".
func firstOf(texts ...string) string {
	for _, text := range texts {
		if trimmed := strings.TrimSpace(text); trimmed != "" {
			return trimmed
		}
	}

	return ""
}

// listingEntry returns the listing of what YouTube itself lists.
//
// Parameters:
//   - items: the videos or the playlists.
//   - as: returns the entry of one.
//
// Returns:
//   - entry: the listing.
func listingEntry[T any](items []T, as func(item *T) entry) entry {
	var listing entry

	listing.Entries = make([]entry, 0, len(items))

	for i := range items {
		listing.Entries = append(listing.Entries, as(&items[i]))
	}

	return listing
}

// owner returns a channel's name without the " - Topic" of a channel YouTube makes for an
// artist.
//
// Parameters:
//   - channel: the channel name.
//
// Returns:
//   - string: the name.
func owner(channel string) string {
	return strings.TrimSuffix(strings.TrimSpace(channel), topicSuffix)
}

// playlistEntry returns the entry of a playlist YouTube itself lists.
//
// Parameters:
//   - list: the playlist.
//
// Returns:
//   - entry: the playlist.
func playlistEntry(list *innertube.Playlist) entry {
	var found entry

	// The listing leaves out an entry without a page.
	page, err := links.PlaylistPage(list.ID)
	if err == nil {
		found.URL = page
	}

	found.IEKey, found.ID = extractorTab, list.ID
	found.Title, found.Channel, found.PlaylistCount = list.Title, list.Owner, list.Count
	found.Thumbnails = thumbnailsOf(list.Thumbnails)

	return found
}

// containsString reports whether a list contains a text.
//
// Parameters:
//   - list: the list.
//   - text: the text, where no list contains "".
//
// Returns:
//   - bool: whether the list contains it.
func containsString(list []string, text string) bool {
	for _, item := range list {
		if text != "" && item == text {
			return true
		}
	}

	return false
}

// videoEntry returns the entry of a video YouTube itself lists.
//
// Parameters:
//   - video: the video.
//
// Returns:
//   - entry: the video.
func videoEntry(video *innertube.Video) entry {
	var found entry

	found.IEKey, found.ID, found.Title, found.Channel = extractorVideo, video.ID, video.Title, video.Channel
	found.Duration, found.Thumbnails = video.Duration.Seconds(), thumbnailsOf(video.Thumbnails)

	if video.Upcoming {
		found.LiveStatus = liveUpcoming
	}

	if video.Locked {
		found.Availability = availabilityMembers
	}

	return found
}
