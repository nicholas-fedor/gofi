// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package subsonictest serves a fake Subsonic server, such as Navidrome, for tests. [Fake] holds
// fixture albums as real audio. It signs in with a token or an API key, transcodes when asked to
// and records the scrobbles. Its own tests run gofi's Subsonic client against it.
package subsonictest
