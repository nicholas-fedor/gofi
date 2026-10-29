// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package designtest

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"sync"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/signin"
	"github.com/nicholas-fedor/gofi/internal/source"
	"github.com/nicholas-fedor/gofi/internal/source/accounts"
	soundcloudkind "github.com/nicholas-fedor/gofi/internal/source/kinds/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud"
	"github.com/nicholas-fedor/gofi/internal/source/soundcloud/soundcloudtest"
)

// SoundCloud starts real sign-ins against a fake SoundCloud, each listening on a loopback port
// of its own. It finishes them as the accounts manager does. It records its calls and the
// prompts the sign-ins hand out. It adds and signs in to the source Source names.
type SoundCloud struct {
	// StartErr fails the starts.
	StartErr error
	// AddErr fails the adds after the wait, and the renames.
	AddErr error
	// Fake is the fake SoundCloud the sign-ins reach.
	Fake *soundcloudtest.Fake
	// Listen is the address the sign-ins listen on, or "" for a port of each sign-in's own, which
	// no other listener of the test run takes once the sign-in stops.
	Listen string
	// calls lists the calls, in order.
	calls []string
	// prompts are the first steps of the sign-ins started.
	prompts []signin.Prompt
	// flows are the sign-ins started.
	flows []signin.Flow
	// Source is the source the adds and sign-ins hand back.
	Source source.Connection
	// mu guards calls, prompts and flows.
	mu sync.Mutex
}

// recordedFlow is a sign-in whose first step the fake records.
type recordedFlow struct {
	signin.Flow

	// fake records the first step.
	fake *SoundCloud
}

// NewSoundCloud returns a manager of SoundCloud sources against a fresh fake SoundCloud. Each of
// its sign-ins listens on a port of its own, and it adds src. The sign-ins it started stop
// listening as the test ends.
//
// Parameters:
//   - t: the test.
//   - src: the source the adds and sign-ins hand back.
//
// Returns:
//   - *SoundCloud: the manager.
func NewSoundCloud(t *testing.T, src *source.Connection) *SoundCloud {
	t.Helper()

	fake := &SoundCloud{
		Source: *src, StartErr: nil, AddErr: nil, Fake: soundcloudtest.New(t, nil), Listen: "",
		calls: nil, prompts: nil, flows: nil, mu: sync.Mutex{},
	}

	t.Cleanup(func() {
		fake.mu.Lock()
		defer fake.mu.Unlock()

		for _, flow := range fake.flows {
			_ = flow.Close()
		}
	})

	return fake
}

// Add finishes the sign-in and hands back Source, or AddErr.
//
// Parameters:
//   - ctx: bounds the wait.
//   - flow: the sign-in.
//
// Returns:
//   - source.Connection: Source.
//   - signin.Result: what the sign-in found.
//   - error: the wait's failure, or AddErr.
func (f *SoundCloud) Add(ctx context.Context, _ string, flow signin.Flow) (source.Connection, signin.Result, error) {
	found, err := signin.Finish(ctx, flow)
	if err != nil {
		//nolint:wrapcheck // The fake hands back the wait's failure, as the manager does.
		return source.Connection{}, signin.Result{}, err
	}

	f.record("add " + found.User)

	return f.Source, found, f.AddErr
}

// Begin records the start. It starts a sign-in against the fake on Listen, with the app in gives.
//
// Parameters:
//   - ctx: bounds the start.
//   - method: the sign-in method.
//   - in: the app.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: StartErr, or the start's failure.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *SoundCloud) Begin(ctx context.Context, _, method string, in *signin.Inputs) (signin.Flow, error) {
	f.record("start " + in.Secrets[soundcloudkind.FieldClientID].Reveal())

	return f.started(ctx, method, in)
}

// BeginAgain records the start and starts a sign-in with the fake's own app, as a source keeps
// it.
//
// Parameters:
//   - ctx: bounds the start.
//   - key: the source's key.
//   - method: the sign-in method.
//
// Returns:
//   - signin.Flow: the sign-in.
//   - error: StartErr, or the start's failure.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *SoundCloud) BeginAgain(ctx context.Context, key, method string, _ *signin.Inputs) (signin.Flow, error) {
	f.record("start again " + key)

	return f.started(ctx, method, &signin.Inputs{Text: nil, Secrets: map[string]secrets.Secret{
		soundcloudkind.FieldClientID:     secrets.New(soundcloudtest.ClientID),
		soundcloudkind.FieldClientSecret: secrets.New(soundcloudtest.ClientSecret),
	}})
}

// Called returns the calls so far.
//
// Returns:
//   - []string: the calls, in order.
func (f *SoundCloud) Called() []string {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]string(nil), f.calls...)
}

// Prompts returns the first steps of the sign-ins started so far.
//
// Returns:
//   - []signin.Prompt: the steps, in order.
func (f *SoundCloud) Prompts() []signin.Prompt {
	f.mu.Lock()
	defer f.mu.Unlock()

	return append([]signin.Prompt(nil), f.prompts...)
}

// Rename records the rename and hands back the account under its new name.
//
// Parameters:
//   - key: the source's key.
//   - name: the new name.
//
// Returns:
//   - accounts.Account: the account under name.
//   - error: AddErr.
func (f *SoundCloud) Rename(_ context.Context, key, name string) (accounts.Account, error) {
	f.record("rename " + key + " " + name)

	var acct accounts.Account

	acct.Kind, acct.Name, acct.InSearch = accounts.KindSoundCloud, name, true

	return acct, f.AddErr
}

// SignInAgain finishes the sign-in and hands back Source, or AddErr.
//
// Parameters:
//   - ctx: bounds the wait.
//   - key: the source's key.
//   - flow: the sign-in.
//
// Returns:
//   - source.Connection: Source.
//   - error: the wait's failure, or AddErr.
func (f *SoundCloud) SignInAgain(ctx context.Context, key string, flow signin.Flow) (source.Connection, error) {
	_, err := signin.Finish(ctx, flow)
	if err != nil {
		//nolint:wrapcheck // The fake hands back the wait's failure, as the manager does.
		return source.Connection{}, err
	}

	f.record("relink " + key)

	return f.Source, f.AddErr
}

// record keeps a call.
//
// Parameters:
//   - call: the call.
func (f *SoundCloud) record(call string) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, call)
}

// started starts a sign-in on Listen against the fake and keeps it.
//
// Parameters:
//   - ctx: bounds the start.
//   - method: the sign-in method.
//   - in: the app.
//
// Returns:
//   - signin.Flow: the sign-in, which records its first step.
//   - error: StartErr, or the start's failure.
//
//nolint:ireturn // The fake hands out the flow, as the accounts manager does.
func (f *SoundCloud) started(ctx context.Context, method string, in *signin.Inputs) (signin.Flow, error) {
	if f.StartErr != nil {
		return nil, f.StartErr
	}

	listen := f.Listen
	if listen == "" {
		var err error

		listen, err = soundcloudtest.ListenAddress(ctx)
		if err != nil {
			return nil, err //nolint:wrapcheck // The fake hands back why no port was free.
		}
	}

	flow, err := soundcloud.Kind{Listen: listen, Base: ""}.Begin(ctx, method, in, nil, nil, f.Fake.Client())
	if err != nil {
		return nil, err //nolint:wrapcheck // The fake hands back the start's failure, as the manager does.
	}

	f.mu.Lock()
	defer f.mu.Unlock()

	f.flows = append(f.flows, flow)

	return recordedFlow{Flow: flow, fake: f}, nil
}

// Next takes the sign-in's next step, and records it when it is the first.
//
// Parameters:
//   - ctx: bounds the step.
//
// Returns:
//   - signin.Step: the step.
//   - error: the step's failure.
//
//nolint:ireturn // A flow hands out the steps of every type.
func (r recordedFlow) Next(ctx context.Context) (signin.Step, error) {
	step, err := r.Flow.Next(ctx)
	if err != nil {
		return nil, err //nolint:wrapcheck // The fake hands back the flow's failure.
	}

	if prompt, ok := step.(signin.Prompt); ok {
		r.fake.mu.Lock()
		defer r.fake.mu.Unlock()

		r.fake.prompts = append(r.fake.prompts, prompt)
	}

	return step, nil
}

// ApproveInBrowser opens a sign-in's page and follows its redirect to gofi's listener, as the
// browser does on the same computer.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - page: the sign-in's page, from its first step.
func ApproveInBrowser(t *testing.T, fake *soundcloudtest.Fake, page string) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, fake.Approve(t, page), http.NoBody)
	require.NoError(t, err)

	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.NoError(t, resp.Body.Close())
}

// ApprovedWait runs a sign-in's wait while the browser opens its link and follows its redirect
// to gofi's listener. The listener serves the browser only while the wait runs. ApprovedWait
// returns what the wait delivers.
//
// Parameters:
//   - t: the test.
//   - fake: the fake SoundCloud.
//   - page: the sign-in's page, from its first step.
//   - wait: the wait's command.
//
// Returns:
//   - tea.Msg: the wait's outcome.
//
//nolint:ireturn // The wait delivers a message, of whatever type its outcome is.
func ApprovedWait(t *testing.T, fake *soundcloudtest.Fake, page string, wait tea.Cmd) tea.Msg {
	t.Helper()

	waited := make(chan tea.Msg, 1)

	go func() { waited <- wait() }()

	ApproveInBrowser(t, fake, page)

	return <-waited
}

// Listening reports whether something accepts connections on a redirect address's port.
//
// Parameters:
//   - t: the test.
//   - redirect: the redirect address.
//
// Returns:
//   - bool: whether a connection opens.
func Listening(t *testing.T, redirect string) bool {
	t.Helper()

	parsed, err := url.Parse(redirect)
	require.NoError(t, err)

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "tcp", parsed.Host)
	if err != nil {
		return false
	}

	_ = conn.Close()

	return true
}
