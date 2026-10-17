// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package scrobble holds the scrobble command, which links gofi to ListenBrainz and Last.fm, and
// reports what each service is linked to and how many plays wait for it. Credentials are read
// from the terminal without echo and go only to the secrets store.
package scrobble
