// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/nicholas-fedor/gofi/internal/media"
)

// entry is a video or a playlist as yt-dlp prints it: an entry of a flat listing, such as a
// search result, or the fields of one video.
//
//nolint:tagliatelle // The fields match yt-dlp's info dictionary.
type entry struct {
	// Type is url for an entry of a flat listing, playlist for a playlist, or "" for a video.
	Type string `json:"_type"`
	// IEKey names the extractor of a flat entry: Youtube for a video, YoutubeTab for a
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
	// maxSeconds is the longest length in seconds a [time.Duration] holds.
	maxSeconds = float64(math.MaxInt64) / float64(time.Second)
)

var (
	// ErrBadOutput is returned when yt-dlp prints something gofi cannot read.
	ErrBadOutput = errors.New("yt-dlp printed something gofi cannot read")
	// lockedAvailability lists the availabilities an anonymous viewer cannot play.
	lockedAvailability = []string{"needs_auth", "premium_only", "subscriber_only"}
	// placeholderTitles are the titles a flat listing gives a video its viewer cannot see at
	// all. No account plays such a video but its owner's, whose listing names it.
	placeholderTitles = []string{"[Private video]", "[Deleted video]"}
)

// decodeEntry reads one JSON object yt-dlp printed.
//
// Parameters:
//   - data: what yt-dlp printed.
//
// Returns:
//   - entry: the video or playlist.
//   - error: [ErrBadOutput].
func decodeEntry(data []byte) (entry, error) {
	var found entry

	err := json.Unmarshal(data, &found)
	if err != nil {
		return entry{}, fmt.Errorf("%w: %w", ErrBadOutput, err)
	}

	return found, nil
}

// isPlaylist reports whether a flat entry is a playlist, rather than a video or a channel.
//
// Returns:
//   - bool: whether the entry is a playlist.
func (e *entry) isPlaylist() bool {
	return e.IEKey == extractorTab && playlistID.MatchString(e.ID) && strings.Contains(e.URL, "list=")
}

// isVideo reports whether an entry is a video its viewer can play. Such an entry has a video
// ID, from the video extractor or no extractor at all. It is not a live video yet to start, one
// hidden from the viewer, or one of an availability the viewer cannot play.
//
// Parameters:
//   - locked: the availabilities the viewer cannot play, such as needs_auth, premium_only and
//     subscriber_only for an anonymous viewer.
//
// Returns:
//   - bool: whether the entry plays.
func (e *entry) isVideo(locked []string) bool {
	if !videoID.MatchString(e.ID) || (e.IEKey != "" && e.IEKey != extractorVideo) {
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
//   - media.Playlist: the playlist, whose Ref is its ID.
func (e *entry) playlist(key string) media.Playlist {
	return media.Playlist{
		Source: key, Ref: e.ID, Title: e.Title, Owner: firstOf(owner(e.Channel), owner(e.Uploader)),
		Count: e.PlaylistCount, Duration: 0,
	}
}

// track returns the track that plays the video. A YouTube Music song keeps its own title,
// artists and album. Any other video is titled as posted, by its channel without the " - Topic"
// YouTube adds to the channels it makes for artists.
//
// Parameters:
//   - key: the key of the source the track plays from.
//
// Returns:
//   - media.Track: the track, whose Ref and AlbumRef are the video ID.
func (e *entry) track(key string) media.Track {
	title := firstOf(e.Track, e.Title)
	artist := firstOf(e.Artist, strings.Join(e.Artists, ", "), owner(e.Channel), owner(e.Uploader))

	return media.Track{
		Source: key, Ref: e.ID, Title: title, Artist: artist, Album: e.Album, AlbumRef: e.ID, Genre: "",
		Format: media.Format{}, Gain: media.Gain{}, Year: e.ReleaseYear, Disc: 0, Number: 0,
		Duration: seconds(e.Duration),
	}
}

// tracks returns the videos of a listing its viewer can play, in order.
//
// Parameters:
//   - key: the key of the source the tracks play from.
//   - locked: the availabilities the viewer cannot play.
//
// Returns:
//   - []media.Track: the tracks.
func (e *entry) tracks(key string, locked []string) []media.Track {
	found := make([]media.Track, 0, len(e.Entries))

	for i := range e.Entries {
		if e.Entries[i].isVideo(locked) {
			found = append(found, e.Entries[i].track(key))
		}
	}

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

// seconds turns a length in seconds into a duration.
//
// Parameters:
//   - secs: the length, or 0.
//
// Returns:
//   - [time.Duration]: the length, or 0 for none or a negative one, and the longest duration for
//     one past it.
func seconds(secs float64) time.Duration {
	switch {
	case !(secs > 0):
		return 0
	case secs >= maxSeconds:
		return math.MaxInt64
	default:
		return time.Duration(secs * float64(time.Second))
	}
}

// containsString reports whether a list holds a text.
//
// Parameters:
//   - list: the list.
//   - text: the text, where "" is never held.
//
// Returns:
//   - bool: whether it is held.
func containsString(list []string, text string) bool {
	for _, item := range list {
		if text != "" && item == text {
			return true
		}
	}

	return false
}
