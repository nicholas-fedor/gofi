// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package lastfm holds the Link Last.fm dialog of the Settings view's Scrobbling section: the
// user's own API key and shared secret, masked, then the page where the user allows gofi while
// the sign-in waits for it, and the account it linked. Its calls run outside the update loop
// through the linker the TUI hands it, and a linked account comes back as a
// [signin.LinkedMsg].
package lastfm
