// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package browsers finds the browsers on this computer that the YouTube source reads cookies
// from, and their profiles, and names a browser profile as yt-dlp's --cookies-from-browser
// option takes it. It reads only the browsers' profile lists, never their cookies, which pass
// from the browser to yt-dlp without going through gofi.
package browsers
