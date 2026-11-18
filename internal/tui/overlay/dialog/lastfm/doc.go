// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package lastfm declares the Link Last.fm dialog of the Settings view's Scrobbling section, which
// the account dialog runs. It asks for the user's own API key and shared secret, masked. Then it
// shows the page where the user allows gofi while the sign-in waits for it. Last, it shows the
// account it linked. Its calls run outside the update loop through the linker the TUI hands it. A
// linked account comes back as an [ask.LinkedMsg].
package lastfm
