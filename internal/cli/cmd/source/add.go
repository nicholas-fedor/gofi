// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package source

import (
	"cmp"
	"context"
	"fmt"
	"io"
	"slices"

	youtubelogin "github.com/nicholas-fedor/gofi/internal/source/youtube/login"

	"github.com/spf13/cobra"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/accounts/manager"
	"github.com/nicholas-fedor/gofi/internal/cli/cmd/source/steps"
	"github.com/nicholas-fedor/gofi/internal/cli/flags/root"
	sourceflags "github.com/nicholas-fedor/gofi/internal/cli/flags/source"
	"github.com/nicholas-fedor/gofi/internal/cli/output"
	"github.com/nicholas-fedor/gofi/internal/cli/owner"
	"github.com/nicholas-fedor/gofi/internal/httpx"
	"github.com/nicholas-fedor/gofi/internal/session"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source/youtube/browsers"
)

// preparer checks and fills what a kind takes beyond its flags, such as the browser a YouTube
// source reads, before anything is asked.
type preparer func(name string, af *sourceflags.AddFlags, values map[string]string) error

// reporter writes what source add says once it added a source.
type reporter func(out io.Writer, added *addedSource) error

// addRequest is an add source add makes, once checked.
type addRequest struct {
	// values are the text fields the sign-in takes, by field name.
	values map[string]string
	// name is the source's name.
	name string
	// method is the sign-in method.
	method string
}

// addedSource is a source source add added, as its report reads it.
type addedSource struct {
	// account is the source as stored.
	account *accounts.Account
	// found is what the sign-in found.
	found *signin.Result
	// values are the text fields the sign-in took, by field name.
	values map[string]string
	// note is what the kind noted, such as yt-dlp's version.
	note string
	// name is the source's name.
	name string
}

// plainWarning warns about credentials sent over plain http outside a private network.
const plainWarning = "Warning: the address is plain http outside a private network, so credentials travel " +
	"unencrypted. Use https if the server offers it.\n"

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

	kinds := manager.NewConnector(deps.Kinds)

	for i := range additions {
		decl := accounts.DeclarationOf(additions[i].kind, kinds)

		cmd.AddCommand(addSubcommand(rootFlags, &additions[i], &decl, deps))
	}

	return cmd
}

// addSubcommand returns the source add subcommand of one kind, as its addition and the kind's
// declaration declare it. NAME is optional for a kind that names its sources itself.
//
// Parameters:
//   - rootFlags: the root flags.
//   - add: the kind's addition.
//   - decl: the declaration of the kind, or the zero one for a kind the commands were not given.
//   - deps: the kinds the subcommand signs in with, and the yt-dlp it checks.
//
// Returns:
//   - *cobra.Command: the subcommand.
func addSubcommand(rootFlags *root.Flags, add *addition, decl *accounts.Declaration, deps Deps) *cobra.Command {
	var addFlags sourceflags.AddFlags

	args := cobra.ExactArgs(1 + len(add.args))
	if decl.DefaultName != "" {
		args = cobra.MaximumNArgs(1)
	}

	long := ""
	if add.long != nil {
		long = add.long(decl)
	}

	cmd := &cobra.Command{
		Use:     add.use,
		Short:   add.short,
		Long:    long,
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

// addSource signs in to a new source of a kind and adds it through the accounts manager. It checks
// what the add takes before anything is asked, signs in, and stores the source only once the
// service accepts the sign-in. A kind that names its sources itself takes a free variant of its
// name when the user names none.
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
//   - error: a name the manager refuses, what the addition's method refuses, the store's or the
//     prompt's failure, a sign-in failure as the addition names it, or the database or secrets
//     failure.
func addSource(
	ctx context.Context, out io.Writer, sess *session.Session, add *addition, name string, args []string,
	af *sourceflags.AddFlags, opts *options,
) error {
	accts := opts.managerFor(sess)

	req, err := checkAdd(ctx, out, accts, add, name, args, af)
	if err != nil {
		return err
	}

	flow, note, err := beginAdd(ctx, out, accts, add, req, opts)
	if err != nil {
		return err
	}

	conn, found, err := accts.Add(ctx, add.kind, req.name, flow)
	if err != nil {
		return fmt.Errorf("add %s: %w", req.name, err)
	}

	stored, err := accts.ByKey(ctx, conn.Key)
	if err != nil {
		return fmt.Errorf("add %s: %w", req.name, err)
	}

	return add.added(out, &addedSource{
		account: &stored, found: &found, values: req.values, note: note, name: req.name,
	})
}

// checkAdd checks what an add takes before anything is asked. The manager first refuses a kind
// that is not ready, such as YouTube without yt-dlp. Then it refuses a name no source may take or
// another source has. Last, checkAdd refuses what the flags leave out. It fills the fields the
// arguments and the flags give, and warns about a server at plain http outside a private network.
//
// Parameters:
//   - ctx: bounds the name's check.
//   - out: where the warning goes.
//   - accts: the accounts manager.
//   - add: the kind's addition.
//   - name: the source's name, or "" for the kind's own.
//   - args: the arguments after NAME.
//   - af: the flags.
//
// Returns:
//   - *addRequest: the add to make.
//   - error: the kind's or the name's refusal, what the addition refuses, or the warning's
//     failure.
func checkAdd(
	ctx context.Context, out io.Writer, accts *manager.Manager, add *addition, name string, args []string,
	af *sourceflags.AddFlags,
) (*addRequest, error) {
	newName, err := accts.CheckNew(ctx, add.kind, name)
	if err != nil {
		decl, declErr := accts.Declaration(add.kind)
		if declErr != nil {
			return nil, declErr
		}

		return nil, addRefused(add, cmp.Or(name, decl.DefaultName), err)
	}

	name = newName

	method, err := add.method(af)
	if err != nil {
		return nil, err
	}

	values := map[string]string{signin.FieldUser: af.User, signin.FieldServer: af.Server}

	for i, field := range add.args {
		if i < len(args) {
			values[field] = args[i]
		}
	}

	if add.prepare != nil {
		err = add.prepare(name, af, values)
		if err != nil {
			return nil, err
		}
	}

	if rawURL := values[signin.FieldURL]; rawURL != "" {
		err = warnPlain(out, rawURL)
		if err != nil {
			return nil, err
		}
	}

	return &addRequest{values: values, name: name, method: method}, nil
}

// beginAdd signs in to the new source. It opens the secrets store before it asks on the terminal
// for each secret the sign-in method declares, never as a flag, so no secret has nowhere to go.
// Then it starts the sign-in through the manager and takes its steps.
//
// Parameters:
//   - ctx: bounds the questions and the sign-in.
//   - out: where the steps show.
//   - accts: the accounts manager.
//   - add: the kind's addition.
//   - req: the add.
//   - opts: the prompt and the yt-dlp check.
//
// Returns:
//   - signin.Flow: the sign-in, done, for the manager to store.
//   - string: what the kind notes for the report, such as yt-dlp's version.
//   - error: the store's or the prompt's failure, or a sign-in failure as the addition names it.
//
//nolint:ireturn // The manager takes the sign-in as a flow.
func beginAdd(
	ctx context.Context, out io.Writer, accts *manager.Manager, add *addition, req *addRequest, opts *options,
) (signin.Flow, string, error) {
	decl, err := accts.Declaration(add.kind)
	if err != nil {
		return nil, "", err
	}

	declared, err := signin.MethodNamed(decl.Methods, req.method)
	if err != nil {
		return nil, "", err //nolint:wrapcheck // signin names the method it does not know.
	}

	if slices.ContainsFunc(declared.Fields, func(field signin.Field) bool { return field.Secret }) {
		_, err = accts.OpenSecrets(ctx)
		if err != nil {
			return nil, "", err
		}
	}

	given, err := steps.AskSecrets(ctx, declared, add.questions, req.values[signin.FieldUser], opts.stepOptions())
	if err != nil {
		return nil, "", err //nolint:wrapcheck // The question names what it asked.
	}

	flow, err := accts.Begin(ctx, add.kind, req.method, declared.Inputs(req.values, given))
	if err != nil {
		return nil, "", add.failed(req.name, req.method, err)
	}

	note := ""
	if add.note != nil {
		note, err = add.note(ctx, opts)
		if err != nil {
			_ = flow.Close()

			return nil, "", fmt.Errorf("add %s: %w", req.name, err)
		}
	}

	flow, err = add.steps.Take(ctx, out, flow, opts.stepOptions())
	if err != nil {
		return nil, "", add.failed(req.name, req.method, err)
	}

	return flow, note, nil
}

// warnPlain warns about an address at plain http outside a private network.
//
// Parameters:
//   - out: where the warning goes.
//   - rawURL: the address.
//
// Returns:
//   - error: the write failure.
func warnPlain(out io.Writer, rawURL string) error {
	if !httpx.PlainPublic(rawURL) {
		return nil
	}

	return output.Line(out, plainWarning)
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

// addedYouTube reports a YouTube source added, with how it reaches the account. The source plays
// through yt-dlp and shows in gofi from its next start.
//
// Parameters:
//   - out: where the report goes.
//   - added: the source added, whose note is yt-dlp's version.
//
// Returns:
//   - error: the source's sign-in gofi cannot read, or the write failure.
func addedYouTube(out io.Writer, added *addedSource) error {
	login, err := youtubelogin.Of(added.account)
	if err != nil {
		return fmt.Errorf("add %s: %w", added.name, err)
	}

	switch {
	case login.Google:
		return output.Line(out, "Added %s (%s), which plays YouTube through yt-dlp %s. It shows in gofi from its "+
			"next start.\n", added.name, login.Summary(), added.note)
	case login.Cookies != nil:
		return output.Line(out, "Added %s, which plays YouTube through yt-dlp %s with cookies from %s. It shows "+
			"in gofi from its next start.\n", added.name, added.note, browsers.Title(login.Cookies.Browser))
	default:
		return output.Line(out, "Added %s, which plays YouTube through yt-dlp %s. It shows in gofi from its next "+
			"start.\n", added.name, added.note)
	}
}
