// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package feed

import (
	"mime"
	"net/url"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/mmcdole/gofeed/v2"
	"github.com/mmcdole/gofeed/v2/ext/itunes"
)

// Item is an episode a feed lists with its audio, cleaned.
type Item struct {
	// Published is when the episode came out, or the zero time when the feed does not say.
	Published time.Time
	// GUID identifies the episode in its feed. It is the feed's own GUID, or the enclosure address
	// when the feed gives none.
	GUID string
	// Title is the episode's title.
	Title string
	// EnclosureURL is the address of the episode's audio.
	EnclosureURL string
	// EnclosureType is the media type the feed gives the audio, such as audio/mpeg, or "".
	EnclosureType string
	// Image is the address of the episode's own image, or "".
	Image string
	// Description is the episode's description as plain text, or "".
	Description string
	// Size is the audio's size in bytes, or 0 when the feed does not say.
	Size int64
	// Duration is the episode's length, or 0 when the feed does not say.
	Duration time.Duration
}

// Reading an item.
const (
	// maxDuration is the longest duration taken as real.
	maxDuration = 1000 * time.Hour
	// audioPrefix starts the media type of audio.
	audioPrefix = "audio/"
)

// audioExtensions are the file extensions of audio, for an enclosure whose media type says nothing
// about it.
var audioExtensions = []string{".mp3", ".m4a", ".aac", ".ogg", ".oga", ".opus", ".flac", ".wav"}

// itemOf turns a feed item into an episode, from its first audio enclosure.
//
// Parameters:
//   - raw: the item.
//
// Returns:
//   - Item: the episode, cleaned.
//   - bool: false for an item without audio.
func itemOf(raw *gofeed.Item) (Item, bool) {
	enclosure, ok := audioEnclosure(raw.Enclosures)
	if !ok {
		return Item{}, false
	}

	episode, _ := itunes.DecodeItem(raw.Extensions)

	item := Item{
		Published: itemTime(raw), GUID: cleanText(raw.ID, maxTitle), Title: cleanText(raw.Title, maxTitle),
		EnclosureURL: cleanURL(enclosure.URL), EnclosureType: enclosureType(enclosure.Type),
		Description: plainText(itemDescription(raw, &episode), maxDescription), Size: max(enclosure.Length, 0),
		Duration: 0, Image: firstImage(episode.Image, raw.Image.URL),
	}

	if item.GUID == "" {
		item.GUID = cleanText(item.EnclosureURL, maxTitle)
	}

	if item.Title == "" {
		item.Title = cleanText(fileTitle(item.EnclosureURL), maxTitle)
	}

	if episode.Duration <= maxDuration {
		item.Duration = episode.Duration
	}

	return item, true
}

// audioEnclosure returns an item's first enclosure of audio gofi fetches. Its media type is audio,
// or its type says nothing and its file is audio by its extension.
//
// Parameters:
//   - enclosures: the item's enclosures.
//
// Returns:
//   - *gofeed.Enclosure: the enclosure.
//   - bool: false when the item has none.
func audioEnclosure(enclosures []gofeed.Enclosure) (*gofeed.Enclosure, bool) {
	for i := range enclosures {
		enclosure := &enclosures[i]

		if cleanURL(enclosure.URL) == "" {
			continue
		}

		if audioKind(enclosureType(enclosure.Type), enclosure.URL) {
			return enclosure, true
		}
	}

	return nil, false
}

// audioKind reports whether an enclosure is audio, as its media type says or, when it says nothing,
// its file extension.
//
// Parameters:
//   - kind: the enclosure's media type, without parameters and in lower case.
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

// audioFile reports whether an address has the extension of an audio file.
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

// itemDescription returns an item's iTunes summary, else its description, else its content.
//
// Parameters:
//   - item: the item.
//   - episode: its iTunes tags.
//
// Returns:
//   - string: the description, as HTML or plain text.
func itemDescription(item *gofeed.Item, episode *itunes.Item) string {
	if episode.Summary != "" {
		return episode.Summary
	}

	if item.Description != "" {
		return item.Description
	}

	return item.Content
}

// itemTime returns when an item came out, which is its publication date or else its update date.
//
// Parameters:
//   - item: the item.
//
// Returns:
//   - [time.Time]: the time, or the zero time when the feed gives neither.
func itemTime(item *gofeed.Item) time.Time {
	if !item.Published.IsZero() {
		return item.Published
	}

	return item.Updated
}
