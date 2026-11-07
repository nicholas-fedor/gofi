// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

//go:build e2e

package setup

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec" //nolint:depguard // The harness runs the gofi binary under test.
	"regexp"
	"strings"

	"github.com/nicholas-fedor/gofi/e2e/harness"
)

var (
	// signInLink finds the sign-in link gofi source add soundcloud prints.
	signInLink = regexp.MustCompile(`^ {2}(http\S+/authorize\?\S+)$`)
	// errNoLink is returned when gofi source add soundcloud ends without printing its link.
	errNoLink = errors.New("gofi source add soundcloud printed no sign-in link")
	// errNoRedirect is returned when the fake's sign-in page answers without a redirect.
	errNoRedirect = errors.New("the sign-in page answered without a redirect")
)

// AddSoundCloud adds a SoundCloud source in the sandbox with gofi source add soundcloud, against
// the fake SoundCloud GOFI_E2E_SOUNDCLOUD names in env. It finishes the sign-in by pasting the
// address the browser ends on, as a user whose browser runs on another machine does. The
// passphrase of the secrets file, then the app's client ID and secret, go on standard input as
// the command asks for them. Then it reads the link the command prints and opens it as the
// browser does, without following the redirect. It pastes the address the redirect names. It
// creates the secrets file with gofi auth init when the sandbox has none.
//
// Parameters:
//   - ctx: bounds the commands.
//   - sb: the sandbox.
//   - env: more environment, such as GOFI_E2E_SOUNDCLOUD.
//   - passphrase: the secrets file's passphrase.
//   - id: the app's client ID.
//   - secret: the app's client secret.
//
// Returns:
//   - string: the command's output.
//   - error: the command's failure, or a failure when the command ends without printing its
//     link.
func AddSoundCloud(
	ctx context.Context, sb *harness.Sandbox, env []string, passphrase, id, secret string,
) (string, error) {
	err := sb.InitSecrets(ctx, passphrase)
	if err != nil {
		return "", fmt.Errorf("add SoundCloud: %w", err)
	}

	cmd := exec.CommandContext(ctx, sb.Binary, "source", "add", "soundcloud") //nolint:gosec // The binary under test.

	cmd.Dir, cmd.Env = sb.Home, append(sb.Env(), env...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", fmt.Errorf("add SoundCloud: %w", err)
	}

	reader, writer := io.Pipe()

	cmd.Stdout, cmd.Stderr = writer, writer

	err = cmd.Start()
	if err != nil {
		return "", fmt.Errorf("add SoundCloud: %w", err)
	}

	_, err = io.WriteString(stdin, passphrase+"\n"+id+"\n"+secret+"\n")
	if err != nil {
		return "", errors.Join(fmt.Errorf("add SoundCloud: %w", err), cmd.Wait())
	}

	done := make(chan error, 1)

	go func() {
		waitErr := cmd.Wait()

		_ = writer.Close()

		done <- waitErr
	}()

	output, pasteErr := pasteSignIn(ctx, reader, stdin)

	_ = stdin.Close()

	rest, _ := io.ReadAll(reader) //nolint:errcheck // The pipe ends with the command.

	output += string(rest)

	err = errors.Join(pasteErr, <-done)
	if err != nil {
		return output, fmt.Errorf("gofi source add soundcloud: %w\n%s", err, output)
	}

	return output, nil
}

// pasteSignIn reads the command's output until its sign-in link and opens the link as the
// browser does. Then it pastes the address the redirect names on the command's standard input.
//
// Parameters:
//   - ctx: bounds the browser's request.
//   - output: the command's output.
//   - stdin: the command's standard input.
//
// Returns:
//   - string: the output read.
//   - error: a failure when the output ends without the sign-in link, or the browser's failure.
func pasteSignIn(ctx context.Context, output io.Reader, stdin io.Writer) (string, error) {
	lines := bufio.NewScanner(output)

	var seen strings.Builder

	for lines.Scan() {
		line := lines.Text()
		seen.WriteString(line + "\n")

		found := signInLink.FindStringSubmatch(line)
		if found == nil {
			continue
		}

		back, err := Browse(ctx, found[1])
		if err != nil {
			return seen.String(), err
		}

		_, err = io.WriteString(stdin, back+"\n")
		if err != nil {
			return seen.String(), fmt.Errorf("paste the address: %w", err)
		}

		return seen.String(), nil
	}

	return seen.String(), errNoLink
}

// Browse opens a sign-in link as the browser does, without following its redirect. A user whose
// browser runs on another machine does this before pasting the address it ended on.
//
// Parameters:
//   - ctx: bounds the request.
//   - link: the link.
//
// Returns:
//   - string: the address the redirect names.
//   - error: the request's failure, or an answer that is no redirect.
func Browse(ctx context.Context, link string) (string, error) {
	browser := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, link, http.NoBody)
	if err != nil {
		return "", fmt.Errorf("open the sign-in link: %w", err)
	}

	resp, err := browser.Do(req)
	if err != nil {
		return "", fmt.Errorf("open the sign-in link: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	location := resp.Header.Get("Location")
	if location == "" {
		return "", fmt.Errorf("open the sign-in link: %w: HTTP %d", errNoRedirect, resp.StatusCode)
	}

	return location, nil
}
