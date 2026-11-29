// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package scrobble

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nicholas-fedor/gofi/internal/secrets"
	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/signin"
)

// fakeService is a scrobbling service whose sign-in takes one token. A service with an allowed
// channel shows a page first and then waits until the channel closes, as a service the user
// allows gofi on does. The credentials it hands out are the token, under each of its items.
type fakeService struct {
	// allowed closes once the user allowed gofi, or is nil for a sign-in that shows no page.
	allowed chan struct{}
	// name names the service.
	name string
	// label labels the service.
	label string
	// token is the one token the service takes.
	token string
	// user is the account the token signs in to.
	user string
	// items names the service's credentials.
	items []string
	// setting turns the service on and off.
	setting settings.Key[bool]
}

// fakeFlow is the sign-in of a fakeService that shows a page first.
type fakeFlow struct {
	// service is the service signed in to.
	service *fakeService
	// shown reports whether the flow showed the page.
	shown bool
}

// The names of the services the tests link, with the tokens their sign-ins take.
const (
	// lbToken is the token of the service named as ListenBrainz.
	lbToken = "lb-token-SECRET-1111"
	// lbUser is the account of the service named as ListenBrainz.
	lbUser = "nick-lb"
	// fmToken is the token of the service named as Last.fm.
	fmToken = "fm-key-SECRET-2222"
	// fmUser is the account of the service named as Last.fm.
	fmUser = "nick-fm"
)

var (
	_ Service     = (*fakeService)(nil)
	_ signin.Flow = (*fakeFlow)(nil)
)

// fakeBatch is the most plays one submission to a fake service takes.
const fakeBatch = 50

// errBadToken is a fake service's refusal of a token.
var errBadToken = errors.New("the token was refused")

// newServices returns a service named as ListenBrainz, whose sign-in is done at once, and one
// named as Last.fm, which shows a page and waits until allowed closes.
//
// Parameters:
//   - allowed: closes once the user allowed gofi on the Last.fm one.
//
// Returns:
//   - Services: the services, ListenBrainz first.
func newServices(allowed chan struct{}) Services {
	return Services{
		&fakeService{
			allowed: nil, name: ListenBrainz, label: "ListenBrainz", token: lbToken, user: lbUser,
			items: []string{"scrobble/listenbrainz/token"}, setting: settings.ListenBrainz,
		},
		&fakeService{
			allowed: allowed, name: Lastfm, label: "Last.fm", token: fmToken, user: fmUser,
			items:   []string{"scrobble/lastfm/api-key", "scrobble/lastfm/secret", "scrobble/lastfm/session"},
			setting: settings.Lastfm,
		},
	}
}

// Name names the service.
//
// Returns:
//   - string: the name.
func (s *fakeService) Name() string {
	return s.name
}

// Label labels the service.
//
// Returns:
//   - string: the label.
func (s *fakeService) Label() string {
	return s.label
}

// Setting is the service's setting.
//
// Returns:
//   - settings.Key[bool]: the setting.
func (s *fakeService) Setting() settings.Key[bool] {
	return s.setting
}

// Takes reports whether a track has an artist and a title.
//
// Parameters:
//   - track: the track.
//
// Returns:
//   - bool: whether the service takes it.
func (*fakeService) Takes(track *Track) bool {
	return track.Artist != "" && track.Title != ""
}

// Items names the service's credentials.
//
// Returns:
//   - []string: the items.
func (s *fakeService) Items() []string {
	return s.items
}

// Batch is the most plays one submission takes.
//
// Returns:
//   - int: the most plays.
func (*fakeService) Batch() int {
	return fakeBatch
}

// Open opens no sender, since the tests of the links send nothing.
//
// Returns:
//   - Sender: nil.
//   - error: always [ErrRejected].
func (*fakeService) Open([]secrets.Secret, *http.Client) (Sender, error) {
	return nil, ErrRejected
}

// Methods lists the one method, the token.
//
// Returns:
//   - []signin.Method: the method.
func (*fakeService) Methods() []signin.Method {
	return []signin.Method{{Name: MethodToken, Label: "token", Page: "", Redirect: "", Fields: nil}}
}

// Begin starts a sign-in with the token. A service that shows a page refuses a wrong token at
// once, and the other refuses it as its one step is taken.
//
// Parameters:
//   - method: [MethodToken].
//   - in: the token, under [FieldToken].
//
// Returns:
//   - signin.Flow: the flow.
//   - error: [signin.ErrUnknownMethod], or the refused token of a service that shows a page.
func (s *fakeService) Begin(_ context.Context, method string, in *signin.Inputs, _ *http.Client) (signin.Flow, error) {
	if method != MethodToken {
		return nil, fmt.Errorf("%w: %q", signin.ErrUnknownMethod, method)
	}

	token := in.Secrets[FieldToken].Reveal()

	if s.allowed == nil {
		return signin.Once(func(context.Context) (signin.Result, error) {
			if token != s.token {
				return signin.Result{}, errBadToken
			}

			return s.result(), nil
		}), nil
	}

	if token != s.token {
		return nil, errBadToken
	}

	return &fakeFlow{service: s, shown: false}, nil
}

// result returns what a sign-in the service took hands out.
//
// Returns:
//   - signin.Result: the account, with the token under each item.
func (s *fakeService) result() signin.Result {
	creds := make(map[string]secrets.Secret, len(s.items))
	for _, item := range s.items {
		creds[item] = secrets.New(s.token)
	}

	return signin.Result{
		Secrets: creds, Extra: nil, Name: "", URL: "", User: s.user, Software: "", Summary: "", Albums: 0,
	}
}

// Close ends the flow.
//
// Returns:
//   - error: always nil.
func (*fakeFlow) Close() error {
	return nil
}

// Next shows the page, then waits until the user allowed gofi.
//
// Parameters:
//   - ctx: bounds the wait.
//
// Returns:
//   - signin.Step: the page, then [signin.Done].
//   - error: the end of ctx.
func (f *fakeFlow) Next(ctx context.Context) (signin.Step, error) {
	if !f.shown {
		f.shown = true

		return signin.Prompt{
			Listening: nil, Paste: nil, Code: "", URL: "https://fake.example/allow", Redirect: "", Expires: 0,
		}, nil
	}

	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("wait for the fake: %w", ctx.Err())
	case <-f.service.allowed:
		return signin.Done{Result: f.service.result()}, nil
	}
}

// TestServices covers the services, ListenBrainz then Last.fm, and finding one by its name. A
// name of no service fails with the names there are.
func TestServices(t *testing.T) {
	t.Parallel()

	services := newServices(nil)

	assert.Equal(t, []string{ListenBrainz, Lastfm}, services.Names())

	service, err := services.Named(Lastfm)
	require.NoError(t, err)
	assert.Equal(t, "Last.fm", service.Label())

	_, err = services.Named("spotify")
	require.ErrorIs(t, err, ErrUnknownService)
	assert.EqualError(t, err, `unknown scrobbling service "spotify" (use listenbrainz or lastfm)`)
}
