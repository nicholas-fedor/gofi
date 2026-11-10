// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package search asks sources for the artists, albums and tracks that match a query.
//
// A search asks each source on its own. [Targets] picks the sources to ask, either every source
// that is in search or the one source a search is scoped to. [Compare] orders the sources as
// their answers show, Local first. [Limit] picks [LimitAll] or [LimitOne] to bound the matches
// asked of each source, by whether the search asks every source or one. [Ask] asks one source
// within its own timeout and reports how long it took. An [Answer] tells its [Status], and
// [Answer.ReportsStatus] tells whether it says if its source is up. Callers run one Ask per
// source at once and group the answers by source. So a slow or unreachable source times out
// alone and never holds up the answers of the others.
package search
