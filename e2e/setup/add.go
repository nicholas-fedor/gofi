// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package setup

import (
	"context"
	"fmt"
	"strings"

	"github.com/nicholas-fedor/gofi/e2e/fake/jellyfintest"
	"github.com/nicholas-fedor/gofi/e2e/fake/lastfmtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/podcasttest"
	"github.com/nicholas-fedor/gofi/e2e/fake/stationtest"
	"github.com/nicholas-fedor/gofi/e2e/fake/subsonictest"
	"github.com/nicholas-fedor/gofi/e2e/harness"
)

// AddJellyfin adds server to the sandbox as a music server named name. It keeps credentials in
// an encrypted secrets file locked with passphrase. It creates the file with gofi auth init when
// the sandbox has none. Then it logs in with a password through "gofi source add jellyfin". Start
// gofi with the same [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - name: the source name, such as Den.
//   - server: the fake server.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func AddJellyfin(
	ctx context.Context, sb *harness.Sandbox, name string, server *jellyfintest.Fake, passphrase string,
) error {
	_, err := runLocked(ctx, sb, passphrase,
		passphrase+"\n"+server.Password+"\n",
		"source", "add", "jellyfin", name, server.URL(), "--user", server.User)

	return err
}

// LinkLastfm links Last.fm in the sandbox through "gofi scrobble lastfm login", with the API
// account of [lastfmtest.E2EAccount]. It runs against the fake that GOFI_E2E_LASTFM_URL names,
// which must allow every token at once with [lastfmtest.Fake.AllowAll]. It keeps the credentials
// in an encrypted secrets file locked with passphrase. It creates the file with gofi auth init
// when the sandbox has none. Start gofi with the same [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox, whose environment names the fake.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - string: what the command printed, the authorization page among it.
//   - error: the command failure.
func LinkLastfm(ctx context.Context, sb *harness.Sandbox, passphrase string) (string, error) {
	stdin := passphrase + "\n" + lastfmtest.Key + "\n" + lastfmtest.Secret + "\n"

	return runLocked(ctx, sb, passphrase, stdin, "scrobble", "lastfm", "login")
}

// LinkListenBrainz links ListenBrainz in the sandbox with the token, through
// "gofi scrobble listenbrainz login". The command checks the token with the fake that
// GOFI_E2E_LISTENBRAINZ_URL names. It keeps the token in an encrypted secrets file locked with
// passphrase. It creates the file with gofi auth init when the sandbox has none. Start gofi with
// the same [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox, whose environment names the fake.
//   - token: the ListenBrainz token.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func LinkListenBrainz(ctx context.Context, sb *harness.Sandbox, token, passphrase string) error {
	_, err := runLocked(ctx, sb, passphrase,
		passphrase+"\n"+token+"\n", "scrobble", "listenbrainz", "login")

	return err
}

// AddPlex adds the account's only Plex server to the sandbox as a music server with the source
// name passed in, through "gofi source add plex". gofi signs in through the plex.tv that
// GOFI_E2E_PLEX_TV names in [harness.Options.Env], such as the fake in e2e/fake/plextest. The fake
// approves the sign-in. It keeps credentials in an encrypted secrets file locked with passphrase.
// It creates the file with gofi auth init when the sandbox has none. Start gofi with the same
// [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - name: the source name, such as Den.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func AddPlex(ctx context.Context, sb *harness.Sandbox, name, passphrase string) error {
	_, err := runLocked(ctx, sb, passphrase,
		passphrase+"\n", "source", "add", "plex", name)

	return err
}

// AddPodcast subscribes the sandbox to host's podcast, with gofi podcast add.
//
// Parameters:
//   - ctx: bounds the command.
//   - sb: the sandbox.
//   - host: the fake host.
//
// Returns:
//   - error: the command failure.
func AddPodcast(ctx context.Context, sb *harness.Sandbox, host *podcasttest.Host) error {
	_, err := sb.Run(ctx, "", "podcast", "add", host.URL())
	if err != nil {
		return fmt.Errorf("add the podcast: %w", err)
	}

	return nil
}

// AddStation adds station to the sandbox's stations as name, with gofi radio add.
//
// Parameters:
//   - ctx: bounds the command.
//   - sb: the sandbox.
//   - name: what the user calls the station.
//   - station: the fake station.
//
// Returns:
//   - error: the command failure.
func AddStation(ctx context.Context, sb *harness.Sandbox, name string, station *stationtest.Station) error {
	_, err := sb.Run(ctx, "", "radio", "add", name, station.URL())
	if err != nil {
		return fmt.Errorf("add the station: %w", err)
	}

	return nil
}

// AddSubsonic adds server to the sandbox as a music server named name. It keeps credentials in
// an encrypted secrets file locked with passphrase. It creates the file with gofi auth init when
// the sandbox has none. Then it logs in with gofi source add subsonic. Start gofi with the same
// [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - name: the source name, such as Navidrome.
//   - server: the fake server.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func AddSubsonic(
	ctx context.Context, sb *harness.Sandbox, name string, server *subsonictest.Fake, passphrase string,
) error {
	_, err := runLocked(ctx, sb, passphrase,
		passphrase+"\n"+server.Password+"\n",
		"source", "add", "subsonic", name, server.URL(), "--user", server.User)

	return err
}

// AddSubsonicKey adds server to the sandbox as a music server named name, as [AddSubsonic] does,
// but signs in with the server's API key rather than a password.
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - name: the source name, such as Navidrome.
//   - server: the fake server.
//   - passphrase: the secrets file's passphrase.
//
// Returns:
//   - error: the command failure.
func AddSubsonicKey(
	ctx context.Context, sb *harness.Sandbox, name string, server *subsonictest.Fake, passphrase string,
) error {
	_, err := runLocked(ctx, sb, passphrase,
		passphrase+"\n"+server.APIKey+"\n",
		"source", "add", "subsonic", name, server.URL(), "--api-key")

	return err
}

// AddYouTube turns YouTube on in the sandbox with "gofi source add youtube", which runs the fake
// yt-dlp for its version.
//
// Parameters:
//   - ctx: bounds the command.
//   - sb: the sandbox, whose PATH holds the fake.
//   - flags: the command's flags, such as "--cookies-from-browser firefox", or none for no account.
//
// Returns:
//   - error: the command failure.
func AddYouTube(ctx context.Context, sb *harness.Sandbox, flags ...string) error {
	_, err := sb.Run(ctx, "", append([]string{"source", "add", "youtube"}, flags...)...)
	if err != nil {
		return fmt.Errorf("add YouTube: %w", err)
	}

	return nil
}

// AddYouTubeGoogle turns YouTube on in the sandbox with "gofi source add youtube --google". The
// command runs the fake yt-dlp for its version. It signs in to the Google that GOFI_E2E_GOOGLE
// names in [harness.Options.Env], such as the fake in e2e/fake/googletest. That fake approves the
// sign-in. The passphrase of the secrets file, then the OAuth client's ID and secret, go on
// standard input in the order the command reads them. It keeps the client and the refresh token
// in an encrypted secrets file locked with passphrase. It creates the file with gofi auth init
// when the sandbox has none. Start gofi with the same [harness.Options.Passphrase].
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox, whose PATH holds the fake yt-dlp.
//   - passphrase: the secrets file's passphrase.
//   - id: the OAuth client ID.
//   - secret: the OAuth client secret.
//   - flags: more of the command's flags, such as "--cookies-from-browser firefox".
//
// Returns:
//   - error: the command failure.
func AddYouTubeGoogle(ctx context.Context, sb *harness.Sandbox, passphrase, id, secret string, flags ...string) error {
	answers := strings.Join([]string{passphrase, id, secret, ""}, "\n")

	args := append([]string{"source", "add", "youtube", "--google"}, flags...)

	_, err := runLocked(ctx, sb, passphrase, answers, args...)

	return err
}

// runLocked runs a gofi command that keeps credentials in the sandbox's encrypted secrets file,
// which it creates with gofi auth init when the sandbox has none.
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - passphrase: the secrets file's passphrase.
//   - stdin: the command's answers, the passphrase first.
//   - args: the arguments after gofi.
//
// Returns:
//   - string: what the command printed.
//   - error: the failure to create the file or to run the command.
func runLocked(ctx context.Context, sb *harness.Sandbox, passphrase, stdin string, args ...string) (string, error) {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return "", fmt.Errorf("create the secrets file: %w", err)
	}

	output, err := sb.Run(ctx, stdin, args...)
	if err != nil {
		return output, fmt.Errorf("add the credentials: %w", err)
	}

	return output, nil
}
