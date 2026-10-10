// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/rs/zerolog"
	"github.com/stretchr/testify/require"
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

// fakeIndexer records the rescans the watcher asks for, and fails or panics when told to.
type fakeIndexer struct {
	// err is what each rescan returns.
	err error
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
func (f *fakeIndexer) ScanAll(_ context.Context, roots []string) error {
	return f.record(call{root: "", paths: nil, roots: slices.Clone(roots)})
}

// ScanDirs records a rescan of paths.
func (f *fakeIndexer) ScanDirs(_ context.Context, root string, paths []string) error {
	return f.record(call{root: root, paths: slices.Clone(paths), roots: nil})
}

// record keeps a call and returns the failure set, panicking when told to.
func (f *fakeIndexer) record(made call) error {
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

	return f.err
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

// rig is a watcher over fakes, with what it reported and logged.
type rig struct {
	// watcher is the watcher.
	watcher *Watcher
	// index records the rescans.
	index *fakeIndexer
	// cfg holds the settings.
	cfg *fakeSettings
	// fs is the notifier.
	fs *fakeNotifier
	// statuses records the statuses.
	statuses *recorder
	// log holds the log.
	log *syncBuffer
	// changes signals a change of the settings.
	changes chan struct{}
	// network holds the folders on a network file system.
	network map[string]bool
}

// newRig returns a watcher over fakes of the music folders roots, watched, with checks every
// 15 minutes, and the folders in network on a network file system.
func newRig(roots []string, network ...string) *rig {
	log := &syncBuffer{buf: bytes.Buffer{}, mu: sync.Mutex{}}
	logger := zerolog.New(log)
	r := &rig{
		index:    &fakeIndexer{},
		cfg:      &fakeSettings{roots: roots, poll: 15, watch: true},
		fs:       newFakeNotifier(),
		statuses: &recorder{},
		log:      log,
		changes:  make(chan struct{}),
		network:  map[string]bool{},
	}

	for _, root := range network {
		r.network[root] = true
	}

	r.watcher = New(&Options{Indexer: r.index, Settings: r.cfg, Log: &logger, Report: r.statuses.report})
	r.watcher.open = func() (notifier, error) { return r.fs, nil }
	r.watcher.network = func(path string) (bool, error) {
		if _, err := os.Stat(path); err != nil {
			return false, err
		}

		return r.network[path], nil
	}

	return r
}

// start runs the watcher until the returned stop, which waits for it to return.
func (r *rig) start(t *testing.T) func() {
	t.Helper()

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})

	go func() {
		defer close(done)

		r.watcher.Run(ctx, r.changes)
	}()

	return func() {
		cancel()
		<-done
	}
}

// change changes the settings and signals it, as [settings.Settings.Changes] does.
func (r *rig) change(change func(s *fakeSettings)) {
	r.cfg.set(change)
	r.changes <- struct{}{}
}

// musicFolder returns a music folder holding Artist/Album with one file.
func musicFolder(t *testing.T) string {
	t.Helper()

	root := filepath.Join(t.TempDir(), "music")
	album := filepath.Join(root, "Artist", "Album")

	require.NoError(t, os.MkdirAll(album, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(album, "01 a.flac"), []byte("x"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(root, ".hidden", "deep"), 0o700))

	return root
}

// countOf returns how many times text shows in a log.
func countOf(log, text string) int {
	return strings.Count(log, text)
}

// mkdir creates a folder and the folders above it.
func mkdir(path string) error {
	return os.MkdirAll(path, 0o700)
}

// minutes returns n minutes.
func minutes(n int) time.Duration {
	return time.Duration(n) * time.Minute
}
