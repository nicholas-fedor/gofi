// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtubetest

import (
	"encoding/json"
	"fmt"
)

// The keys and values of yt-dlp's info dictionaries that the fake's answers repeat.
const (
	// infoType is the key of an entry's type.
	infoType = "_type"
	// infoURL is the key of an entry's page or media, and the type of a flat entry.
	infoURL = "url"
	// infoPlaylist is the type of a listing, such as a search's.
	infoPlaylist = "playlist"
	// infoTitle is the key of an entry's title.
	infoTitle = "title"
	// playlistVideos is how many videos the fake playlist holds.
	playlistVideos = 2
)

// fakeYtdlp is the fake yt-dlp, a POSIX shell script that answers by the arguments it gets. Its
// verbs are what it prints for:
//   - a search.
//   - a resolve.
//   - the second video's metadata.
//   - the playlist search.
//   - the listing of the signed-in user's playlists.
//   - the listings of the playlist and of Watch later.
//
// It prints an empty listing for the lookup of a playlist's thumbnail. It finds a resolve by the
// start of gofi's media template. Each run first appends its arguments to yt-dlp-argv in HOME, one
// line a run with each argument ended by the byte 0x1f. It does so in one write. That keeps the
// lines of concurrent runs apart.
const fakeYtdlp = `#!/bin/sh
# A fake yt-dlp for gofi's end-to-end tests: it answers the runs gofi makes and reaches nothing.
args="$*"
if [ -n "$HOME" ]; then
	line=$(printf '%%s\037' "$@")
	printf '%%s\n' "$line" >> "$HOME/` + ytdlpArgvFile + `"
fi
case "$args" in
*--version*)
	echo %[7]s
	;;
*--playlist-end*)
	echo '{"_type": "playlist", "entries": []}'
	;;
*ytsearch*)
	cat <<'JSON'
%[1]s
JSON
	;;
*search_query*)
	cat <<'JSON'
%[4]s
JSON
	;;
*feed/playlists*)
	cat <<'JSON'
%[6]s
JSON
	;;
*'"video":%%(.{id'*)
	cat <<'JSON'
%[2]s
JSON
	;;
*` + YouTubeSecond + `*)
	cat <<'JSON'
%[3]s
JSON
	;;
*list=` + youtubePlaylist + `*|*list=` + YouTubeWatchLater + `*)
	cat <<'JSON'
%[5]s
JSON
	;;
*)
	echo "ERROR: the fake yt-dlp has no answer for: $args" >&2
	exit 2
	;;
esac
`

// fakeDeno is the fake Deno, the JavaScript runtime yt-dlp prefers, which gofi asks for its version.
const fakeDeno = `#!/bin/sh
echo "deno 2.9.7 (stable, release, x86_64-unknown-linux-gnu)"
`

// script returns the fake yt-dlp, whose answers are what the real one prints:
//   - a flat search.
//   - a resolve through gofi's media template.
//   - a video's metadata.
//   - a flat playlist search.
//   - a flat playlist listing.
//   - the flat listing of the signed-in user's playlists, which has the playlist and Watch later.
//
// Returns:
//   - string: the script.
//   - error: the encoding failure.
func (y *Fake) script() (string, error) {
	video := func(id, title, channel string) map[string]any {
		return map[string]any{
			infoType: infoURL, "ie_key": "Youtube", "id": id, infoURL: "https://www.youtube.com/watch?v=" + id,
			infoTitle: title, "duration": youtubeLength, "channel": channel, "uploader": channel,
		}
	}

	search := map[string]any{
		infoType: infoPlaylist, "id": "fake drive",
		"entries": []any{
			video(YouTubeFirst, YouTubeFirstTitle, "E2E Band - Topic"),
			video(YouTubeSecond, YouTubeSecondTitle, "E2E Band"),
		},
	}

	resolve := map[string]any{
		"video": map[string]any{
			"id": YouTubeFirst, infoTitle: YouTubeFirstTitle, "extractor": "youtube", "extractor_key": "Youtube",
			"webpage_url": "https://www.youtube.com/watch?v=" + YouTubeFirst, "is_live": false,
		},
		"format": map[string]any{
			"format_id": "251", infoURL: y.mediaURL(), "ext": "webm",
			"acodec": "opus", "container": "webm_dash", "protocol": "http", "filesize": len(y.media.data),
			"duration": youtubeLength, "http_headers": map[string]string{"User-Agent": "gofi-e2e"},
			"downloader_options": map[string]int{"http_chunk_size": youtubeChunk},
		},
	}

	second := map[string]any{
		"id": YouTubeSecond, infoTitle: YouTubeSecondTitle, "channel": "E2E Band", "duration": youtubeLength,
	}

	playlists, feed := playlistAnswers()

	listing := map[string]any{
		infoType: infoPlaylist, "id": youtubePlaylist, infoTitle: YouTubePlaylistTitle, "channel": "E2E Band",
		"entries": []any{
			video(YouTubeFirst, YouTubeFirstTitle, "E2E Band - Topic"),
			video(YouTubeSecond, YouTubeSecondTitle, "E2E Band"),
		},
	}

	replies := []any{search, resolve, second, playlists, listing, feed}
	answers := make([]any, 0, len(replies))

	for _, answer := range replies {
		data, err := json.Marshal(answer)
		if err != nil {
			return "", fmt.Errorf("encode the fake's answers: %w", err)
		}

		answers = append(answers, string(data))
	}

	return fmt.Sprintf(fakeYtdlp, append(answers, y.version)...), nil
}

// playlistAnswers returns the fake's flat listings of playlists. The playlist search finds the
// playlist, and the listing of the signed-in user's playlists has the playlist and Watch later.
//
// Returns:
//   - search: the playlist search.
//   - feed: the user's playlists.
//
//nolint:nonamedreturns // Same-type returns need names.
func playlistAnswers() (search, feed map[string]any) {
	roadTrip := map[string]any{
		infoType: infoURL, "ie_key": "YoutubeTab", "id": youtubePlaylist,
		infoURL: "https://www.youtube.com/playlist?list=" + youtubePlaylist, infoTitle: YouTubePlaylistTitle,
		"channel": "E2E Band", "playlist_count": playlistVideos,
	}

	watchLater := map[string]any{
		infoType: infoURL, "ie_key": "YoutubeTab", "id": YouTubeWatchLater,
		infoURL: "https://www.youtube.com/playlist?list=" + YouTubeWatchLater, infoTitle: "Watch later",
		"playlist_count": playlistVideos,
	}

	search = map[string]any{infoType: infoPlaylist, "id": "fake drive", "entries": []any{roadTrip}}
	feed = map[string]any{
		infoType: infoPlaylist, "id": "playlists", infoTitle: "Playlists", "entries": []any{roadTrip, watchLater},
	}

	return search, feed
}
