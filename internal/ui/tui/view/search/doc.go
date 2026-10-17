// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package search is the Search view: the query typed into the header's search box, its scope,
// and the matches every source in scope found, grouped by source with each group's status. A
// query asks each source on its own once typing pauses, through the asker its caller gives, so a
// slow source never holds up the others, and each answer sets its source's status in the source
// set. A find is a search scoped to one source that asks it for one kind of match. Its keys and
// clicks move the cursor, change the scope, and play a track or add it to the queue through the
// playback controller. Playing or queueing an album or a playlist, opening an artist's albums,
// and closing the view ask the caller by message. The caller draws the header around the search
// box, marks the favorites through the predicates it gives Draw, and keeps the favorite and add
// to playlist keys.
package search
