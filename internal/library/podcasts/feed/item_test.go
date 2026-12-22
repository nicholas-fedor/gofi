// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package feed

import (
	"strings"
	"testing"
	"time"

	"github.com/mmcdole/gofeed/v2"
	"github.com/mmcdole/gofeed/v2/ext/itunes"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestItemDuration covers the iTunes durations feeds give. Seconds, with or without a fraction,
// and clocks of minutes or hours read, and these are unknown:
//   - text.
//   - negative parts.
//   - fractions before the seconds.
//   - too many parts.
//   - lengths past any episode's, even past the longest Duration.
//   - NaN and infinities.
func TestItemDuration(t *testing.T) {
	t.Parallel()

	tests := []struct {
		// raw is the duration as the feed gives it.
		raw string
		// want is the duration read.
		want time.Duration
	}{
		{raw: "3723", want: time.Hour + 2*time.Minute + 3*time.Second},
		{raw: "90.5", want: 90500 * time.Millisecond},
		{raw: "62:03", want: 62*time.Minute + 3*time.Second},
		{raw: " 1:02:03 ", want: time.Hour + 2*time.Minute + 3*time.Second},
		{raw: "01:02:03.250", want: time.Hour + 2*time.Minute + 3250*time.Millisecond},
		{raw: "", want: 0},
		{raw: "an hour", want: 0},
		{raw: "-5", want: 0},
		{raw: "1.5:00", want: 0},
		{raw: "1:2:3:4", want: 0},
		{raw: "9999999", want: 0},
		{raw: "1e30", want: 0},
		{raw: "9223372036854775808:00", want: 0},
		{raw: "NaN", want: 0},
		{raw: "Inf", want: 0},
		{raw: "NaN:00", want: 0},
		{raw: "0", want: 0},
	}

	for _, tt := range tests {
		t.Run(tt.raw, func(t *testing.T) {
			t.Parallel()

			parsed, err := parse(strings.NewReader(`<rss xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel>
				<item><itunes:duration>` + tt.raw + `</itunes:duration>
				<enclosure url="https://cdn.example/a.mp3" type="audio/mpeg"/></item></channel></rss>`))
			require.NoError(t, err)
			require.Len(t, parsed.Items, 1)
			assert.Equal(t, tt.want, parsed.Items[0].Duration)
		})
	}
}

// TestAudioEnclosure covers picking an item's audio. It is the first enclosure with an audio type,
// or without a type and with an audio file name. It is never an enclosure of video, of another
// scheme, or missing.
func TestAudioEnclosure(t *testing.T) {
	t.Parallel()

	video := gofeed.Enclosure{URL: "https://cdn.example/a.mp4", Type: "video/mp4"}
	octet := gofeed.Enclosure{URL: "https://cdn.example/b.MP3?x=1", Type: "application/octet-stream"}
	audio := gofeed.Enclosure{URL: "https://cdn.example/c", Type: "audio/mpeg; charset=binary"}
	page := gofeed.Enclosure{URL: "https://cdn.example/d.html", Type: ""}

	got, ok := audioEnclosure([]gofeed.Enclosure{{}, video, octet, audio})
	assert.True(t, ok)
	assert.Equal(t, octet, *got)

	got, ok = audioEnclosure([]gofeed.Enclosure{video, audio})
	assert.True(t, ok)
	assert.Equal(t, audio, *got)

	_, ok = audioEnclosure([]gofeed.Enclosure{video, page})
	assert.False(t, ok)

	assert.Equal(t, "audio/mpeg", enclosureType("Audio/MPEG; charset=binary"))
	assert.Empty(t, enclosureType(";;"))
	assert.False(t, audioFile("http://[::1"))
	assert.Empty(t, fileTitle("http://[::1"))
	assert.Equal(t, "ep-1", fileTitle("https://cdn.example/files/ep-1.mp3?token=x"))
}

// TestItemTime covers an item's date, which is its publication date, else its update date, else
// none.
func TestItemTime(t *testing.T) {
	t.Parallel()

	published := time.Date(2026, time.October, 1, 0, 0, 0, 0, time.UTC)
	updated := published.Add(time.Hour)

	assert.Equal(t, published, itemTime(&gofeed.Item{Published: published, Updated: updated}))
	assert.Equal(t, updated, itemTime(&gofeed.Item{Updated: updated}))
	assert.True(t, itemTime(&gofeed.Item{}).IsZero())
	assert.Equal(t, "content", itemDescription(&gofeed.Item{Content: "content"}, &itunes.Item{}))
}

// TestItemImage covers an episode's own image. The iTunes image comes first, then the media tags and
// an image enclosure. A picture in the show notes is never taken, and nor is an address gofi does not
// fetch.
func TestItemImage(t *testing.T) {
	t.Parallel()

	// tests maps each case to an item's tags beside its audio and the image it gives.
	tests := map[string]struct {
		tags string
		want string
	}{
		"none":   {tags: "", want: ""},
		"itunes": {tags: `<itunes:image href="https://cdn.example/1.jpg"/>`, want: "https://cdn.example/1.jpg"},
		"itunes before media": {
			tags: `<media:thumbnail url="https://cdn.example/2.jpg"/><itunes:image href="https://cdn.example/1.jpg"/>`,
			want: "https://cdn.example/1.jpg",
		},
		"media thumbnail": {
			tags: `<media:thumbnail url="https://cdn.example/2.jpg"/>`, want: "https://cdn.example/2.jpg",
		},
		"image enclosure": {
			tags: `<enclosure url="https://cdn.example/3.png" type="image/png"/>`, want: "https://cdn.example/3.png",
		},
		"show notes": {
			tags: `<description><![CDATA[<img src="https://ads.example/pixel.gif">]]></description>`, want: "",
		},
		"not fetched": {tags: `<itunes:image href="file:///etc/passwd"/>`, want: ""},
	}

	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			parsed, err := parse(strings.NewReader(`<rss version="2.0" xmlns:media="http://search.yahoo.com/mrss/"
				xmlns:itunes="http://www.itunes.com/dtds/podcast-1.0.dtd"><channel><title>Show</title><item>
				<enclosure url="https://cdn.example/a.mp3" type="audio/mpeg"/>` + tt.tags + `</item></channel></rss>`))
			require.NoError(t, err)
			require.Len(t, parsed.Items, 1)
			assert.Equal(t, tt.want, parsed.Items[0].Image)
		})
	}
}
