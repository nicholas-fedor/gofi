// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package lastfm declares the Link Last.fm dialog of the Settings view's Scrobbling section.
//
// The account dialog runs it, and it asks for the user's own API key and shared secret, which is
// masked.
//
// Then it shows the page where the user allows gofi while the sign-in waits for it, and last, the
// account it linked.
//
// Its calls run outside the update loop through the linker the TUI hands it. A linked account comes
// back as an [ask.LinkedMsg].
package lastfm
