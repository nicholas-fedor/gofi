// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package e2eenv

// variables lists every variable the end-to-end build reads.
//
// Returns:
//   - []string: the variables' names.
func variables() []string {
	return []string{ListenBrainzEnv, LastfmEnv, PlexTVEnv, RadioBrowserEnv, GoogleEnv, YouTubeEnv, SoundCloudEnv}
}
