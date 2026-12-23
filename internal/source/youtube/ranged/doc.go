// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ranged fetches a YouTube video's audio file itself, in ranges of at most 10 MiB, from the
// signed media URL a resolve gave.
//
// Each range is one request without cookies, with the format's own request headers. A stream asks
// again from where it stopped when a connection drops or sends nothing for 20 seconds.
//
// YouTube may refuse a new URL for its first seconds. A range is then asked for again until the time
// that yt-dlp gave for the URL.
//
// When YouTube refuses the URL as expired, the stream renews it through the resolver and reads on
// from the same byte. Of the media URL, an error includes the host at most.
package ranged
