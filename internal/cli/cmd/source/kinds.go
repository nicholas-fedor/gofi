// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// addition is how source add adds one kind of source. It holds:
//   - the subcommand as users see it.
//   - the arguments and flags that pick its sign-in method and fill the method's fields.
//   - how the terminal asks for its secrets and takes its steps.
//   - the hooks for what the kind says.
type addition struct {
	// running is the refusal while gofi runs, which adds sources from its Sources view.
	running error
	// steps is how the terminal takes the sign-in's steps.
	steps steps.Stepper
	// questions is how the terminal asks for each secret field, by field name.
	questions map[string]steps.Question
	// missing is the refusal of each text field a sign-in method needs that the arguments and
	// flags leave empty, by field name, or nil for a kind that refuses none before it signs in.
	missing map[string]error
	// bind binds the subcommand's flags, or is nil for none.
	bind func(af *sourceflags.AddFlags, flags *pflag.FlagSet)
	// method picks the sign-in method the flags ask for.
	method func(af *sourceflags.AddFlags) string
	// prepare checks and fills what the kind takes beyond its flags before anything is asked. It
	// is nil for a kind with nothing to prepare.
	prepare preparer
	// note returns what the kind's report notes once its sign-in started, such as yt-dlp's version,
	// or is nil for a kind that notes nothing.
	note func(ctx context.Context, opts *options) (string, error)
	// added reports the source added.
	added reporter
	// failure starts the text of a failure of the sign-in, with %s for the source's name, such as
	// log in to %s.
	failure string
	// again starts the text of a failure of a sign-in again, which source edit makes, such as
	// sign in to SoundCloud, or is "" for a failure that reads as it is.
	again string
	// long returns the subcommand's full help from the kind's declaration, or is nil for the short
	// one alone.
	long func(decl *accounts.Declaration) string
	// kind is the kind of source, such as [accounts.KindSubsonic].
	kind string
	// use is the subcommand's usage, such as subsonic NAME URL.
	use string
	// short is the subcommand's one-line help.
	short string
	// example shows the subcommand at work.
	example string
	// args are the fields the arguments after NAME fill, in order.
	args []string
}

// The prompts the sign-ins show, as each kind words them.
const (
	// quickConnectPrompt shows the Quick Connect code to approve, then says gofi waits.
	quickConnectPrompt = "Enter this code in Jellyfin's Quick Connect to let gofi sign in:\n\n" +
		"  %s\n\nWaiting for approval...\n"
	// plexPrompt shows the link the user opens to let gofi use the Plex account, then says gofi
	// waits.
	plexPrompt = "Open this link to let gofi use your Plex account:\n\n  %s\n\nWaiting for approval...\n"
	// soundCloudPrompt shows the redirect address to register and the sign-in link.
	soundCloudPrompt = "Register this redirect URI in your SoundCloud app:\n\n  %s\n\n" +
		"Open this link to sign in:\n\n  %s\n\n"
	// googlePrompt shows where to enter the Google code, the code, and how long it lasts.
	googlePrompt = "Go to %s and enter:\n\n  %s\n\nWaiting for approval · expires in %s\n"
)

// The texts a failure of a sign-in starts with.
const (
	// addingFailure starts a failure to add a source, with %s for its name.
	addingFailure = "add %s"
	// googleFailure starts a failure to sign in to a Google account.
	googleFailure = "sign in to Google"
	// installYtdlp says what to do when yt-dlp is missing.
	installYtdlp = "install yt-dlp, then try again"
)

var (
	// errSeveralServers is returned for a Plex account with several servers, when --server names
	// none of them.
	errSeveralServers = signin.Failure("the Plex account has several servers", signin.ErrSeveralChoices)
	// errAddWhileRunning is returned by source add while gofi runs. Credentials never cross gofi's
	// socket, so the running gofi's Sources view adds its sources.
	errAddWhileRunning = errors.New("already running: add sources from its Sources view, or quit it first")
	// errAddYouTubeWhileRunning is returned by source add youtube while gofi runs, whose Sources
	// view adds YouTube.
	errAddYouTubeWhileRunning = errors.New("already running: add YouTube from its Sources view, or quit it first")
	// errNoUser is returned when a password login to a Subsonic server has no user name.
	errNoUser = errors.New("a user name is needed (pass --user, or --api-key to log in with a key)")
	// errNoJellyfinUser is returned when a password login to Jellyfin has no user name.
	errNoJellyfinUser = errors.New(
		"a user name is needed (pass --user, or --quick-connect to approve gofi in Jellyfin)",
	)
)

// passwordQuestion asks for a server's password.
var passwordQuestion = steps.Question{Prompt: "Password for %s: ", Failure: "ask for password"}

// additions are the kinds source add adds, in the order its help lists them.
var additions = []addition{
	{
		kind: accounts.KindSubsonic, use: "subsonic NAME URL",
		short: "Add a Navidrome or other Subsonic-compatible server", long: nil,
		example: "  gofi source add subsonic home https://music.example.com --user nick",
		args:    []string{signin.FieldURL}, running: errAddWhileRunning,
		bind: (*sourceflags.AddFlags).BindSubsonic, method: subsonicMethod,
		questions: map[string]steps.Question{
			signin.FieldPassword: passwordQuestion,
			signin.FieldAPIKey:   {Prompt: "API key: ", Failure: "ask for API key"},
		},
		missing: map[string]error{signin.FieldUser: errNoUser},
		steps:   steps.Stepper{Prompt: nil, Several: nil}, prepare: nil, note: nil,
		failure: addingFailure, again: "", added: addedSummary,
	},
	{
		kind: accounts.KindJellyfin, use: "jellyfin NAME URL",
		short: "Add a Jellyfin server, with a password or a Quick Connect code", long: nil,
		example: "  gofi source add jellyfin den https://jellyfin.example.com --user nick\n" +
			"  gofi source add jellyfin den https://jellyfin.example.com --quick-connect",
		args: []string{signin.FieldURL}, running: errAddWhileRunning,
		bind: (*sourceflags.AddFlags).BindJellyfin, method: jellyfinMethod,
		questions: map[string]steps.Question{signin.FieldPassword: passwordQuestion},
		missing:   map[string]error{signin.FieldUser: errNoJellyfinUser},
		steps: steps.Stepper{
			Prompt:  func(prompt signin.Prompt) string { return fmt.Sprintf(quickConnectPrompt, prompt.Code) },
			Several: nil,
		},
		prepare: nil, note: nil, failure: "log in to %s", again: "log in", added: addedSummary,
	},
	{
		kind: accounts.KindPlex, use: "plex NAME", short: "Add a Plex Media Server, approving gofi on plex.tv",
		long:    nil,
		example: "  gofi source add plex den\n  gofi source add plex den --server \"Living Room\"",
		args:    nil, running: errAddWhileRunning, bind: (*sourceflags.AddFlags).BindPlex,
		method:    func(*sourceflags.AddFlags) string { return signin.MethodLink },
		questions: nil, missing: nil,
		steps: steps.Stepper{
			Prompt:  func(prompt signin.Prompt) string { return fmt.Sprintf(plexPrompt, prompt.URL) },
			Several: errSeveralServers,
		},
		prepare: nil, note: nil, failure: addingFailure, again: "", added: addedPlex,
	},
	{
		kind: accounts.KindYouTube, use: "youtube [NAME]",
		short: "Turn on YouTube and YouTube Music, played through the yt-dlp you install",
		long:  youTubeHelp,
		example: "  gofi source add youtube\n  gofi source add youtube --cookies-from-browser firefox\n" +
			"  gofi source add youtube --google\n  gofi source add youtube --cookies-from-browser brave --google",
		args: nil, running: errAddYouTubeWhileRunning,
		bind: (*sourceflags.AddFlags).BindYouTube, method: youTubeMethod,
		questions: clientQuestions(signin.FieldClientID, signin.FieldClientSecret), missing: nil,
		steps: steps.Stepper{
			Prompt: func(prompt signin.Prompt) string {
				return fmt.Sprintf(googlePrompt, prompt.URL, prompt.Code, format.Countdown(prompt.Expires))
			},
			Several: nil,
		},
		prepare: prepareYouTube, note: ytdlpVersion, failure: addingFailure, again: googleFailure,
		added: addedYouTube,
	},
	{
		kind: accounts.KindSoundCloud, use: "soundcloud [NAME]",
		short:   "Add your SoundCloud account, through your own SoundCloud app",
		long:    soundCloudHelp,
		example: "  gofi source add soundcloud\n  gofi source add soundcloud work",
		args:    nil, running: errAddWhileRunning, bind: nil,
		method:    func(*sourceflags.AddFlags) string { return signin.MethodApp },
		questions: clientQuestions(signin.FieldClientID, signin.FieldClientSecret), missing: nil,
		steps: steps.Stepper{
			Prompt: func(prompt signin.Prompt) string {
				return fmt.Sprintf(soundCloudPrompt, prompt.Redirect, prompt.URL)
			},
			Several: nil,
		},
		prepare: nil, note: nil, failure: addingFailure, again: "sign in to SoundCloud",
		added: addedSoundCloud,
	},
}

// clientQuestions returns how the terminal asks for the client ID and the client secret of the
// user's own app, which a SoundCloud source and a YouTube source's Google account sign in
// through.
//
// Parameters:
//   - id: the field of the client ID.
//   - secret: the field of the client secret.
//
// Returns:
//   - map[string]steps.Question: the questions, by field name.
func clientQuestions(id, secret string) map[string]steps.Question {
	return map[string]steps.Question{
		id:     {Prompt: "Client ID: ", Failure: "ask for the client ID"},
		secret: {Prompt: "Client secret: ", Failure: "ask for the client secret"},
	}
}

// additionOf returns how source add adds a kind of source.
//
// Parameters:
//   - kind: the kind, such as [accounts.KindSubsonic].
//
// Returns:
//   - *addition: the addition, or nil for a kind source add does not add.
func additionOf(kind string) *addition {
	for i := range additions {
		if additions[i].kind == kind {
			return &additions[i]
		}
	}

	return nil
}

// fill returns the text fields an add's sign-in takes, from the arguments after NAME, the flags
// and what the kind prepares.
//
// It refuses a field the method needs that they leave empty, as the addition words the refusal.
//
// Parameters:
//   - name: the source's name, for the kind's preparation.
//   - method: the sign-in method, as the kind declares it.
//   - args: the arguments after NAME, which fill the fields the addition names.
//   - af: the flags.
//
// Returns:
//   - map[string]string: the text fields, by field name.
//   - error: the kind's preparation's failure, or the refusal of a field left empty.
func (a *addition) fill(
	name string, method *signin.Method, args []string, af *sourceflags.AddFlags,
) (map[string]string, error) {
	values := map[string]string{signin.FieldUser: af.User, signin.FieldServer: af.Server}

	for i, field := range a.args {
		if i < len(args) {
			values[field] = args[i]
		}
	}

	if a.prepare != nil {
		err := a.prepare(name, af, values)
		if err != nil {
			return nil, err
		}
	}

	for _, field := range method.Fields {
		refusal := a.missing[field.Name]
		if refusal != nil && !field.Optional && values[field.Name] == "" {
			return nil, refusal
		}
	}

	return values, nil
}

// subsonicMethod picks a Subsonic server's sign-in: an API key, or a password for the user.
//
// Parameters:
//   - af: the flags.
//
// Returns:
//   - string: [signin.MethodAPIKey] or [signin.MethodPassword].
func subsonicMethod(af *sourceflags.AddFlags) string {
	if af.APIKey {
		return signin.MethodAPIKey
	}

	return signin.MethodPassword
}

// jellyfinMethod picks a Jellyfin server's sign-in: Quick Connect, or a password for the user.
//
// Parameters:
//   - af: the flags.
//
// Returns:
//   - string: [signin.MethodQuickConnect] or [signin.MethodPassword].
func jellyfinMethod(af *sourceflags.AddFlags) string {
	if af.QuickConnect {
		return signin.MethodQuickConnect
	}

	return signin.MethodPassword
}

// youTubeMethod picks how a YouTube source reaches the account: a Google account, with or
// without a browser's cookies, a browser's cookies alone, or no account.
//
// Parameters:
//   - af: the flags.
//
// Returns:
//   - string: [signin.MethodGoogle], [signin.MethodCookies] or [signin.MethodNone].
func youTubeMethod(af *sourceflags.AddFlags) string {
	switch {
	case af.Google:
		return signin.MethodGoogle
	case af.Cookies != "":
		return signin.MethodCookies
	default:
		return signin.MethodNone
	}
}

// prepareYouTube reads the browser and profile --cookies-from-browser names into what a YouTube
// sign-in takes, before anything is asked.
//
// Parameters:
//   - name: the source's name, for the failures.
//   - af: the flags.
//   - values: the text fields, which take the browser and the profile.
//
// Returns:
//   - error: [browsers.ErrUnknown], [browsers.ErrBadProfile] or [browsers.ErrForkProfilePath],
//     with the source's name.
func prepareYouTube(name string, af *sourceflags.AddFlags, values map[string]string) error {
	if af.Cookies == "" {
		return nil
	}

	cookies, err := browsers.ParseCookies(af.Cookies)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	values[youtubelogin.FieldBrowser], values[youtubelogin.FieldProfile] = cookies.Browser, cookies.Profile

	return nil
}

// ytdlpVersion asks yt-dlp for its version, which the report of a YouTube source added names.
//
// Parameters:
//   - ctx: bounds the run.
//   - opts: finds yt-dlp.
//
// Returns:
//   - string: the version.
//   - error: the run's failure.
func ytdlpVersion(ctx context.Context, opts *options) (string, error) {
	version, err := opts.Ytdlp(ctx)
	if err != nil {
		return "", fmt.Errorf("check yt-dlp: %w", err)
	}

	return version, nil
}
