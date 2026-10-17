// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package podcasts

import (
	"mime"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mmcdole/gofeed"
)

// Reading an item's duration.
const (
	// clockParts is the most parts of a duration such as 1:02:03.
	clockParts = 3
	// clockBase is how many of each part make one of the part before it.
	clockBase = 60
	// maxDuration is the longest duration taken as real.
	maxDuration = 1000 * time.Hour
	// audioPrefix starts the media type of audio.
	audioPrefix = "audio/"
)

// audioExtensions are the file extensions of audio, for an enclosure whose media type says
// nothing about it.
var audioExtensions = []string{".mp3", ".m4a", ".aac", ".ogg", ".oga", ".opus", ".flac", ".wav"}

// episodeOf turns a feed item into an episode, from its first audio enclosure.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - Episode: the episode, cleaned, with no ID yet.
//   - bool: false for an item without audio.
func episodeOf(item *gofeed.Item) (Episode, bool) {
	enclosure, ok := audioEnclosure(item.Enclosures)
	if !ok {
		return Episode{}, false
	}

	episode := Episode{
		Published: itemTime(item), GUID: cleanText(item.GUID, maxTitle), Title: cleanText(item.Title, maxTitle),
		EnclosureURL: cleanURL(enclosure.URL), EnclosureType: enclosureType(enclosure.Type),
		Description: plainText(itemDescription(item), maxDescription), ID: 0, PodcastID: 0,
		Size: max(parseInt(enclosure.Length), 0), Duration: 0, Position: 0, Finished: false,
	}

	if episode.GUID == "" {
		episode.GUID = cleanText(episode.EnclosureURL, maxTitle)
	}

	if episode.Title == "" {
		episode.Title = cleanText(fileTitle(episode.EnclosureURL), maxTitle)
	}

	if item.ITunesExt != nil {
		episode.Duration = parseDuration(item.ITunesExt.Duration)
	}

	return episode, true
}

// audioEnclosure returns an item's first enclosure of audio gofi fetches: one whose media type
// is audio, or whose type says nothing and whose file is audio by its extension.
//
// Parameters:
//   - enclosures: the item's enclosures.
//
// Returns:
//   - *gofeed.Enclosure: the enclosure.
//   - bool: false when the item has none.
func audioEnclosure(enclosures []*gofeed.Enclosure) (*gofeed.Enclosure, bool) {
	for _, enclosure := range enclosures {
		if enclosure == nil || cleanURL(enclosure.URL) == "" {
			continue
		}

		if audioKind(enclosureType(enclosure.Type), enclosure.URL) {
			return enclosure, true
		}
	}

	return nil, false
}

// audioKind reports whether an enclosure is audio: its media type says so, or says nothing and
// its file is audio by its extension.
//
// Parameters:
//   - kind: the enclosure's media type, as [enclosureType] gives it.
//   - raw: its address.
//
// Returns:
//   - bool: whether it is audio.
func audioKind(kind, raw string) bool {
	if strings.HasPrefix(kind, audioPrefix) {
		return true
	}

	return (kind == "" || kind == "application/octet-stream") && audioFile(raw)
}

// audioFile reports whether an address names an audio file by its extension.
//
// Parameters:
//   - raw: the address.
//
// Returns:
//   - bool: whether it does.
func audioFile(raw string) bool {
	parsed, err := url.Parse(raw)
	if err != nil {
		return false
	}

	ext := strings.ToLower(path.Ext(parsed.Path))

	return slices.Contains(audioExtensions, ext)
}

// enclosureType returns an enclosure's media type, without parameters, in lower case.
//
// Parameters:
//   - raw: the type the feed gives.
//
// Returns:
//   - string: the media type, or "" when it does not parse.
func enclosureType(raw string) string {
	mediaType, _, err := mime.ParseMediaType(raw)
	if err != nil {
		return ""
	}

	return cleanText(strings.ToLower(mediaType), maxTitle)
}

// fileTitle returns the file name of an address, without its extension, for an episode the feed
// gives no title.
//
// Parameters:
//   - raw: the address.
//
// Returns:
//   - string: the name, or "".
func fileTitle(raw string) string {
	parsed, err := url.Parse(raw)
	if err != nil {
		return ""
	}

	name := path.Base(parsed.Path)

	return strings.TrimSuffix(name, path.Ext(name))
}

// itemDescription returns an item's description: its iTunes summary, else its description,
// else its content.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - string: the description, HTML or plain text.
func itemDescription(item *gofeed.Item) string {
	if item.ITunesExt != nil && item.ITunesExt.Summary != "" {
		return item.ITunesExt.Summary
	}

	if item.Description != "" {
		return item.Description
	}

	return item.Content
}

// itemTime returns when an item came out: its publication date, else its update date.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the feed gives neither.
func itemTime(item *gofeed.Item) time.Time {
	switch {
	case item.PublishedParsed != nil:
		return *item.PublishedParsed
	case item.UpdatedParsed != nil:
		return *item.UpdatedParsed
	default:
		return time.Time{}
	}
}

// parseDuration reads an iTunes duration: seconds, such as 3723 or 3723.5, or a clock, such as
// 1:02:03 or 62:03.
//
// Parameters:
//   - raw: the duration as the feed gives it.
//
// Returns:
//   - [time.Duration]: the duration, or 0 when it does not parse or is not real.
func parseDuration(raw string) time.Duration {
	parts := strings.Split(strings.TrimSpace(raw), ":")
	if len(parts) > clockParts {
		return 0
	}

	var seconds float64

	for i, part := range parts {
		value, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || value < 0 || (i < len(parts)-1 && value != float64(int64(value))) {
			return 0
		}

		seconds = seconds*clockBase + value
	}

	duration := time.Duration(seconds * float64(time.Second))
	if duration <= 0 || duration > maxDuration {
		return 0
	}

	return duration
}

// parseInt reads a decimal integer, such as an enclosure's length.
//
// Parameters:
//   - raw: the text.
//
// Returns:
//   - int64: the number, or 0 when it does not parse.
func parseInt(raw string) int64 {
	value, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil {
		return 0
	}

	return value
}
