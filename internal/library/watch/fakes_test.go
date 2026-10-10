// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/fsnotify/fsnotify"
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

// fakeIndexer records the rescans the watcher asks for, and fails, panics or finds folders
// missing when told to.
type fakeIndexer struct {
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

// fakeSettings holds the library settings a test changes.
type fakeSettings struct {
	// err fails every read when set.
	err error
	// roots is library.paths.
	roots []string
	// poll is library.poll_minutes.
	poll int
	// mu guards the fields.
	mu sync.Mutex
	// watch is library.watch.
	watch bool
}

// fakeNotifier is a notifier the test feeds changes to by hand, which records the folders
// watched.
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
	got []Status
	// mu guards got.
	mu sync.Mutex
}

// syncBuffer is a log buffer that goroutines share.
type syncBuffer struct {
	// buf holds the log.
	buf bytes.Buffer
	// mu guards buf.
	mu sync.Mutex
}

// errFake is a failure the fakes return.
var errFake = errors.New("fake failure")

// ScanAll records a full rescan.
func (f *fakeIndexer) ScanAll(_ context.Context, roots []string) ([]string, error) {
	return f.record(call{root: "", paths: nil, roots: slices.Clone(roots)}, roots)
}

// ScanDirs records a rescan of paths.
func (f *fakeIndexer) ScanDirs(_ context.Context, root string, paths []string) ([]string, error) {
	return f.record(call{root: root, paths: slices.Clone(paths), roots: nil}, []string{root})
}

// lost sets whether a rescan finds a music folder missing.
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
func (f *fakeIndexer) take() []call {
	f.mu.Lock()
	defer f.mu.Unlock()

	calls := f.calls
	f.calls = nil

	return calls
}

// Bool returns library.watch.
func (s *fakeSettings) Bool(context.Context, string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.watch, s.err
}

// Int returns library.poll_minutes.
func (s *fakeSettings) Int(context.Context, string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.poll, s.err
}

// Paths returns library.paths.
func (s *fakeSettings) Paths(context.Context, string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.roots), s.err
}

// set changes the settings.
func (s *fakeSettings) set(change func(s *fakeSettings)) {
	s.mu.Lock()
	defer s.mu.Unlock()

	change(s)
}

// newFakeNotifier returns a notifier that watches nothing yet.
func newFakeNotifier() *fakeNotifier {
	return &fakeNotifier{
		fail: map[string]error{}, watched: map[string]bool{}, events: make(chan fsnotify.Event),
		errors: make(chan error), mu: sync.Mutex{},
	}
}

// Add watches a folder, or fails as told.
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
func (n *fakeNotifier) Close() error {
	return nil
}

// Errors returns the failures the test sends.
func (n *fakeNotifier) Errors() <-chan error {
	return n.errors
}

// Events returns the changes the test sends.
func (n *fakeNotifier) Events() <-chan fsnotify.Event {
	return n.events
}

// Remove drops the watch of a folder.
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
func (n *fakeNotifier) failAdd(name string, err error) {
	n.mu.Lock()
	defer n.mu.Unlock()

	n.fail[name] = err
}

// report records a status.
func (r *recorder) report(status Status) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.got = append(r.got, status)
}

// last returns the status reported last.
func (r *recorder) last() Status {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.got) == 0 {
		return Status{}
	}

	return r.got[len(r.got)-1]
}

// brief returns a status without its folders, for the tests that check how the folders are kept
// current as a whole.
func brief(status Status) Status {
	status.Folders = nil

	return status
}

// count returns how many statuses were reported.
func (r *recorder) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()

	return len(r.got)
}

// Write appends to the log.
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.Write(p)
}

// String returns the log.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.buf.String()
}
