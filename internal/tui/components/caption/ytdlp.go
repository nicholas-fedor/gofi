// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package caption

import "github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"

// YtdlpLabel names yt-dlp on the YouTube cards and in the YouTube dialogs.
const YtdlpLabel = "yt-dlp"

// YtdlpTrouble words what is wrong with yt-dlp. A source's card and the YouTube dialogs show the same words.
//
// Parameters:
//   - tools: what a look at yt-dlp found.
//
// Returns:
//   - string: such as out of date or bun 1.4.2 too new, or "" for a yt-dlp that has shown no trouble.
func YtdlpTrouble(tools *toolchain.Toolchain) string {
	switch tools.Health() {
	case toolchain.Missing:
		return "not found"
	case toolchain.Failed:
		return "failed"
	case toolchain.NoRuntime:
		return "no JS runtime"
	case toolchain.Outdated:
		return "out of date"
	case toolchain.RuntimeTooNew:
		return tools.Runtime().String() + " too new"
	default:
		return ""
	}
}
