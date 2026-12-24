// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package refusal reads why YouTube does not play a video or list a playlist, from the reason it
// gives in words or from the HTTP status of its answer.
//
// YouTube's own answer holds the reason, and yt-dlp repeats it in its messages.
package refusal
