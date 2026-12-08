// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package youtube is the form of the account dialogs that add and edit a YouTube source.
//
// It checks yt-dlp and finds the browsers yt-dlp reads cookies from. The user checks Browser
// cookies and Google account on their own, and the form has its dialog make the add or the save
// that follows, as a [Request]. The dialog shows the form through a [Host] it shares with it.
package youtube
