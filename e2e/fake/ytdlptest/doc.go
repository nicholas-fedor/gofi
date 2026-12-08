// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package ytdlptest provides a fake yt-dlp for tests. A [Fake]'s runner starts the test binary
// itself, which [AnswerRun] turns into the fake. The fake records each run's arguments and
// answers by the first [Rule] its arguments match. A test that uses the fake never runs the real
// yt-dlp or connects to YouTube.
package ytdlptest
