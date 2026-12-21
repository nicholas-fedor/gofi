// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package listenbrainz declares the Link ListenBrainz dialog of the Settings view's Scrobbling
// section.
//
// The account dialog runs it, and it asks for the user token, masked, which the linker the TUI
// hands it checks and stores outside the update loop. A linked service comes back as an
// [ask.LinkedMsg].
package listenbrainz
