// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package youtubetest fakes what gofi's YouTube source reaches. [API] answers YouTube's internal API,
// and [Media] serves the audio. [Fake] is both in one server for the end-to-end tests, beside a yt-dlp
// on the PATH that prints its output from fixtures.
package youtubetest
