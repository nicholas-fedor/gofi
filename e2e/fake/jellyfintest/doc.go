// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package jellyfintest serves a fake Jellyfin server for tests. [Fake] holds fixture albums. It
// signs in with a password, or through Quick Connect once the test approves the code. Its own
// tests run gofi's Jellyfin client against it. [Catalog] holds numbered albums for the driver's
// unit tests. [NewServer] checks credentials as Jellyfin does and hands the rest to the test, and
// [NewSignIn] takes a sign-in.
package jellyfintest
