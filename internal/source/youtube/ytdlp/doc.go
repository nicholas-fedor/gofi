// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ytdlp runs the user's yt-dlp.
//
// That is the only program besides ffmpeg that gofi starts. Each run is bound to its context, never
// goes through a shell, and is waited for.
//
// Each error identifies the kind of failure yt-dlp reported, such as a video that needs a sign-in,
// with every link cut to its host. The refusals of YouTube that yt-dlp repeats are those of the
// refusal package. [Runner.Probe] reports how yt-dlp and the JavaScript runtimes are doing.
package ytdlp
