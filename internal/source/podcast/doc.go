// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package podcast plays the episodes of the podcasts the user subscribed to, through the same
// read-ahead as a media server's songs, and opens an MP3, FLAC or WAV episode partway through by
// byte ranges, for a seek or a resume. A public feed's episode plays from the enclosure address
// its row keeps. A private feed's row keeps none, so the podcasts library finds the address by
// the episode's GUID in the feed itself, and the source fetches it with a client that passes it
// to no other server and shows only its scheme and host in a failure.
//
// The running gofi registers the source for playback, which gofi podcast play and the queue
// reach. The source can also list the podcasts as albums and their episodes as tracks, newest
// first, and search their titles in the database, but the TUI's views do not show it, so no view
// lists or searches the podcasts.
package podcast
