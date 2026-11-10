// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package subsonictest serves a fake Subsonic server, such as Navidrome, for tests. [Fake] holds
// fixture albums as real audio. It signs in with a token or an API key, transcodes when asked to
// and records the scrobbles. Its own tests run gofi's Subsonic client against it. [Catalog]
// holds numbered albums for the driver's unit tests. [NewServer] checks credentials as a
// Subsonic server does and hands the rest to the test, and [NewTokenServer] takes a sign-in.
package subsonictest
