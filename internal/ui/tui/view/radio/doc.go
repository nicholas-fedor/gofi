// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package radio is the Radio view: the internet radio stations the user added, the favorites
// first, with each stream's genre, codec, bitrate, country and what decodes it, and below them the
// NOW STREAMING block while a station plays, with its stream title and how long ago the title
// changed. Its keys and clicks move the cursor and play a station or add it to the queue through
// the playback controller. Its keys and the buttons in the panel's top border ask the caller to
// open the station dialogs and Browse, by message. Browse's station rows draw with the row styles
// and the marker of this package.
package radio
