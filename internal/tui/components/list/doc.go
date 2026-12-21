// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package list is the paged list the browsing views share.
//
// That is a listing of one source under one generation. It asks for its pages as the cursor nears
// them, takes in the pages that come back for it, and drops the rest. It moves and scrolls its
// cursor, and it lays out its visible rows with the rows that stand for what has not loaded.
package list
