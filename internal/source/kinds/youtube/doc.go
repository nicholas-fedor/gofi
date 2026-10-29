// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package youtube is the YouTube kind's contract: what its driver and the frontends share. It
// holds the sign-in methods and edit fields by name, how a YouTube source records the way it
// signs in, and what yt-dlp and its runtimes are as a probe finds them. The driver in
// internal/source/youtube reads and records through it, and a frontend reads it without the
// driver.
package youtube
