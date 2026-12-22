// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package watch

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"

	"github.com/fsnotify/fsnotify"
	"golang.org/x/sys/windows"
)

// folderTree is the watch of one folder and every folder under it.
type folderTree struct {
	// quit is closed to end the watch.
	quit chan struct{}
	// dir is the top folder.
	dir string
	// place is where the top folder was when it was opened, or empty when Windows cannot tell.
	place string
	// buf receives the changes. The system writes to it while a read is pending.
	buf []byte
	// pending is the read that waits for changes. Its event is set once there are some.
	pending windows.Overlapped
	// handle is the open top folder.
	handle windows.Handle
	// wake is an event that ends the wait for changes.
	wake windows.Handle
	// reads tracks the goroutine that reads the changes.
	reads sync.WaitGroup
	// check is how often the wait for changes stops to look whether the top folder moved.
	check time.Duration
}

const (
	// changesSize is the size of the buffer for the changes, in bytes. It is the most that Windows
	// takes for a folder on a network. Go aligns a buffer of this size as the read requires.
	changesSize = 64 << 10
	// changesFilter selects the changes to report, which are new, removed, renamed, and written
	// files and folders.
	changesFilter = windows.FILE_NOTIFY_CHANGE_FILE_NAME | windows.FILE_NOTIFY_CHANGE_DIR_NAME |
		windows.FILE_NOTIFY_CHANGE_SIZE | windows.FILE_NOTIFY_CHANGE_LAST_WRITE
)

// errEnded ends the wait for changes once the watch is told to end.
var errEnded = errors.New("the watch ended")

// cancel cancels the pending read. A read that is already over needs none.
//
// Returns:
//   - error: the failure to cancel it.
func (t *folderTree) cancel() error {
	err := windows.CancelIoEx(t.handle, &t.pending)
	if err != nil && !errors.Is(err, windows.ERROR_NOT_FOUND) {
		return fmt.Errorf("cancel the read: %w", err)
	}

	return nil
}

// end ends the watch, waits until nothing reads through it, and closes the folder.
//
// Returns:
//   - error: the failures, joined.
func (t *folderTree) end() error {
	close(t.quit)

	err := windows.SetEvent(t.wake)

	t.reads.Wait()

	return errors.Join(err, windows.CloseHandle(t.handle), windows.CloseHandle(t.pending.HEvent),
		windows.CloseHandle(t.wake))
}

// ended reports whether the watch was told to end.
//
// Returns:
//   - bool: whether it was.
func (t *folderTree) ended() bool {
	select {
	case <-t.quit:
		return true
	default:
		return false
	}
}

// idle waits until the pending read is over.
//
// Windows reports nothing when the top folder itself is renamed, and the handle follows it. Each time
// the check interval passes, idle compares the folder's place with the first one.
//
// Returns:
//   - error: errEnded when the watch ends first, errGone when the top folder moved, or the failure
//     to wait.
func (t *folderTree) idle() error {
	handles := []windows.Handle{t.wake, t.pending.HEvent}
	check := uint32(t.check.Milliseconds()) //nolint:gosec // The interval is seconds long, far below the limit.

	for !t.ended() {
		event, err := windows.WaitForMultipleObjects(handles, false, check)

		switch {
		case err != nil:
			return fmt.Errorf("wait for changes: %w", err)
		case syscall.Errno(event) != windows.WAIT_TIMEOUT:
			if t.ended() {
				return errEnded
			}

			return nil
		default:
			now := placeOf(t.handle)
			if now != "" && t.place != "" && now != t.place {
				return errGone
			}
		}
	}

	return errEnded
}

// run reports the changes until the watch ends. It reports the top folder as removed when it moved
// or can no longer be read, such as after its removal.
//
// Windows cancels a read when the thread that started it ends, so run keeps its thread.
//
// Parameters:
//   - started: receives nil once the folder is watched, or why it cannot be. It has room for one
//     value.
//   - events: receives the changes.
//   - errs: receives the failures.
func (t *folderTree) run(started chan<- error, events chan<- fsnotify.Event, errs chan<- error) {
	runtime.LockOSThread()

	defer runtime.UnlockOSThread()

	err := t.start()

	started <- err

	for err == nil || errors.Is(err, fsnotify.ErrEventOverflow) {
		if err != nil {
			if t.ended() {
				return
			}

			deliver(t.quit, errs, err)

			err = t.start()

			continue
		}

		var changes []change

		changes, err = t.wait()
		for _, one := range changes {
			deliver(t.quit, events, fsnotify.Event{Name: filepath.Join(t.dir, one.name), Op: one.op})
		}

		if err == nil {
			err = t.start()
		}
	}

	if !t.ended() {
		deliver(t.quit, errs, err)
		deliver(t.quit, events, fsnotify.Event{Name: t.dir, Op: fsnotify.Remove})
	}
}

// start starts a read, which is over once there are changes. Windows collects the changes between
// two reads.
//
// Returns:
//   - error: [fsnotify.ErrEventOverflow] when changes were dropped, or the failure to start it.
func (t *folderTree) start() error {
	err := windows.ReadDirectoryChanges(t.handle, &t.buf[0], changesSize, true, changesFilter, nil, &t.pending, 0)
	if err != nil && !errors.Is(err, windows.ERROR_IO_PENDING) {
		return readFailure(err)
	}

	return nil
}

// wait waits for the changes of the read that was started and returns them. Windows drops them all
// when there are more than it can hold, which leaves the read empty.
//
// The read is over when wait returns, since the system writes to the buffer until then.
//
// Returns:
//   - []change: the changes.
//   - error: errEnded once the watch ends, [fsnotify.ErrEventOverflow] when changes were dropped,
//     errGone when the top folder moved, or the failure to read.
func (t *folderTree) wait() ([]change, error) {
	stopped := t.idle()
	if stopped != nil {
		stopped = errors.Join(stopped, t.cancel())
	}

	var size uint32

	err := windows.GetOverlappedResult(t.handle, &t.pending, &size, true)

	switch {
	case stopped != nil:
		return nil, stopped
	case err != nil:
		return nil, readFailure(err)
	case size == 0:
		return nil, fsnotify.ErrEventOverflow
	default:
		return parseChanges(t.buf[:size]), nil
	}
}

// deliver sends a value unless the watch ends first.
//
// Parameters:
//   - quit: is closed when the watch ends.
//   - to: the channel.
//   - value: the value.
func deliver[T any](quit <-chan struct{}, to chan<- T, value T) {
	select {
	case to <- value:
	case <-quit:
	}
}

// openTree opens a folder to read the changes in it and every folder under it.
//
// The open folder can still be renamed and removed. The folders above it cannot be renamed.
//
// Parameters:
//   - dir: the folder.
//   - check: how often to look whether the folder moved.
//
// Returns:
//   - *folderTree: the watch, which reads nothing yet.
//   - error: the failure to open the folder.
func openTree(dir string, check time.Duration) (*folderTree, error) {
	name, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, &os.PathError{Op: "watch", Path: dir, Err: err}
	}

	handle, err := windows.CreateFile(name, windows.FILE_LIST_DIRECTORY,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		return nil, &os.PathError{Op: "watch", Path: dir, Err: err}
	}

	var pending windows.Overlapped

	pending.HEvent, err = windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("create event: %w", err), windows.CloseHandle(handle))
	}

	wake, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("create event: %w", err), windows.CloseHandle(pending.HEvent),
			windows.CloseHandle(handle))
	}

	return &folderTree{
		dir: dir, place: placeOf(handle), handle: handle, wake: wake, quit: make(chan struct{}),
		buf: make([]byte, changesSize), pending: pending, reads: sync.WaitGroup{}, check: check,
	}, nil
}

// placeOf returns the path of an open folder.
//
// Parameters:
//   - handle: the open folder.
//
// Returns:
//   - string: the path, or empty when Windows cannot tell, as on some network drives.
func placeOf(handle windows.Handle) string {
	var buf [windows.MAX_LONG_PATH]uint16

	size, err := windows.GetFinalPathNameByHandle(handle, &buf[0], windows.MAX_LONG_PATH, 0)
	if err != nil || size > windows.MAX_LONG_PATH {
		return ""
	}

	return windows.UTF16ToString(buf[:size])
}

// readFailure wraps the failure of a read. Changes the system could not record are an overflow.
//
// Parameters:
//   - err: the failure.
//
// Returns:
//   - error: [fsnotify.ErrEventOverflow], or err with its context.
func readFailure(err error) error {
	if errors.Is(err, windows.ERROR_NOTIFY_ENUM_DIR) {
		return fsnotify.ErrEventOverflow
	}

	return fmt.Errorf("read the changes: %w", err)
}
