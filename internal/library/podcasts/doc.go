// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package podcasts keeps the podcasts the user subscribed to and their episodes.
//
// It fetches each podcast's feed through package feed, only when it changed since the last fetch,
// and on a timer while gofi runs. It records each episode with how far the user played it, which is
// where the episode resumes. It imports the feeds of OPML subscription lists and gives the feeds a
// list exports.
//
// A private feed's address has credentials in its user info, its query string, or its path. Such a
// feed keeps its full address in the secrets store, one item per podcast.
//
// The database keeps only the address without the credentials. The database also keeps no address
// of the episodes' audio or the cover art. The library finds them in the feed itself and keeps them
// in memory.
//
// When no secrets store is available, private feeds are refused and never kept in the database
// instead. Rows that still hold such an address move to the secrets store once it is available. The
// database file is then rewritten so the old values leave it.
//
// Failures show a private feed's address without its credentials.
package podcasts
