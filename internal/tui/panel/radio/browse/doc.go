// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package browse is Browse, the Radio view's finder of stations in radio-browser.info, which
// shows in the Radio list's place while it is open. It shows:
//   - a search field.
//   - the tag, country, language and codec filters and the sort, each with a picker whose menu
//     lists its choices.
//   - the stations the query finds, which load page by page as the cursor moves.
//
// Its keys and clicks play a station and add one to the stations the user keeps. A play notes
// the station's directory ID, which lets its start be counted in the directory. Browse keeps its
// search, its filters and its stations while it is closed. The station under its cursor is the
// row the shared keys act on, which is how the favorite key marks it.
//
// What the filter row and its menu choose is the subpackage filters.
package browse
