// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package links holds YouTube's addresses and the rules of its links and refs.
//
// It reads what a YouTube or YouTube Music link names, builds the pages yt-dlp reads a video or a
// playlist from, and readies a search query. It runs nothing and sends nothing, so a frontend can
// tell a link from a file path without a driver.
package links
