// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package podcast plays the episodes of the podcasts the user subscribed to. It reads them through
// the same read-ahead as a media server's songs. For a seek or a resume, it opens an MP3, FLAC,
// WAV, WebM or fragmented MP4 episode partway through by byte ranges. A public feed's episode
// plays from the enclosure address its row keeps. A private feed's row keeps none. The podcasts
// library finds that address by the episode's GUID in the feed itself. The source fetches it with
// a client that passes it to no other server and shows only its scheme and host in a failure.
//
// The running gofi registers the source for playback. The "gofi podcast play" command and the
// queue play episodes through it. The source only opens episodes. The podcasts library lists the
// podcasts and their episodes.
package podcast
