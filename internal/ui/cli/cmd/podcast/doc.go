// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package podcast holds the podcast command, which adds, lists, refreshes, plays and removes
// podcasts, and imports and exports their OPML subscription lists. While gofi runs, the changes
// and podcast play go through it over its socket, which a private feed's URL never crosses, so a
// private feed is added while gofi is closed, with its URL kept in the secrets store.
package podcast
