// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package youtube

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/google"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/links"
	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/ytdlp"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// googleFlow is a Google sign-in under way. Its first step starts it and hands out the code, and
// its second waits for the user to approve it.
type googleFlow struct {
	// start starts the sign-in.
	start func(ctx context.Context) (*google.Link, error)
	// find looks for yt-dlp, which the source plays through.
	find func() (*ytdlp.Runner, error)
	// link is the sign-in once its first step started it, or nil.
	link *google.Link
	// cookies are the browser and profile the source reads cookies from beside the Google
	// account, or nil.
	cookies *browsers.Cookies
	// poll is how long the wait sleeps between checks.
	poll time.Duration
	// done reports whether the flow handed out its result.
	done bool
}

// CheckEdit refuses a browser or profile yt-dlp cannot read cookies from.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives.
//
// Returns:
//   - error: [browsers.ErrUnknown] or [browsers.ErrBadProfile], or nil.
func (Kind) CheckEdit(acct *accounts.Account, in *signin.Inputs) error {
	_, err := cookiesOf(acct, in)

	return err
}

// Declaration tells the frontends of YouTube sources: a source is called YouTube unless the user
// names it, and reaches YouTube as an anonymous viewer, through a browser's cookies, through a
// Google account, or through both. Only a Google account reaches the secrets store. An edit turns
// the cookies and the Google account on or off, or signs in to the Google account again.
//
// Returns:
//   - accounts.Declaration: the declaration.
func (k Kind) Declaration() accounts.Declaration {
	return accounts.Declaration{
		Name: accounts.KindYouTube, Label: name, Home: links.Home, DefaultName: name,
		Methods:       k.Methods(),
		EditFields:    []string{youtubelogin.FieldBrowser, youtubelogin.FieldGoogle, signin.MethodGoogle},
		StoreOnSignIn: true, RenewsOnCheck: false, Renames: false, UserSignsIn: false, Relink: false,
	}
}

// MethodOf tells no methods of a YouTube account apart, since its sign-in records each way it
// reaches the account.
//
// Returns:
//   - string: "".
func (Kind) MethodOf(*accounts.Account) string {
	return ""
}

// PlanEdit plans an edit of a YouTube source. It signs in to a Google account when the edit asks
// to sign in again. It also does when the edit turns the Google account on, and the source keeps
// no Google sign-in or the edit gives a new client. Turning on a Google account the source keeps
// a sign-in for reuses it. Forgetting the Google account deletes its client and refresh token.
// Every other edit revises the source as [Kind.Revise] does.
//
// Parameters:
//   - acct: the account.
//   - in: what the edit gives, and whether the user asks it to sign in again.
//
// Returns:
//   - accounts.EditPlan: the plan.
//   - error: nil.
func (Kind) PlanEdit(acct *accounts.Account, in *signin.Inputs) (accounts.EditPlan, error) {
	plan := accounts.EditPlan{SignIn: "", Method: signin.MethodNone, Forget: nil}
	googleMode := in.Text[youtubelogin.FieldGoogle]
	newClient := !in.Secrets[signin.FieldClientID].Empty() || !in.Secrets[signin.FieldClientSecret].Empty()

	switch {
	case in.SignInAgain, googleMode == youtubelogin.GoogleOn && (!youtubelogin.KeepsGoogle(acct) || newClient):
		plan.SignIn = signin.MethodGoogle
	case googleMode == youtubelogin.GoogleForget:
		plan.Forget = slices.DeleteFunc(youtubelogin.GoogleFields(), func(field string) bool {
			return !slices.Contains(acct.Fields, field)
		})
	default:
	}

	return plan, nil
}

// Ready checks that yt-dlp is installed and runs, since a YouTube source plays through it.
//
// Parameters:
//   - ctx: bounds the run.
//
// Returns:
//   - error: [toolchain.ErrNoYtdlp] when yt-dlp is not installed, or the failure of the run
//     that asks it for its version.
func (k Kind) Ready(ctx context.Context) error {
	runner, err := k.Find()
	if err != nil {
		return err
	}

	_, err = runner.Version(ctx)
	if err != nil {
		return fmt.Errorf("check yt-dlp: %w", err)
	}

	return nil
}

// Summary describes how a YouTube source reaches the account.
//
// Parameters:
//   - acct: the account.
//
// Returns:
//   - string: such as cookies from Zen (Work), or cookies from Brave · Google account · nick.
//   - error: as [youtubelogin.Of] returns.
func (Kind) Summary(acct *accounts.Account) (string, error) {
	login, err := youtubelogin.Of(acct)
	if err != nil {
		return "", err //nolint:wrapcheck // The error names the source.
	}

	return login.Summary(), nil
}

// Close drops the refresh token, which only the sign-in holds until a source keeps it.
//
// Returns:
//   - error: nil.
func (f *googleFlow) Close() error {
	if f.link != nil {
		f.link.Forget()
	}

	return nil
}

// Next takes the sign-in's next step. The first step finds yt-dlp and starts the sign-in. It
// hands out the code to enter. The second step waits for the approval, checking as often as
// Google asks or once every poll.
//
// Parameters:
//   - ctx: bounds the start, or the wait.
//
// Returns:
//   - signin.Step: [signin.Prompt] with the code and the page to enter it on, then
//     [signin.Done] with the OAuth client, the refresh token and the channel.
//   - error: [toolchain.ErrNoYtdlp], [google.ErrNoClient], the call failure, such as a sign-in the user
//     refused or a code that expired, or [signin.ErrFlowDone] once the result was handed out.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (f *googleFlow) Next(ctx context.Context) (signin.Step, error) {
	switch {
	case f.done:
		return nil, signin.ErrFlowDone
	case f.link == nil:
		_, err := f.find()
		if err != nil {
			return nil, err
		}

		link, err := f.start(ctx)
		if err != nil {
			return nil, err
		}

		f.link = link

		return signin.Prompt{
			Listening: nil, Paste: nil, Code: link.Code(), URL: link.Page(), Redirect: "",
			Expires: time.Until(link.Expires()),
		}, nil
	default:
		err := f.link.Wait(ctx, f.poll)
		if err != nil {
			return nil, err //nolint:wrapcheck // The google package says what failed.
		}

		fields, channel, err := f.link.Approved()
		if err != nil {
			return nil, err //nolint:wrapcheck // The google package says what failed.
		}

		f.done = true
		f.link.Forget()

		login := youtubelogin.Login{Cookies: f.cookies, Channel: channel, Google: true}

		return signin.Done{Result: result(&login, fields)}, nil
	}
}
