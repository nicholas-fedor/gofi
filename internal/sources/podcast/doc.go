// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package podcast plays the episodes of the podcasts the user subscribed to, from their
// enclosure addresses, through the same read-ahead as a media server's songs, and opens an MP3,
// FLAC or WAV episode partway through by byte ranges, for a seek or a resume. It lists the
// podcasts as albums and their episodes as tracks, newest first, and searches their titles in
// the database, as the local files are searched.
package podcast
