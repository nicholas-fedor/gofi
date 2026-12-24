// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package innertube reads YouTube through the internal API that YouTube's own pages and apps call,
// as an anonymous viewer.
//
// One request answers what yt-dlp takes seconds to start for. It reads these:
//   - the videos and the playlists a search finds.
//   - the videos of a playlist, a YouTube Music album, or a mix.
//   - a video's details, with a YouTube Music song's artists, album, and year.
//   - the addresses of a video's audio.
//
// YouTube documents none of this API and changes it without notice. The package declares only the
// fields gofi reads. An answer without them is an error rather than an empty result, so the caller
// can turn to yt-dlp.
//
// It sends no cookie and no credential. Every request goes to YouTube's own address over https. A
// media address is signed, and no error includes one.
package innertube
