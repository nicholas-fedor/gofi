// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// fileMode keeps the database, its WAL and shared-memory files, and its backups readable by the
// owner only. SQLite creates the WAL, shared-memory, and journal files with the database's own
// mode, so a database created with it keeps them private too.
const fileMode = 0o600

// sidecars are the suffixes of the files SQLite keeps next to a database.
var sidecars = []string{"-wal", "-shm", "-journal"}

// Tightened returns the files whose group or other permissions [Open] took away, so only their
// owner can read them. The caller logs them once.
//
// Returns:
//   - []string: the files, or nil when every file was private already.
func (s *Store) Tightened() []string {
	if len(s.tightened) == 0 {
		return nil
	}

	return append([]string(nil), s.tightened...)
}

// prepare creates a database's directory, readable by the owner only, and the database in it when
// it does not exist yet. Then it makes the files beside it private.
//
// Parameters:
//   - path: the database file, which is absolute.
//
// Returns:
//   - []string: the files whose mode changed to readable by the owner only.
//   - error: the failure to create or change a file.
func prepare(path string) ([]string, error) {
	err := os.MkdirAll(filepath.Dir(path), dirMode)
	if err != nil {
		return nil, fmt.Errorf("create directory: %w", err)
	}

	err = createPrivate(path)
	if err != nil {
		return nil, err
	}

	return privatize(path)
}

// createPrivate creates path as an empty file readable by the owner only, when it does not exist
// yet. SQLite takes an empty file for a new database, and creates every file it keeps beside it
// with the same mode.
//
// Parameters:
//   - path: the file.
//
// Returns:
//   - error: the failure to create the file.
func createPrivate(path string) error {
	file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE|os.O_EXCL, fileMode)

	switch {
	case errors.Is(err, fs.ErrExist):
		return nil
	case err != nil:
		return fmt.Errorf("create database: %w", err)
	default:
		return closeFile(file)
	}
}

// privatize makes a database, the files SQLite keeps beside it, and the backups next to it readable
// by the owner only, where they are not already.
//
// Parameters:
//   - path: the database file.
//
// Returns:
//   - []string: the files whose mode changed.
//   - error: the failure to list or change a file.
func privatize(path string) ([]string, error) {
	backups, err := backupsOf(path)
	if err != nil {
		return nil, err
	}

	files := []string{path}
	for _, suffix := range sidecars {
		files = append(files, path+suffix)
	}

	files = append(files, backups...)

	var tightened []string

	for _, file := range files {
		changed, err := tighten(file)
		if err != nil {
			return nil, fmt.Errorf("make %s private: %w", file, err)
		}

		if changed {
			tightened = append(tightened, file)
		}
	}

	return tightened, nil
}

// createBackup creates the empty file a backup is written into, readable by the owner only. VACUUM
// INTO writes into an empty file as it does into a new one.
//
// Parameters:
//   - dest: the backup file, which must not exist.
//
// Returns:
//   - error: the failure to create the file, matching [fs.ErrExist] when it exists.
func createBackup(dest string) error {
	file, err := os.OpenFile(dest, os.O_RDWR|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return fmt.Errorf("back up database: %w", err)
	}

	return closeFile(file)
}

// removeFailed removes the file of a backup that failed, so the next one can take its name.
//
// Parameters:
//   - dest: the backup file.
//
// Returns:
//   - error: the failure to remove it unless it is already gone.
func removeFailed(dest string) error {
	err := os.Remove(dest)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove failed backup: %w", err)
	}

	return nil
}

// closeFile closes a file gofi created.
//
// Parameters:
//   - file: the file.
//
// Returns:
//   - error: the failure to close it.
func closeFile(file *os.File) error {
	err := file.Close()
	if err != nil {
		return fmt.Errorf("close %s: %w", file.Name(), err)
	}

	return nil
}

// backupsOf lists the backups a migration took next to a database, named after it as
// gofi.db.v3-20260101T120000.bak.
//
// Parameters:
//   - path: the database file.
//
// Returns:
//   - []string: the backups.
//   - error: the failure to read the directory.
func backupsOf(path string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("find backups: %w", err)
	}

	prefix := filepath.Base(path) + ".v"

	var backups []string

	for _, entry := range entries {
		name := entry.Name()
		if entry.Type().IsRegular() && strings.HasPrefix(name, prefix) && strings.HasSuffix(name, ".bak") {
			backups = append(backups, filepath.Join(filepath.Dir(path), name))
		}
	}

	return backups, nil
}
