// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package radio is the Radio view. It lists the internet radio stations the user added, the
// favorites first.
//
// Each row shows the stream's genre, codec, bitrate, country, and what decodes it.
//
// While a station plays, the NOW STREAMING block below the list shows its stream title and how long
// ago the title changed.
//
// Its keys and clicks move the cursor. They play a station or add it to the queue through the
// playback controller.
//
// Its keys and the buttons in the panel's top border ask the caller to open the station dialogs, by
// message.
//
// Browse, the view's finder of stations in radio-browser.info, shows in the list's place while it
// is open, and is the subpackage browse.
package radio
