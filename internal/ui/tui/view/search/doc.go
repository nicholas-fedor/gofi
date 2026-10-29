// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package search is the Search view: the query typed into the header's search box, its scope,
// and the matches every source in scope found. The matches are grouped by source with each
// group's status. A query asks each source on its own once typing pauses, through the asker its
// caller gives, so a slow source never holds up the others. Each answer sets its source's status
// in the source set. A find is a search scoped to one source that asks it for one kind of match.
// The view's keys and clicks move the cursor and change the scope. They also play a track or add
// it to the queue through the playback controller. Playing or queueing an album or a playlist,
// opening an artist's albums, and closing the view ask the caller by message. The caller draws
// the header around the search box and marks the favorites through the predicates it gives Draw.
// It also keeps the favorite and add to playlist keys.
package search
