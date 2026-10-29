// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package podcast plays the episodes of the podcasts the user subscribed to. It reads them
// through the same read-ahead as a media server's songs. For a seek or a resume, it opens an MP3,
// FLAC or WAV episode partway through by byte ranges. A public feed's episode plays from the
// enclosure address its row keeps. A private feed's row keeps none, so the podcasts library finds
// the address by the episode's GUID in the feed itself. The source fetches it with a client that
// passes it to no other server and shows only its scheme and host in a failure.
//
// The running gofi registers the source for playback, which gofi podcast play and the queue
// reach. The source can also list the podcasts as albums and their episodes as tracks, newest
// first. It can search their titles in the database too. The TUI's views do not show it, so no
// view lists or searches the podcasts.
package podcast
