// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"
)

// dirMode is the mode of a created output directory.
const dirMode = 0o750

// generate writes the reference's index and one page per available command of the tree into
// out. Each command's page goes in a directory of its own below its parent's. Then it removes the
// pages of commands the tree does not have.
//
// Parameters:
//   - root: the root of the command tree.
//   - out: the output directory, created when missing.
//
// Returns:
//   - error: the failure to create a directory, write a page or remove a stale one.
func generate(root *cobra.Command, out string) error {
	err := os.MkdirAll(out, dirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", out, err)
	}

	pages, err := newRenderer()
	if err != nil {
		return err
	}

	doc := extract(root)
	commands := flatten(doc)

	err = pages.renderIndex(&indexDoc{Root: doc, Commands: commands}, filepath.Join(out, indexFile))
	if err != nil {
		return err
	}

	written := make(map[string]bool, len(commands))

	for _, command := range commands {
		dir := filepath.Join(out, filepath.FromSlash(command.Dir))

		err = os.MkdirAll(dir, dirMode)
		if err != nil {
			return fmt.Errorf("create %s: %w", dir, err)
		}

		err = pages.renderCommand(command, filepath.Join(dir, indexFile))
		if err != nil {
			return err
		}

		written[command.Dir] = true
	}

	return prune(out, written)
}

// prune removes the pages in the output directory that the last run did not write, which leaves
// no page behind for a removed or renamed command. It then removes the directories that contained
// only such a page. Only the page file of each directory is removed. Every other file stays with
// its directory.
//
// Parameters:
//   - out: the output directory.
//   - written: the directories of the pages the run wrote, with slashes, relative to out.
//
// Returns:
//   - error: the failure to list the directories, or to remove a stale page or directory.
func prune(out string, written map[string]bool) error {
	var stale []string

	err := filepath.WalkDir(out, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		rel, relErr := filepath.Rel(out, path)
		if relErr != nil {
			return fmt.Errorf("list pages: %w", relErr)
		}

		if entry.IsDir() && rel != "." && !written[filepath.ToSlash(rel)] {
			stale = append(stale, path)
		}

		return nil
	})
	if err != nil {
		return fmt.Errorf("list pages: %w", err)
	}

	// The deepest directories go first, so a stale parent is empty by the time its turn comes.
	slices.Reverse(stale)

	for _, dir := range stale {
		err = removeStale(dir)
		if err != nil {
			return err
		}
	}

	return nil
}

// removeStale removes the page of a directory the last run did not write, and the directory
// once nothing else is left in it.
//
// Parameters:
//   - dir: the directory.
//
// Returns:
//   - error: the failure to remove the page or the directory, or to list the directory.
func removeStale(dir string) error {
	err := os.Remove(filepath.Join(dir, indexFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove stale page: %w", err)
	}

	left, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("remove stale page: %w", err)
	}

	if len(left) > 0 {
		return nil
	}

	err = os.Remove(dir)
	if err != nil {
		return fmt.Errorf("remove stale page: %w", err)
	}

	return nil
}
