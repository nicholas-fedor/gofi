// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package kind

import (
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp/toolchain"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/account/youtube"
	signindialog "github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/signin"
	"github.com/nicholas-fedor/gofi/internal/tui/overlay/dialog/status"
)

// Copy of the YouTube dialogs, from their boards and in their voice.
const (
	// youTubeTitle is the title of the dialog that adds a YouTube source.
	youTubeTitle = "Add YouTube"
	// noYtdlpCopy says yt-dlp is not on the PATH.
	noYtdlpCopy = "yt-dlp not found"
	// badProfileCopy is the status line of a profile yt-dlp cannot read.
	badProfileCopy = "The profile cannot start with - or hold ::"
	// badClientCopy is the status line of an OAuth client Google refuses.
	badClientCopy = "Wrong client, or not the TVs and Limited Input type"
	// googleDeniedCopy is the status line of a sign-in the user refused in the Google account.
	googleDeniedCopy = "The Google account denied access"
	// apiDisabledCopy is the status line of a project without the YouTube Data API.
	apiDisabledCopy = "Enable the YouTube Data API v3 in the Cloud project"
	// quotaCopy is the status line of a project over its YouTube Data API quota.
	quotaCopy = "The Cloud project used up its YouTube quota for today"
)

// youTube returns the declaration of the YouTube dialogs.
//
// Its add and edit show the YouTube form. That form signs in through browser cookies, a Google
// account, both, or neither.
//
// Google's code shows alone, under the line that shows the device page the kind declares. Signing
// in to a source's Google account again shows the code the same way, titled Sign in to and the
// source's name. The dialogs word the failures of yt-dlp, of a browser profile, and of Google in
// their own copy.
//
// Returns:
//   - Kind: the declaration.
func youTube() Kind {
	return Kind{
		Name: accounts.KindYouTube, Label: "",
		Title: youTubeTitle, Action: "", Busy: "", LinkedAs: "", Relink: "", Width: signindialog.CodeWidth, Rows: 0,
		TitlesSignIn: true, EnterActs: false, Intro: nil, Header: nil, Decl: undeclared(accounts.KindYouTube),
		NewForm: youtube.New,
		Methods: []Method{{
			Name: signin.MethodGoogle, Switch: "", BesideTest: false, Fields: nil, Paste: nil, Page: nil,
			Code: &Code{
				Label: "", Waiting: signindialog.WaitingCopy, LabelRow: signindialog.CodeRow - 1,
				StatusRow: signindialog.CodeStatusRow, Link: "", Choose: "",
				Intro: signindialog.GoToCopy, Padding: signindialog.TextCodePadding,
			},
		}},
		Failures: []Failure{
			{
				Is: toolchain.ErrNoYtdlp, Keeps: false,
				Text: noYtdlpCopy + style.Separator + signindialog.SeeDoctorCopy,
			},
			{Is: browsers.ErrBadProfile, Text: badProfileCopy, Keeps: false},
			{Is: signin.ErrInvalidClient, Text: badClientCopy, Keeps: false},
			{Is: signin.ErrDenied, Text: googleDeniedCopy, Keeps: false},
			{Is: signin.ErrCodeExpired, Text: status.CodeExpiredCopy, Keeps: false},
			{Is: signin.ErrAPIDisabled, Text: apiDisabledCopy, Keeps: false},
			{Is: signin.ErrQuota, Text: quotaCopy, Keeps: false},
		},
	}
}
