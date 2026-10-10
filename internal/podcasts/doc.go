// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package podcasts keeps the podcasts the user subscribed to and their episodes. It fetches each
// podcast's RSS or Atom feed, with its iTunes tags, asking the server only for a feed that
// changed since the last fetch, and records each episode with how far the user played it, so an
// episode resumes where it stopped. It reads and writes OPML subscription lists, and refreshes
// the feeds on a timer while gofi runs. Feeds are untrusted, so their text is cleaned and
// bounded before it is stored.
//
// A private feed, whose address carries credentials in its user info, its query string or its
// path, keeps its full address in the secrets store, one item per podcast, and the database
// keeps only the address without them. The database keeps no other address from such a feed,
// of its episodes' audio or of its cover art: the library finds them in the feed itself and
// keeps them in memory. When no secrets store is available, private feeds are refused, never
// kept in the database instead. Rows that still hold such an address move to the secrets store
// once it is available, with the database file rewritten so the old values leave it. Failures
// show a private feed's address without its credentials.
package podcasts
