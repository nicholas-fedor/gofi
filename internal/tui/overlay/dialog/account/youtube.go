// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package account

import (
	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/tui/components/sourcecard"
	"github.com/nicholas-fedor/gofi/internal/tui/foundations/style"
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

// YouTube returns the declaration of the YouTube dialogs. Its add and edit show the YouTube form,
// which reaches the account through browser cookies, a Google account, both or neither. The form
// opens before the secrets store does. Only a Google sign-in reaches the store. Google's code
// shows alone, under the line that names Google's device page. Signing in to a source's Google
// account again shows the code the same way, titled Sign in to and the source's name. The dialogs
// word the failures of yt-dlp, of a browser profile and of Google in their own copy.
//
// Returns:
//   - Kind: the declaration.
func YouTube() Kind {
	return Kind{
		Name: accounts.KindYouTube, Label: sourcecard.KindLabel(accounts.KindYouTube),
		Title: youTubeTitle, Relink: "", Width: signindialog.CodeWidth, Rows: 0,
		UserSignsIn: false, Renames: false, TitlesSignIn: true, StoreOnSignIn: true, Header: nil,
		newForm: func(host *formHost) formHook { return newYouTubeForm(host) },
		Methods: []Method{{
			Name: signin.MethodGoogle, Switch: "", BesideTest: false, Fields: nil, Paste: nil,
			Code: &Code{
				Label: "", Waiting: signindialog.WaitingCopy, LabelRow: signindialog.CodeRow - 1,
				StatusRow: signindialog.CodeStatusRow, Link: youtubekind.DevicePage, Choose: "",
				Intro: signindialog.GoToCopy, Padding: signindialog.TextCodePadding,
			},
		}},
		Failures: []Failure{
			{
				Is: youtubekind.ErrNoYtdlp, Keeps: false,
				Text: noYtdlpCopy + style.Separator + signindialog.SeeDoctorCopy,
			},
			{Is: browsers.ErrBadProfile, Text: badProfileCopy, Keeps: false},
			{Is: youtubekind.ErrInvalidClient, Text: badClientCopy, Keeps: false},
			{Is: youtubekind.ErrDenied, Text: googleDeniedCopy, Keeps: false},
			{Is: youtubekind.ErrCodeExpired, Text: status.CodeExpiredCopy, Keeps: false},
			{Is: youtubekind.ErrAPIDisabled, Text: apiDisabledCopy, Keeps: false},
			{Is: youtubekind.ErrQuota, Text: quotaCopy, Keeps: false},
		},
	}
}
