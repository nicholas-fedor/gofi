// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package browsers finds the browsers on this computer that the YouTube source reads cookies from,
// with their profiles.
//
// It also writes a browser and profile the way yt-dlp's --cookies-from-browser option takes them.
// It reads only the browsers' profile lists and never their cookies. The cookies pass from the
// browser to yt-dlp without going through gofi.
package browsers
