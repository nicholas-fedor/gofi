// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"errors"
	"fmt"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/format"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/kinds/youtube/browsers"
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
	// bind binds the subcommand's flags, or is nil for none.
	bind func(af *sourceflags.AddFlags, flags *pflag.FlagSet)
	// method picks the sign-in method the flags ask for, or refuses what they leave out.
	method func(af *sourceflags.AddFlags) (string, error)
	// prepare checks and fills what the kind takes beyond its flags before anything is asked. It
	// is nil for a kind with nothing to prepare.
	prepare preparer
	// note returns what the kind's report notes once its sign-in started, such as yt-dlp's version,
	// or is nil for a kind that notes nothing.
	note func(ctx context.Context, opts *options) (string, error)
	// failed names a failure of the sign-in.
	failed func(name, method string, err error) error
	// again names a failure of a sign-in again, which source edit makes.
	again func(err error) error
	// added reports the source added.
	added reporter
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

var (
	// errSeveralServers is returned for a Plex account with several servers, when --server names
	// none of them.
	errSeveralServers = signin.Failure("the Plex account has several servers", signin.ErrSeveralChoices)
	// ErrAddWhileRunning is returned by source add while gofi runs. Credentials never cross gofi's
	// socket, so the running gofi's Sources view adds its sources.
	ErrAddWhileRunning = errors.New("already running: add sources from its Sources view, or quit it first")
	// ErrAddYouTubeWhileRunning is returned by source add youtube while gofi runs, whose Sources
	// view adds YouTube.
	ErrAddYouTubeWhileRunning = errors.New("already running: add YouTube from its Sources view, or quit it first")
	// ErrNoUser is returned when a password login to a Subsonic server has no user name.
	ErrNoUser = errors.New("a user name is needed (pass --user, or --api-key to log in with a key)")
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
		args:    []string{signin.FieldURL}, running: ErrAddWhileRunning,
		bind: (*sourceflags.AddFlags).BindSubsonic, method: subsonicMethod,
		questions: map[string]steps.Question{
			signin.FieldPassword: passwordQuestion,
			signin.FieldAPIKey:   {Prompt: "API key: ", Failure: "ask for API key"},
		},
		steps: steps.Stepper{Prompt: nil, Several: nil}, prepare: nil, note: nil,
		failed: addFailed, again: keptFailure, added: addedSummary,
	},
	{
		kind: accounts.KindJellyfin, use: "jellyfin NAME URL",
		short: "Add a Jellyfin server, with a password or a Quick Connect code", long: nil,
		example: "  gofi source add jellyfin den https://jellyfin.example.com --user nick\n" +
			"  gofi source add jellyfin den https://jellyfin.example.com --quick-connect",
		args: []string{signin.FieldURL}, running: ErrAddWhileRunning,
		bind: (*sourceflags.AddFlags).BindJellyfin, method: jellyfinMethod,
		questions: map[string]steps.Question{signin.FieldPassword: passwordQuestion},
		steps: steps.Stepper{
			Prompt:  func(prompt signin.Prompt) string { return fmt.Sprintf(quickConnectPrompt, prompt.Code) },
			Several: nil,
		},
		prepare: nil, note: nil, failed: logInFailed, again: logInAgainFailed, added: addedSummary,
	},
	{
		kind: accounts.KindPlex, use: "plex NAME", short: "Add a Plex Media Server, approving gofi on plex.tv",
		long:    nil,
		example: "  gofi source add plex den\n  gofi source add plex den --server \"Living Room\"",
		args:    nil, running: ErrAddWhileRunning, bind: (*sourceflags.AddFlags).BindPlex,
		method:    func(*sourceflags.AddFlags) (string, error) { return signin.MethodLink, nil },
		questions: nil,
		steps: steps.Stepper{
			Prompt:  func(prompt signin.Prompt) string { return fmt.Sprintf(plexPrompt, prompt.URL) },
			Several: errSeveralServers,
		},
		prepare: nil, note: nil, failed: plexFailed, again: keptFailure, added: addedPlex,
	},
	{
		kind: accounts.KindYouTube, use: "youtube [NAME]",
		short: "Turn on YouTube and YouTube Music, played through the yt-dlp you install",
		long:  youTubeHelp,
		example: "  gofi source add youtube\n  gofi source add youtube --cookies-from-browser firefox\n" +
			"  gofi source add youtube --google\n  gofi source add youtube --cookies-from-browser brave --google",
		args: nil, running: ErrAddYouTubeWhileRunning,
		bind: (*sourceflags.AddFlags).BindYouTube, method: youTubeMethod,
		questions: clientQuestions(signin.FieldClientID, signin.FieldClientSecret),
		steps: steps.Stepper{
			Prompt: func(prompt signin.Prompt) string {
				return fmt.Sprintf(googlePrompt, prompt.URL, prompt.Code, format.Countdown(prompt.Expires))
			},
			Several: nil,
		},
		prepare: prepareYouTube, note: ytdlpVersion, failed: youTubeFailed, again: googleAgainFailed,
		added: addedYouTube,
	},
	{
		kind: accounts.KindSoundCloud, use: "soundcloud [NAME]",
		short:   "Add your SoundCloud account, through your own SoundCloud app",
		long:    soundCloudHelp,
		example: "  gofi source add soundcloud\n  gofi source add soundcloud work",
		args:    nil, running: ErrAddWhileRunning, bind: nil,
		method:    func(*sourceflags.AddFlags) (string, error) { return signin.MethodApp, nil },
		questions: clientQuestions(signin.FieldClientID, signin.FieldClientSecret),
		steps: steps.Stepper{
			Prompt: func(prompt signin.Prompt) string {
				return fmt.Sprintf(soundCloudPrompt, prompt.Redirect, prompt.URL)
			},
			Several: nil,
		},
		prepare: nil, note: nil, failed: addFailed, again: soundCloudAgainFailed,
		added: addedSoundCloud,
	},
}

// declarationOf returns the declaration of a kind the commands sign in with.
//
// Parameters:
//   - kinds: the kinds, by kind.
//   - kind: the kind, such as [accounts.KindYouTube].
//
// Returns:
//   - accounts.Declaration: the declaration, or the zero one for a kind the commands were not given.
func declarationOf(kinds map[string]accounts.Kind, kind string) accounts.Declaration {
	signer, ok := kinds[kind]
	if !ok {
		return accounts.Declaration{
			Name: kind, Label: "", Home: "", DefaultName: "", Methods: nil, EditFields: nil, StoreOnSignIn: false,
			RenewsOnCheck: false, Renames: false, UserSignsIn: false, Relink: false,
		}
	}

	return signer.Declaration()
}

// youTubeHelp returns the full help of source add youtube.
//
// Parameters:
//   - decl: YouTube's declaration, whose name a source gets unless the user names it.
//
// Returns:
//   - string: the help.
func youTubeHelp(decl *accounts.Declaration) string {
	return "Turn on YouTube and YouTube Music, played through the yt-dlp you install, which needs a " +
		"JavaScript runtime such as Deno. gofi doctor checks both. The source is called " + decl.DefaultName +
		" unless you name it, and shows in gofi from its next start. gofi source remove " + decl.DefaultName +
		" turns it off.\n\n" +
		"With no flag, gofi reads YouTube as an anonymous viewer and keeps no credentials. " +
		"--cookies-from-browser has yt-dlp read your YouTube session from a browser for your playlists, " +
		"searches and playback, and gofi keeps only the browser and profile names. --google lists your " +
		"playlists through the YouTube Data API with your own Google Cloud OAuth client of the TVs and " +
		"Limited Input devices type: gofi asks for its client ID and secret on the terminal, shows a code to " +
		"enter at google.com/device, and keeps the client and the refresh token in the secrets store. " +
		"Search and playback stay anonymous with a Google account alone. With both, your playlists list " +
		"through the API, and Watch later, History, search and playback read the browser's session."
}

// soundCloudHelp returns the full help of source add soundcloud.
//
// Parameters:
//   - decl: SoundCloud's declaration, whose app method names the redirect address to register and
//     whose name a source gets unless the user names it.
//
// Returns:
//   - string: the help.
func soundCloudHelp(decl *accounts.Declaration) string {
	redirect := ""

	app, err := signin.MethodNamed(decl.Methods, signin.MethodApp)
	if err == nil {
		redirect = app.Redirect
	}

	return "Add your SoundCloud account through SoundCloud's API, with your own app, which you register at " +
		"soundcloud.com/you/apps and SoundCloud reviews. Register " + redirect + " as its " +
		"redirect URI. gofi asks for the app's client ID and secret on the terminal, never as flags, prints a " +
		"link to sign in, and keeps the client and the account's refresh token in the secrets store. When the " +
		"browser runs on this machine, gofi finishes the sign-in once it reaches " + redirect +
		". When it runs on another machine, such as over SSH, paste the address it ended on. The source is " +
		"called " + decl.DefaultName + " unless you name it, and shows in gofi from its next start."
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

// subsonicMethod picks a Subsonic server's sign-in: an API key, or a password for the user.
//
// Parameters:
//   - af: the flags.
//
// Returns:
//   - string: [signin.MethodAPIKey] or [signin.MethodPassword].
//   - error: [ErrNoUser] for a password with no user.
func subsonicMethod(af *sourceflags.AddFlags) (string, error) {
	switch {
	case af.APIKey:
		return signin.MethodAPIKey, nil
	case af.User == "":
		return "", ErrNoUser
	default:
		return signin.MethodPassword, nil
	}
}

// jellyfinMethod picks a Jellyfin server's sign-in: Quick Connect, or a password for the user.
//
// Parameters:
//   - af: the flags.
//
// Returns:
//   - string: [signin.MethodQuickConnect] or [signin.MethodPassword].
//   - error: a refusal of a password with no user.
func jellyfinMethod(af *sourceflags.AddFlags) (string, error) {
	switch {
	case af.QuickConnect:
		return signin.MethodQuickConnect, nil
	case af.User == "":
		return "", errNoJellyfinUser
	default:
		return signin.MethodPassword, nil
	}
}

// youTubeMethod picks how a YouTube source reaches the account: a Google account, with or
// without a browser's cookies, a browser's cookies alone, or no account.
//
// Parameters:
//   - af: the flags.
//
// Returns:
//   - string: [signin.MethodGoogle], [signin.MethodCookies] or [signin.MethodNone].
//   - error: always nil.
func youTubeMethod(af *sourceflags.AddFlags) (string, error) {
	switch {
	case af.Google:
		return signin.MethodGoogle, nil
	case af.Cookies != "":
		return signin.MethodCookies, nil
	default:
		return signin.MethodNone, nil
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

	values[youtubekind.FieldBrowser], values[youtubekind.FieldProfile] = cookies.Browser, cookies.Profile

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
