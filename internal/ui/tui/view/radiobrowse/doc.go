// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package radiobrowse is Browse, the Radio view's finder of stations in radio-browser.info: a
// search field, the tag, country, language and codec filters and the sort, each with a picker
// whose menu lists its choices, and the stations the query finds, which load page by page as the
// cursor moves. Its keys and clicks play a station, noting its directory ID so its start tells the
// directory, and add one to the stations the user keeps. It shows in the Radio panel's place while
// it is open, and keeps its search, its filters and its stations while it is closed. The caller
// opens it, closes it on esc, and marks a station a favorite, which needs the stations' store.
package radiobrowse
