// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"errors"
	"fmt"

	youtubekind "github.com/nicholas-fedor/gofi/internal/source/kinds/youtube"

	"github.com/spf13/pflag"

	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	jellyfinkind "github.com/nicholas-fedor/gofi/internal/source/kinds/jellyfin"
	plexkind "github.com/nicholas-fedor/gofi/internal/source/kinds/plex"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	subsonickind "github.com/nicholas-fedor/gofi/internal/source/kinds/subsonic"
	sourceflags "github.com/nicholas-fedor/gofi/internal/ui/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/ui/format"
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
	steps stepper
	// questions is how the terminal asks for each secret field, by field name.
	questions map[string]question
	// bind binds the subcommand's flags, or is nil for none.
	bind func(af *sourceflags.AddFlags, flags *pflag.FlagSet)
	// method picks the sign-in method the flags ask for, or refuses what they leave out.
	method func(af *sourceflags.AddFlags) (string, error)
	// prepare checks and fills what the kind takes beyond its flags before anything is asked. It
	// returns a note for its result. It is nil for a kind with nothing to prepare.
	prepare preparer
	// failed names a failure of the sign-in.
	failed func(name, method string, err error) error
	// added reports the source added.
	added reporter
	// kind is the kind of source, such as [accounts.KindSubsonic].
	kind string
	// use is the subcommand's usage, such as subsonic NAME URL.
	use string
	// short is the subcommand's one-line help.
	short string
	// long is the subcommand's full help, or "" for the short one alone.
	long string
	// example shows the subcommand at work.
	example string
	// defaultName is the name of a source the user names none, or "" when NAME is required.
	defaultName string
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

// fieldServer is the field the --server flag of source add plex fills.
const fieldServer = plexkind.FieldServer

var (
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
var passwordQuestion = question{prompt: "Password for %s: ", failure: "ask for password"}

// additions are the kinds source add adds, in the order its help lists them.
var additions = []addition{
	{
		kind: accounts.KindSubsonic, use: "subsonic NAME URL",
		short: "Add a Navidrome or other Subsonic-compatible server", long: "",
		example:     "  gofi source add subsonic home https://music.example.com --user nick",
		defaultName: "", args: []string{signin.FieldURL}, running: ErrAddWhileRunning,
		bind: (*sourceflags.AddFlags).BindSubsonic, method: subsonicMethod,
		questions: map[string]question{
			signin.FieldPassword:     passwordQuestion,
			subsonickind.FieldAPIKey: {prompt: "API key: ", failure: "ask for API key"},
		},
		steps: stepper{prompt: nil, several: nil, wait: 0}, prepare: nil,
		failed: addFailed, added: addedSummary,
	},
	{
		kind: accounts.KindJellyfin, use: "jellyfin NAME URL",
		short: "Add a Jellyfin server, with a password or a Quick Connect code", long: "",
		example: "  gofi source add jellyfin den https://jellyfin.example.com --user nick\n" +
			"  gofi source add jellyfin den https://jellyfin.example.com --quick-connect",
		defaultName: "", args: []string{signin.FieldURL}, running: ErrAddWhileRunning,
		bind: (*sourceflags.AddFlags).BindJellyfin, method: jellyfinMethod,
		questions: map[string]question{signin.FieldPassword: passwordQuestion},
		steps: stepper{
			prompt:  func(prompt signin.Prompt) string { return fmt.Sprintf(quickConnectPrompt, prompt.Code) },
			several: nil, wait: defaultWait,
		},
		prepare: nil, failed: logInFailed, added: addedSummary,
	},
	{
		kind: accounts.KindPlex, use: "plex NAME", short: "Add a Plex Media Server, approving gofi on plex.tv",
		long:        "",
		example:     "  gofi source add plex den\n  gofi source add plex den --server \"Living Room\"",
		defaultName: "", args: nil, running: ErrAddWhileRunning, bind: (*sourceflags.AddFlags).BindPlex,
		method:    func(*sourceflags.AddFlags) (string, error) { return plexkind.MethodLink, nil },
		questions: nil,
		steps: stepper{
			prompt:  func(prompt signin.Prompt) string { return fmt.Sprintf(plexPrompt, prompt.URL) },
			several: plexkind.ErrSeveralServers, wait: defaultWait,
		},
		prepare: nil, failed: plexFailed, added: addedPlex,
	},
	{
		kind: accounts.KindYouTube, use: "youtube [NAME]",
		short: "Turn on YouTube and YouTube Music, played through the yt-dlp you install",
		long: "Turn on YouTube and YouTube Music, played through the yt-dlp you install, which needs a " +
			"JavaScript runtime such as Deno. gofi doctor checks both. The source is called YouTube unless " +
			"you name it, and shows in gofi from its next start. gofi source remove YouTube turns it off.\n\n" +
			"With no flag, gofi reads YouTube as an anonymous viewer and keeps no credentials. " +
			"--cookies-from-browser has yt-dlp read your YouTube session from a browser for your playlists, " +
			"searches and playback, and gofi keeps only the browser and profile names. --google lists your " +
			"playlists through the YouTube Data API with your own Google Cloud OAuth client of the TVs and " +
			"Limited Input devices type: gofi asks for its client ID and secret on the terminal, shows a code to " +
			"enter at google.com/device, and keeps the client and the refresh token in the secrets store. " +
			"Search and playback stay anonymous with a Google account alone. With both, your playlists list " +
			"through the API, and Watch later, History, search and playback read the browser's session.",
		example: "  gofi source add youtube\n  gofi source add youtube --cookies-from-browser firefox\n" +
			"  gofi source add youtube --google\n  gofi source add youtube --cookies-from-browser brave --google",
		defaultName: youTubeName, args: nil, running: ErrAddYouTubeWhileRunning,
		bind: (*sourceflags.AddFlags).BindYouTube, method: youTubeMethod,
		questions: clientQuestions(youtubekind.FieldClientID, youtubekind.FieldClientSecret),
		steps: stepper{
			prompt: func(prompt signin.Prompt) string {
				return fmt.Sprintf(googlePrompt, prompt.URL, prompt.Code, format.Countdown(prompt.Expires))
			},
			several: nil, wait: 0,
		},
		prepare: prepareYouTube, failed: youTubeFailed, added: addedYouTube,
	},
	{
		kind: accounts.KindSoundCloud, use: "soundcloud [NAME]",
		short: "Add your SoundCloud account, through your own SoundCloud app",
		long: "Add your SoundCloud account through SoundCloud's API, with your own app, which you register at " +
			"soundcloud.com/you/apps and SoundCloud reviews. Register " + soundcloudkind.RedirectURI + " as its " +
			"redirect URI. gofi asks for the app's client ID and secret on the terminal, never as flags, prints a " +
			"link to sign in, and keeps the client and the account's refresh token in the secrets store. When the " +
			"browser runs on this machine, gofi finishes the sign-in once it reaches " + soundcloudkind.RedirectURI +
			". When it runs on another machine, such as over SSH, paste the address it ended on. The source is " +
			"called SoundCloud unless you name it, and shows in gofi from its next start.",
		example:     "  gofi source add soundcloud\n  gofi source add soundcloud work",
		defaultName: soundcloudkind.Name, args: nil, running: ErrAddWhileRunning, bind: nil,
		method:    func(*sourceflags.AddFlags) (string, error) { return soundcloudkind.MethodApp, nil },
		questions: clientQuestions(soundcloudkind.FieldClientID, soundcloudkind.FieldClientSecret),
		steps: stepper{
			prompt: func(prompt signin.Prompt) string {
				return fmt.Sprintf(soundCloudPrompt, prompt.Redirect, prompt.URL)
			},
			several: nil, wait: 0,
		},
		prepare: nil, failed: addFailed, added: addedSoundCloud,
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
//   - map[string]question: the questions, by field name.
func clientQuestions(id, secret string) map[string]question {
	return map[string]question{
		id:     {prompt: "Client ID: ", failure: "ask for the client ID"},
		secret: {prompt: "Client secret: ", failure: "ask for the client secret"},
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
//   - string: [subsonickind.MethodAPIKey] or [subsonickind.MethodPassword].
//   - error: [ErrNoUser] for a password with no user.
func subsonicMethod(af *sourceflags.AddFlags) (string, error) {
	switch {
	case af.APIKey:
		return subsonickind.MethodAPIKey, nil
	case af.User == "":
		return "", ErrNoUser
	default:
		return subsonickind.MethodPassword, nil
	}
}

// jellyfinMethod picks a Jellyfin server's sign-in: Quick Connect, or a password for the user.
//
// Parameters:
//   - af: the flags.
//
// Returns:
//   - string: [jellyfinkind.MethodQuickConnect] or [jellyfinkind.MethodPassword].
//   - error: errNoJellyfinUser for a password with no user.
func jellyfinMethod(af *sourceflags.AddFlags) (string, error) {
	switch {
	case af.QuickConnect:
		return jellyfinkind.MethodQuickConnect, nil
	case af.User == "":
		return "", errNoJellyfinUser
	default:
		return jellyfinkind.MethodPassword, nil
	}
}

// youTubeMethod picks how a YouTube source reaches the account: a Google account, with or
// without a browser's cookies, a browser's cookies alone, or no account.
//
// Parameters:
//   - af: the flags.
//
// Returns:
//   - string: [youtubekind.MethodGoogle], [youtubekind.MethodCookies] or [youtubekind.MethodNone].
//   - error: always nil.
func youTubeMethod(af *sourceflags.AddFlags) (string, error) {
	switch {
	case af.Google:
		return youtubekind.MethodGoogle, nil
	case af.Cookies != "":
		return youtubekind.MethodCookies, nil
	default:
		return youtubekind.MethodNone, nil
	}
}

// addFailed names the failure of a sign-in as a failure to add the source.
//
// Parameters:
//   - name: the source's name.
//   - _: the method, which every failure reads alike for.
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped with the name.
func addFailed(name, _ string, err error) error {
	return fmt.Errorf("add %s: %w", name, err)
}

// logInFailed names the failure of a sign-in as a failure to log in to the server.
//
// Parameters:
//   - name: the source's name.
//   - _: the method, which every failure reads alike for.
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped with the name.
func logInFailed(name, _ string, err error) error {
	return fmt.Errorf("log in to %s: %w", name, err)
}

// plexFailed names the failure of a Plex sign-in, saying how to name the server for an account
// with several.
//
// Parameters:
//   - name: the source's name.
//   - _: the method, which every Plex failure reads alike for.
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped with the name.
func plexFailed(name, _ string, err error) error {
	if errors.Is(err, plexkind.ErrSeveralServers) {
		return fmt.Errorf("add %s: %w (name one with --server)", name, err)
	}

	return fmt.Errorf("add %s: %w", name, err)
}

// youTubeFailed names the failure of a YouTube sign-in. A Google sign-in's failure reads as a
// sign-in to Google. A Google sign-in the user did not approve in time, or one the terminal cannot
// take, fails as it is. Any other failure is named with the source's name.
//
// Parameters:
//   - name: the source's name.
//   - method: the sign-in method.
//   - err: the failure.
//
// Returns:
//   - error: the failure, wrapped.
func youTubeFailed(name, method string, err error) error {
	switch {
	case method != youtubekind.MethodGoogle:
		return fmt.Errorf("add %s: %w", name, err)
	case errors.Is(err, errNotApproved), errors.Is(err, signin.ErrNeedsUser):
		return err
	default:
		return fmt.Errorf("sign in to Google: %w", err)
	}
}
