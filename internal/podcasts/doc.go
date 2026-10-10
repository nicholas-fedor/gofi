// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package podcasts keeps the podcasts the user subscribed to and their episodes. It fetches each
// podcast's RSS or Atom feed, with its iTunes tags, asking the server only for a feed that
// changed since the last fetch, and records each episode with how far the user played it, so an
// episode resumes where it stopped. It reads and writes OPML subscription lists, and refreshes
// the feeds on a timer while gofi runs. Feeds are untrusted, so their text is cleaned and
// bounded before it is stored, and their addresses, which can carry a private feed's token, are
// redacted in errors.
package podcasts
