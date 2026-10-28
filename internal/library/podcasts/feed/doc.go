// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package feed fetches and reads podcast feeds and OPML subscription lists. It fetches an RSS or
// Atom feed with its iTunes tags, asking the server only for a feed that changed since the last
// fetch, and reads the podcast and the episodes with audio from it. Feeds and lists are
// untrusted, so their size is bounded before they are parsed, and their text is cleaned and
// bounded before anything shows or stores it.
package feed
