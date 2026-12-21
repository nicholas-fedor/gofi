// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package results is the list of matches under the Search view's title.
//
// The matches are grouped by the source that found them, each group under a header with the
// source's status.
//
// A search of every source cuts each group to fit the panel, and a search of one source shows every
// match and scrolls. The list keeps a cursor on one match as answers arrive, and it draws the
// groups, their kinds, and their matches with the favorites marked.
package results
