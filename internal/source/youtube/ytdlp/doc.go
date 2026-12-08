// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ytdlp runs the user's yt-dlp, the only program besides ffmpeg that gofi starts. Each
// run is bound to its context and never goes through a shell. Every run is waited for. Each
// error identifies the kind of failure yt-dlp reported, such as a video that needs a sign-in,
// with every link cut to its host. [Probe] reports the yt-dlp, yt-dlp-ejs and JavaScript
// runtimes gofi doctor shows.
package ytdlp
