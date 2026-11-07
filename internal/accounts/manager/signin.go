// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package manager

import (
	"context"
	"fmt"

	"github.com/nicholas-fedor/gofi/internal/accounts"
	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// primed is a flow whose first step was taken already, such as one a sign-in again started to
// learn whether the source's kept credentials serve. Its steps go on from that step.
type primed struct {
	signin.Flow

	// first is the step taken already, until Next hands it out.
	first signin.Step
}

// The primed flow is a flow.
var _ signin.Flow = (*primed)(nil)

// Begin starts signing in to a new source of kind with method. It first refuses a kind that is
// not ready to add, such as YouTube without yt-dlp. For a method that keeps credentials, it then
// opens the secrets store, so the user approves nothing that cannot be kept. The caller shows the
// user each [signin.Prompt] the flow hands out. Then it hands the flow to [Manager.Add] or closes
// it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - kind: the source's kind, such as [accounts.KindSubsonic].
//   - method: the sign-in method, one the kind offers.
//   - in: what the user gave.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: [ErrUnknownKind], the kind's refusal that it is not ready, the secrets store
//     failure, or the kind's failure, such as [signin.ErrUnknownMethod].
//
//nolint:ireturn // The kind hands out the flow of its sign-in.
func (m *Manager) Begin(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Flow, error) {
	signer, err := m.kind(kind)
	if err != nil {
		return nil, err
	}

	err = signer.Ready(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // The kind's refusal says what is missing.
	}

	if signer.Keeps(method) {
		_, err = m.OpenSecrets(ctx)
		if err != nil {
			return nil, err
		}
	}

	flow, err := signer.Begin(ctx, method, in, nil, nil, m.http)
	if err != nil {
		return nil, err //nolint:wrapcheck // The kind's failure says what failed.
	}

	return flow, nil
}

// BeginAgain starts signing in to the source with key again, as [Manager.Begin] does, and also
// opens the secrets store for a source that keeps credentials. It asks no readiness of the kind,
// so a sign-in again can repair a source. The kind starts from the source's account and its
// stored credentials, such as the device its tokens are tied to. BeginAgain takes the sign-in's
// first step, so credentials the source keeps that do not serve fail before the user is shown
// anything. The flow hands out that step first. The caller hands the flow to
// [Manager.SignInAgain] or [Manager.EditSignIn], or closes it.
//
// Parameters:
//   - ctx: bounds the calls.
//   - key: the source's key.
//   - method: the sign-in method, one the source's kind offers.
//   - in: what the user gave.
//
// Returns:
//   - signin.Flow: the sign-in, past its first step.
//   - error: the secrets store failure, [accounts.ErrNoAccount], [ErrUnknownKind], or the
//     failure of the kind's start or of the first step.
//
//nolint:ireturn // The kind hands out the flow of its sign-in.
func (m *Manager) BeginAgain(ctx context.Context, key, method string, in *signin.Inputs) (signin.Flow, error) {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return nil, err
	}

	signer, err := m.kind(acct.Kind)
	if err != nil {
		return nil, err
	}

	var creds secrets.Store

	if signer.Keeps(method) || len(acct.Fields) > 0 {
		creds, err = m.OpenSecrets(ctx)
		if err != nil {
			return nil, err
		}
	}

	flow, err := signer.Begin(ctx, method, in, &acct, creds, m.http)
	if err != nil {
		return nil, err //nolint:wrapcheck // The kind's failure says what failed.
	}

	first, err := flow.Next(ctx)
	if err != nil {
		_ = flow.Close()

		return nil, err //nolint:wrapcheck // The sign-in's failure says what failed.
	}

	return &primed{Flow: flow, first: first}, nil
}

// Check signs in to the source with key with its stored credentials and stores nothing, so it
// works beside a running gofi. A credential the sign-in renews serves the check alone, unless the
// kind's check spends the credential it signs in with. Then the check stores the one that
// replaces it, and the caller holds the instance lock.
//
// Parameters:
//   - ctx: bounds the reads and the sign-in.
//   - key: the source's key.
//
// Returns:
//   - signin.Result: what the sign-in found, such as the software the service runs.
//   - error: [accounts.ErrNoAccount], [ErrUnknownKind], the secrets store failure, or the
//     sign-in's failure.
func (m *Manager) Check(ctx context.Context, key string) (signin.Result, error) {
	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return signin.Result{}, err
	}

	kind, err := m.kind(acct.Kind)
	if err != nil {
		return signin.Result{}, err
	}

	var creds secrets.Store

	if len(acct.Fields) > 0 {
		creds, err = m.OpenSecrets(ctx)
		if err != nil {
			return signin.Result{}, err
		}

		if !kind.Declaration().RenewsOnCheck {
			creds = readOnlySecrets{store: creds}
		}
	}

	//nolint:wrapcheck // accounts errors already say what failed.
	return accounts.Check(ctx, creds, kind, &acct, m.http)
}

// Test signs in to a source of kind as adding it would, and stores nothing. The method asks
// nothing of the user beyond what in gives, such as a password.
//
// Parameters:
//   - ctx: bounds the sign-in.
//   - kind: the source's kind, such as [accounts.KindSubsonic].
//   - method: the sign-in method, one the kind offers.
//   - in: what the user gave.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - error: [ErrUnknownKind], [signin.ErrNeedsUser], or the sign-in's failure.
func (m *Manager) Test(ctx context.Context, kind, method string, in *signin.Inputs) (signin.Result, error) {
	signer, err := m.kind(kind)
	if err != nil {
		return signin.Result{}, err
	}

	//nolint:wrapcheck // accounts errors already say what failed.
	return accounts.SignIn(ctx, signer, method, in, nil, nil, m.http)
}

// Add takes the last step of a sign-in [Manager.Begin] started. It stores the source under name,
// or with no name given, under one no source has, built from the name the sign-in found. Then it
// builds the source's server and registers its player, as startup does. A cancel stops the step,
// such as a wait for the user's approval, but not the add that follows it. The secrets store
// opens only for a sign-in that found credentials.
//
// Parameters:
//   - ctx: bounds the step.
//   - kind: the source's kind, the one the sign-in began with.
//   - name: the name [Manager.CheckNewName] gave, or "" for a name built from the sign-in.
//   - flow: the sign-in, whose prompts the user was shown. Add closes it.
//
// Returns:
//   - source.Connection: the source's connection, whose Err says why its server could not be built
//     when that failed after the add.
//   - signin.Result: what the sign-in found.
//   - error: the secrets store failure, the sign-in's failure, a name [accounts.Add] refuses, or
//     the database or secrets failure. Nothing is stored then.
func (m *Manager) Add(
	ctx context.Context, kind, name string, flow signin.Flow,
) (source.Connection, signin.Result, error) {
	found, ctx, cancel, err := approved(ctx, flow)
	if err != nil {
		return source.Connection{}, signin.Result{}, err
	}

	defer cancel()

	var creds secrets.Store

	if len(found.Secrets) > 0 {
		creds, err = m.OpenSecrets(ctx)
		if err != nil {
			return source.Connection{}, signin.Result{}, err
		}
	}

	if name == "" {
		name, err = m.FreeName(ctx, found.Name)
		if err != nil {
			return source.Connection{}, signin.Result{}, err
		}
	}

	added, err := accounts.Record(ctx, m.db, creds, kind, name, &found)
	if err != nil {
		return source.Connection{}, signin.Result{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return m.Enlist(ctx, creds, &added), found, nil
}

// SignInAgain takes the last step of a sign-in [Manager.BeginAgain] started for the source with
// key. It stores the new credentials and address for the source through [accounts.RecordAgain], which
// keeps its ID and name. Then it builds the source's server again. A cancel stops the step but
// not the store that follows it.
//
// Parameters:
//   - ctx: bounds the step.
//   - key: the source's key.
//   - flow: the sign-in, whose prompts the user was shown. SignInAgain closes it.
//
// Returns:
//   - source.Connection: the source's new connection.
//   - error: the sign-in's failure, the secrets store failure, [accounts.ErrNoAccount], or the database
//     or secrets failure.
func (m *Manager) SignInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error) {
	found, ctx, cancel, err := approved(ctx, flow)
	if err != nil {
		return source.Connection{}, err
	}

	defer cancel()

	creds, err := m.OpenSecrets(ctx)
	if err != nil {
		return source.Connection{}, err
	}

	acct, err := m.ByKey(ctx, key)
	if err != nil {
		return source.Connection{}, err
	}

	relinked, err := accounts.RecordAgain(ctx, m.db, creds, &acct, &found)
	if err != nil {
		return source.Connection{}, err //nolint:wrapcheck // accounts errors already say what failed.
	}

	return m.Enlist(ctx, creds, &relinked), nil
}

// Next hands out the step taken already, then the flow's own.
//
// Parameters:
//   - ctx: bounds the flow's own step.
//
// Returns:
//   - signin.Step: the step.
//   - error: the flow's failure.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (p *primed) Next(ctx context.Context) (signin.Step, error) {
	if p.first != nil {
		step := p.first

		p.first = nil

		return step, nil
	}

	return p.Flow.Next(ctx) //nolint:wrapcheck // The flow's failure says what failed.
}

// kind returns the kind of the sources named kind.
//
// Parameters:
//   - kind: the kind's name, such as [accounts.KindSubsonic].
//
// Returns:
//   - Kind: the kind.
//   - error: [ErrUnknownKind] for a kind the manager was not given.
//
//nolint:ireturn // The manager holds each kind by the Kind contract.
func (m *Manager) kind(kind string) (accounts.Kind, error) {
	signer, ok := m.connector.kinds[kind]
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrUnknownKind, kind)
	}

	return signer, nil
}

// approved takes the last step of a flow the user was shown the prompts of, such as a wait for
// the user's approval. It then returns a context for storing what the step found, which a cancel
// of ctx does not end. A sign-in the user approved is kept even when the dialog that asked
// closes.
//
// Parameters:
//   - ctx: bounds the step.
//   - flow: the sign-in, which approved closes.
//
// Returns:
//   - signin.Result: what the sign-in found.
//   - [context.Context]: the context for the store, which ends two minutes after the step at most.
//   - [context.CancelFunc]: releases the context, or nil on a failure.
//   - error: the sign-in's failure.
func approved(ctx context.Context, flow signin.Flow) (signin.Result, context.Context, context.CancelFunc, error) {
	found, err := signin.Finish(ctx, flow)
	if err != nil {
		return signin.Result{}, nil, nil, err //nolint:wrapcheck // The sign-in's failure says what failed.
	}

	finishing, cancel := accounts.Finishing(ctx)

	return found, finishing, cancel, nil
}
