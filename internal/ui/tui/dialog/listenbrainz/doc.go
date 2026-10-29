// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package listenbrainz holds the Link ListenBrainz dialog of the Settings view's Scrobbling
// section. It asks for the user token, masked. The linker the TUI hands it checks and stores the
// token outside the update loop. A linked service comes back as a [signin.LinkedMsg].
package listenbrainz
