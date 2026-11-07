// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// preparer checks and fills what a kind takes beyond its flags, such as the browser a YouTube
// source reads. It runs before anything is asked and returns a note for its result.
type preparer func(
	ctx context.Context, name string, af *sourceflags.AddFlags, values map[string]string, opts *options,
) (string, error)

// reporter writes what source add says once it added a source.
type reporter func(out io.Writer, added *addedSource) error

// addedSource is a source source add added, as its report reads it.
type addedSource struct {
	// account is the source as stored.
	account *accounts.Account
	// found is what the sign-in found.
	found *signin.Result
	// values are the text fields the sign-in took, by field name.
	values map[string]string
	// note is what the kind's preparer noted, such as yt-dlp's version.
	note string
	// name is the source's name.
	name string
}

// addCommand returns source add, which holds one subcommand per kind of source.
//
// Parameters:
//   - rootFlags: the root flags.
//   - deps: the kinds the subcommands sign in with, and the yt-dlp they check.
//
// Returns:
//   - *cobra.Command: the command.
func addCommand(rootFlags *root.Flags, deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "add",
		Short: "Add a music server",
		Args:  cobra.NoArgs,
	}

	for i := range additions {
		cmd.AddCommand(addSubcommand(rootFlags, &additions[i], deps))
	}

	return cmd
}

// addSubcommand returns the source add subcommand of one kind, as its addition declares it.
//
// Parameters:
//   - rootFlags: the root flags.
//   - add: the kind's addition.
//   - deps: the kinds the subcommand signs in with, and the yt-dlp it checks.
//
// Returns:
//   - *cobra.Command: the subcommand.
func addSubcommand(rootFlags *root.Flags, add *addition, deps Deps) *cobra.Command {
	var addFlags sourceflags.AddFlags

	args := cobra.ExactArgs(1 + len(add.args))
	if add.defaultName != "" {
		args = cobra.MaximumNArgs(1)
	}

	cmd := &cobra.Command{
		Use:     add.use,
		Short:   add.short,
		Long:    add.long,
		Example: add.example,
		Args:    args,
		RunE: owner.Locking(rootFlags, add.running,
			func(cmd *cobra.Command, args []string, sess *session.Session) error {
				name, rest := "", args
				if len(args) > 0 {
					name, rest = args[0], args[1:]
				}

				return addSource(cmd.Context(), cmd.OutOrStdout(), sess, add, name, rest, &addFlags,
					newOptions(cmd, sess, deps))
			},
		),
	}

	if add.bind != nil {
		add.bind(&addFlags, cmd.Flags())
	}

	return cmd
}

// addSource signs in to a new source of a kind and adds it through [accounts.Record]. Before
// anything is asked, it refuses a name no source may take and what the flags leave out. It warns
// about a server at plain http outside a private network. It opens the secrets store for a
// sign-in that keeps credentials. It asks on the terminal for each secret the sign-in method
// declares, never as a flag. Then it takes the sign-in's steps. It stores nothing unless the
// service accepts the sign-in.
//
// Parameters:
//   - ctx: bounds the questions, the sign-in and the writes.
//   - out: where the warning, the steps and the result go.
//   - sess: the session, which holds the instance lock.
//   - add: the kind's addition.
//   - name: the source's name, or "" for the kind's own.
//   - args: the arguments after NAME, which fill the fields the addition names.
//   - af: the flags.
//   - opts: the kinds, the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - error: a name [accounts.CheckName] refuses, [accounts.ErrExists] for a kind with a name of
//     its own, what the addition's method refuses, a sign-in failure as the addition names it,
//     or the database or secrets failure.
func addSource(
	ctx context.Context, out io.Writer, sess *session.Session, add *addition, name string, args []string,
	af *sourceflags.AddFlags, opts *options,
) error {
	name, err := checkAddName(ctx, sess, add, name)
	if err != nil {
		return err
	}

	method, err := add.method(af)
	if err != nil {
		return err
	}

	values := map[string]string{signin.FieldUser: af.User, signin.FieldServer: af.Server}

	for i, field := range add.args {
		if i < len(args) {
			values[field] = args[i]
		}
	}

	note := ""
	if add.prepare != nil {
		note, err = add.prepare(ctx, name, af, values, opts)
		if err != nil {
			return err
		}
	}

	found, store, err := signInNew(ctx, out, add, name, method, values, opts)
	if err != nil {
		return err
	}

	stored, err := accounts.Record(ctx, sess.Store, store, add.kind, name, &found)
	if err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}

	return add.added(out, &addedSource{account: &stored, found: &found, values: values, note: note, name: name})
}

// checkAddName returns the name a new source takes, which is the kind's own when the user names
// none. It refuses a name no source may take. A kind with a name of its own is refused a name
// another source has before anything is asked.
//
// Parameters:
//   - ctx: bounds the query.
//   - sess: the session.
//   - add: the kind's addition.
//   - name: the name, or "" for the kind's own.
//
// Returns:
//   - string: the name.
//   - error: [accounts.ErrBadName], [accounts.ErrReservedName], [accounts.ErrExists], or the
//     query failure.
func checkAddName(ctx context.Context, sess *session.Session, add *addition, name string) (string, error) {
	if add.defaultName == "" {
		err := accounts.CheckName(name)
		if err != nil {
			return "", err //nolint:wrapcheck // accounts errors already say what failed.
		}

		return name, nil
	}

	if name == "" {
		name = add.defaultName
	}

	return name, checkNewName(ctx, sess, name)
}

// signInNew signs in to a new source of a kind with method and what the user gave. It takes the
// kind from the options. It warns about a server at plain http outside a private network. It
// opens the secrets store when the method keeps credentials and asks for the method's secrets.
// Then it takes the sign-in's steps on the terminal.
//
// Parameters:
//   - ctx: bounds the questions and the sign-in.
//   - out: where the warning and the steps go.
//   - add: the kind's addition.
//   - name: the source's name, for its failures.
//   - method: the sign-in method.
//   - values: the text fields, by field name.
//   - opts: the kinds, the secrets store, the prompt and the HTTP client.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - secrets.Store: the open secrets store, or nil for a method that keeps no credentials.
//   - error: the warning's, the store's or the prompt's failure, or the sign-in's failure as the
//     addition names it.
//
//nolint:ireturn // The store is the backend the user chose.
func signInNew(
	ctx context.Context, out io.Writer, add *addition, name, method string, values map[string]string, opts *options,
) (signin.Result, secrets.Store, error) {
	if rawURL := values[signin.FieldURL]; rawURL != "" {
		err := warnPlain(out, rawURL)
		if err != nil {
			return signin.Result{}, nil, err
		}
	}

	kind, err := opts.Connector.Kind(add.kind)
	if err != nil {
		return signin.Result{}, nil, err //nolint:wrapcheck // The accounts package says what failed.
	}

	declared, err := signin.MethodNamed(kind.Methods(), method)
	if err != nil {
		return signin.Result{}, nil, err //nolint:wrapcheck // signin names the method it does not know.
	}

	var store secrets.Store

	if kind.Keeps(method) {
		store, err = opts.Secrets(ctx)
		if err != nil {
			return signin.Result{}, nil, err
		}
	}

	given, err := askSecrets(ctx, declared, add.questions, values[signin.FieldUser], opts)
	if err != nil {
		return signin.Result{}, nil, err
	}

	flow, err := kind.Begin(ctx, method, declared.Inputs(values, given), nil, nil, opts.HTTP)
	if err != nil {
		return signin.Result{}, nil, add.failed(name, method, err)
	}

	found, err := add.steps.take(ctx, out, flow, opts)
	if err != nil {
		return signin.Result{}, nil, add.failed(name, method, err)
	}

	return found, store, nil
}

// addedSummary reports a server added, with what the sign-in found, such as its software.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added.
//
// Returns:
//   - error: the write failure.
func addedSummary(out io.Writer, added *addedSource) error {
	return output.Line(out, "Added %s (%s).\n", added.name, added.found.Summary)
}

// addedPlex reports a Plex server added, with the address gofi reaches it at.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added.
//
// Returns:
//   - error: the write failure.
func addedPlex(out io.Writer, added *addedSource) error {
	return output.Line(out, "Added %s (%s at %s).\n", added.name, added.found.Summary, added.account.URL)
}

// addedSoundCloud reports a SoundCloud account added, with its user. The account shows in gofi
// from its next start.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added.
//
// Returns:
//   - error: the write failure.
func addedSoundCloud(out io.Writer, added *addedSource) error {
	return output.Line(out, "Added %s (SoundCloud · %s). It shows in gofi from its next start.\n", added.name,
		added.account.User)
}
