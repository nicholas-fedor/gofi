// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package search is the Search view. It has the query typed into the header's search box, its
// scope, and the matches every source in scope found. The matches are grouped by source with each
// group's status.
//
// A query asks each source on its own once typing pauses, through the asker its caller gives or
// each source's searcher, so a slow source never holds up the others. Each answer sets its source's
// status in the source set.
//
// A find is a search of one source for one kind of match.
//
// The view's keys and clicks move the cursor and change the scope. They also play a track, an
// album, or a playlist, or add it to the queue, through the player.
//
// It loads an album's or a playlist's tracks from its own source. Opening an artist's albums is a
// request the view sends the caller as a message.
//
// Esc closes the view itself, and the caller reads that it no longer shows.
//
// The caller draws the header around the search box and marks the favorites through the draw's
// frame. It also keeps the favorite and add to playlist keys, which act on the view's focused row.
package search
