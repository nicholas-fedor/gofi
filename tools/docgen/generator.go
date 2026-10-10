// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

// dirMode is the mode of a created output directory.
const dirMode = 0o750

// generate writes the index page and one page per available command of the tree into out,
// then removes the pages of commands the tree no longer has.
//
// Parameters:
//   - root: the root of the command tree.
//   - out: the output directory, created when missing.
//
// Returns:
//   - error: the failure to create the directory, write a page or remove a stale one.
func generate(root *cobra.Command, out string) error {
	err := os.MkdirAll(out, dirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", out, err)
	}

	pages, err := newRenderer()
	if err != nil {
		return err
	}

	doc := extract(root, nil)
	commands := flatten(doc)

	err = pages.renderIndex(&indexDoc{Root: doc, Commands: commands}, filepath.Join(out, doc.File))
	if err != nil {
		return err
	}

	written := make(map[string]bool, len(commands))

	for _, command := range commands {
		err = pages.renderCommand(command, filepath.Join(out, command.File))
		if err != nil {
			return err
		}

		written[command.File] = true
	}

	return prune(out, root.Name(), written)
}

// prune removes the command pages in out that the last run did not write, so a removed or
// renamed command leaves no page behind. Only files named like a command page are touched.
//
// Parameters:
//   - out: the output directory.
//   - rootName: the root command's name, which starts every command page's file name.
//   - written: the file names of the pages the run wrote.
//
// Returns:
//   - error: the failure to list or remove a stale page.
func prune(out, rootName string, written map[string]bool) error {
	stale, err := filepath.Glob(filepath.Join(out, rootName+"_*"+pageExt))
	if err != nil {
		return fmt.Errorf("list pages: %w", err)
	}

	for _, path := range stale {
		if written[filepath.Base(path)] {
			continue
		}

		err = os.Remove(path)
		if err != nil {
			return fmt.Errorf("remove stale page: %w", err)
		}
	}

	return nil
}
