// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package radio is the Radio view. It lists the internet radio stations the user added, the
// favorites first. Each row shows the stream's genre, codec, bitrate, country and what decodes
// it. While a station plays, the NOW STREAMING block below the list shows its stream title and
// how long ago the title changed. Its keys and clicks move the cursor. They play a station or
// add it to the queue through the playback controller. Its keys and the buttons in the panel's
// top border ask the caller to open the station dialogs, by message.
//
// Browse, the view's finder of stations in radio-browser.info, shows in the list's place while it
// is open. It shows:
//   - a search field.
//   - the tag, country, language and codec filters and the sort, each with a picker whose menu
//     lists its choices.
//   - the stations the query finds, which load page by page as the cursor moves.
//
// Its keys and clicks play a station and add one to the stations the user keeps. A play notes
// the station's directory ID, so its start tells the directory. Browse keeps its search, its
// filters and its stations while it is closed. The station under its cursor is the row the
// shared keys act on, so the favorite key marks it.
package radio
