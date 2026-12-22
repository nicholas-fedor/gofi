// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"

	"github.com/fsnotify/fsnotify"

	"github.com/nicholas-fedor/gofi/internal/settings"
	"github.com/nicholas-fedor/gofi/internal/source"
)

// call is one rescan the fake indexer was asked for.
type call struct {
	// root is the music folder of a rescan of paths, or "" for a full rescan.
	root string
	// paths are the paths of a rescan of paths.
	paths []string
	// roots are the folders of a full rescan.
	roots []string
}

// fakeIndexer records the rescans the watcher requests, and fails, panics, or reports folders as
// missing when told to.
type fakeIndexer struct {
	// cfg holds local.paths, which the fake names as the music folders.
	cfg settings.Reader
	// err is what each rescan returns.
	err error
	// gone holds the music folders a rescan finds missing.
	gone map[string]bool
	// seen receives each call as it is made, when not nil.
	seen chan call
	// calls are the rescans asked for since the last take.
	calls []call
	// mu guards the fields.
	mu sync.Mutex
	// panics makes the next rescan panic.
	panics bool
}

// fakeSettings holds the library settings a test changes, and records the keys the watcher follows.
type fakeSettings struct {
	// err fails every read when set.
	err error
	// changes signals a change of the settings.
	changes chan struct{}
	// followed are the keys of each subscription to the changes.
	followed [][]string
	// roots is local.paths.
	roots []string
	// poll is local.poll_minutes.
	poll int
	// mu guards the fields.
	mu sync.Mutex
	// watch is local.watch.
	watch bool
}

// fakeNotifier is a notifier the test feeds changes to by hand, which records the folders watched.
type fakeNotifier struct {
	// fail holds the failure of Add for a folder.
	fail map[string]error
	// watched holds the watched folders.
	watched map[string]bool
	// events carries the changes the test sends.
	events chan fsnotify.Event
	// errors carries the failures the test sends.
	errors chan error
	// mu guards fail and watched.
	mu sync.Mutex
}

// recorder records the statuses a watcher reports.
type recorder struct {
	// got are the statuses, in order.
	got []source.WatchStatus
	// mu guards got.
	mu sync.Mutex
}

// syncBuffer is a log buffer that goroutines share.
type syncBuffer struct {
	// buf holds the log.
	buf bytes.Buffer
	// mu guards the buffer.
	mu sync.Mutex
}

// errFake is a failure the fakes return.
var errFake = errors.New("fake failure")

// MusicRoots returns the music folders of the local.paths setting.
//
// Parameters:
//   - ctx: bounds the read.
//
// Returns:
//   - []string: the folders.
//   - error: the read failure, wrapped with the setting's key.
func (f *fakeIndexer) MusicRoots(ctx context.Context) ([]string, error) {
	roots, err := settings.Get(ctx, f.cfg, settings.LocalPaths)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", settings.LocalPathsKey, err)
	}

	return roots, nil
}

// ScanAll records a full rescan.
//
// Parameters:
//   - roots: the music folders.
//
// Returns:
//   - []string: the folders reported as missing.
//   - error: the scan failure set, or nil.
func (f *fakeIndexer) ScanAll(_ context.Context, roots []string) ([]string, error) {
	return f.record(call{root: "", paths: nil, roots: slices.Clone(roots)}, roots)
}

// ScanDirs records a rescan of paths.
//
// Parameters:
//   - root: the music folder.
//   - paths: the folders to rescan.
//
// Returns:
//   - []string: the music folder when it is missing.
//   - error: the scan failure set, or nil.
func (f *fakeIndexer) ScanDirs(_ context.Context, root string, paths []string) ([]string, error) {
	return f.record(call{root: root, paths: slices.Clone(paths), roots: nil}, []string{root})
}

// lost sets whether a rescan finds a music folder missing.
//
// Parameters:
//   - root: the music folder.
//   - gone: whether it is missing.
func (f *fakeIndexer) lost(root string, gone bool) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.gone == nil {
		f.gone = map[string]bool{}
	}

	f.gone[root] = gone
}

// record keeps a call, panicking when told to.
//
// Parameters:
//   - made: the call.
//   - roots: the music folders it scans.
//
// Returns:
//   - []string: the folders of roots the fake finds missing.
//   - error: the failure set.
func (f *fakeIndexer) record(made call, roots []string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.panics {
		f.panics = false

		panic("fake panic")
	}

	f.calls = append(f.calls, made)

	if f.seen != nil {
		f.seen <- made
	}

	var gone []string

	for _, root := range roots {
		if f.gone[root] {
			gone = append(gone, root)
		}
	}

	return gone, f.err
}

// take returns the calls made since the last take.
//
// Returns:
//   - []call: the calls, in order.
func (f *fakeIndexer) take() []call {
	f.mu.Lock()
	defer f.mu.Unlock()

	calls := f.calls
	f.calls = nil

	return calls
}

// Changes records the keys and returns the change signal.
//
// Parameters:
//   - keys: the settings followed.
//
// Returns:
//   - <-chan struct{}: the change signal.
func (s *fakeSettings) Changes(_ context.Context, keys ...string) <-chan struct{} {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.followed = append(s.followed, keys)

	return s.changes
}

// Get returns one of the library settings.
//
// Parameters:
//   - key: local.paths, local.watch, or local.poll_minutes.
//
// Returns:
//   - settings.Value: the value, with its definition.
//   - error: err, or [settings.ErrUnknownKey] for another key.
func (s *fakeSettings) Get(_ context.Context, key string) (settings.Value, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.err != nil {
		return settings.Value{}, s.err
	}

	def, err := settings.Builtin().Lookup(key)
	if err != nil {
		return settings.Value{}, err
	}

	var text string

	switch key {
	case settings.LocalPathsKey:
		// A slice of strings always encodes.
		raw, _ := json.Marshal(s.roots)

		text = string(raw)
	case settings.LocalWatchKey:
		text = strconv.FormatBool(s.watch)
	case settings.LocalPollKey:
		text = strconv.Itoa(s.poll)
	default:
		return settings.Value{}, settings.ErrUnknownKey
	}

	return settings.Value{Text: text, Def: def, Default: false}, nil
}

// set changes the settings.
//
// Parameters:
//   - change: makes the change.
func (s *fakeSettings) set(change func(s *fakeSettings)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	change(s)
}

// newFakeNotifier returns a notifier that watches nothing yet.
//
// Returns:
//   - *fakeNotifier: the notifier.
func newFakeNotifier() *fakeNotifier {
	return &fakeNotifier{
		fail: map[string]error{}, watched: map[string]bool{}, events: make(chan fsnotify.Event),
		errors: make(chan error), mu: sync.Mutex{},
	}
}

// Add watches a folder, or fails as told.
//
// Parameters:
//   - name: the folder.
//
// Returns:
//   - error: the failure set for the folder, or nil.
func (n *fakeNotifier) Add(name string) error {
	n.mu.Lock()
	defer n.mu.Unlock()

	if err := n.fail[name]; err != nil {
		return err
	}

	n.watched[name] = true

	return nil
}

// Close closes nothing, since the test owns the channels.
//
// Returns:
//   - error: always nil.
func (n *fakeNotifier) Close() error {
	return nil
}

// Errors returns the failures the test sends.
//
// Returns:
//   - <-chan error: the channel.
func (n *fakeNotifier) Errors() <-chan error {
	return n.errors
}

// Events returns the changes the test sends.
//
// Returns:
//   - <-chan fsnotify.Event: the channel.
func (n *fakeNotifier) Events() <-chan fsnotify.Event {
	return n.events
}

// Remove drops the watch of a folder.
//
// Parameters:
//   - name: the folder.
//
// Returns:
//   - error: that the folder is not watched.
func (n *fakeNotifier) Remove(name string) error {
	n.mu.Lock()
	defer n.mu.Unlock()

	if !n.watched[name] {
		return fsnotify.ErrNonExistentWatch
	}

	delete(n.watched, name)

	return nil
}

// folders returns the watched folders, in order.
//
// Returns:
//   - []string: the folders.
func (n *fakeNotifier) folders() []string {
	n.mu.Lock()
	defer n.mu.Unlock()

	all := make([]string, 0, len(n.watched))

	for name := range n.watched {
		all = append(all, name)
	}

	slices.Sort(all)

	return all
}

// failAdd makes Add fail for a folder.
//
// Parameters:
//   - name: the folder.
//   - err: the failure.
func (n *fakeNotifier) failAdd(name string, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.fail[name] = err
}

// report records a status.
//
// Parameters:
//   - status: the status.
func (r *recorder) report(status source.WatchStatus) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.got = append(r.got, status)
}

// last returns the status reported last.
//
// Returns:
//   - source.WatchStatus: the status, or the zero WatchStatus before the first.
func (r *recorder) last() source.WatchStatus {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.got) == 0 {
		return source.WatchStatus{}
	}

	return r.got[len(r.got)-1]
}

// brief returns a status without its list of folders, for the tests that check only the fields that
// describe the folders as a whole.
//
// Parameters:
//   - status: the status.
//
// Returns:
//   - source.WatchStatus: the status without its folders.
func brief(status source.WatchStatus) source.WatchStatus {
	status.Folders = nil

	return status
}

// count returns how many statuses were reported.
//
// Returns:
//   - int: the count.
func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.got)
}

// Write appends to the log.
//
// Parameters:
//   - p: the bytes.
//
// Returns:
//   - int: how many bytes were written.
//   - error: always nil.
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

// String returns the log.
//
// Returns:
//   - string: the text written so far.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}
