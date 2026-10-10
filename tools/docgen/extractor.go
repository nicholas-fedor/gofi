// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// Page file names.
const (
	// indexFile is the root command's page, which GitHub shows for the directory.
	indexFile = "README.md"
	// pageExt is the extension of every page.
	pageExt = ".md"
)

// zeroDefaults lists the default values that cobra's help leaves out, because they are the zero
// value of their flag's type.
var zeroDefaults = []string{"", "false", "0", "0s", "[]"}

// extract builds the pages of cmd and of its available subcommands. Hidden and deprecated
// commands, and cobra's help command, are left out, as the binary's help leaves them out.
//
// Parameters:
//   - cmd: the command to document.
//   - parent: the parent command's page, or nil for the root command.
//
// Returns:
//   - *commandDoc: the command's page, with its subcommands' pages.
func extract(cmd *cobra.Command, parent *commandDoc) *commandDoc {
	// Reading the inherited flags first merges them into the command's flag set, as running the
	// command does, so the usage line matches the binary's help.
	inherited := flagDocs(cmd.InheritedFlags())

	doc := &commandDoc{
		Parent:      parent,
		Path:        cmd.CommandPath(),
		Short:       cmd.Short,
		Long:        longText(cmd),
		Example:     dedent(cmd.Example),
		File:        pageFile(cmd),
		Usage:       usageLines(cmd),
		Flags:       flagDocs(cmd.LocalFlags()),
		Inherited:   inherited,
		Subcommands: nil,
	}

	for _, child := range cmd.Commands() {
		if !child.IsAvailableCommand() || child.IsAdditionalHelpTopicCommand() {
			continue
		}

		doc.Subcommands = append(doc.Subcommands, extract(child, doc))
	}

	return doc
}

// flatten lists the pages below doc, depth first in help order, without doc itself.
//
// Parameters:
//   - doc: the page to start from.
//
// Returns:
//   - []*commandDoc: the pages of every command below doc.
func flatten(doc *commandDoc) []*commandDoc {
	pages := make([]*commandDoc, 0, len(doc.Subcommands))

	for _, sub := range doc.Subcommands {
		pages = append(pages, sub)
		pages = append(pages, flatten(sub)...)
	}

	return pages
}

// pageFile names a command's page after its path, such as gofi_config_set.md. The root command's
// page is the index.
//
// Parameters:
//   - cmd: the command.
//
// Returns:
//   - string: the page's file name.
func pageFile(cmd *cobra.Command) string {
	if !cmd.HasParent() {
		return indexFile
	}

	return strings.ReplaceAll(cmd.CommandPath(), " ", "_") + pageExt
}

// longText returns the command's description beyond its one-line summary, as Markdown.
//
// Parameters:
//   - cmd: the command.
//
// Returns:
//   - string: the long description, or empty when it is missing or only repeats Short.
func longText(cmd *cobra.Command) string {
	long := strings.TrimSpace(cmd.Long)
	if long == strings.TrimSpace(cmd.Short) {
		return ""
	}

	return helpMarkdown(long)
}

// usageLines returns the usage lines the command's help prints: the command line when the
// command runs, and the subcommand form when it has subcommands.
//
// Parameters:
//   - cmd: the command.
//
// Returns:
//   - []string: the usage lines.
func usageLines(cmd *cobra.Command) []string {
	var lines []string

	if cmd.Runnable() {
		lines = append(lines, cmd.UseLine())
	}

	if cmd.HasAvailableSubCommands() {
		lines = append(lines, cmd.CommandPath()+" [command]")
	}

	return lines
}

// flagDocs returns a row for each visible flag of a flag set, in name order.
//
// Parameters:
//   - flags: the flag set.
//
// Returns:
//   - []flagDoc: the rows, or nil when every flag is hidden.
func flagDocs(flags *pflag.FlagSet) []flagDoc {
	var docs []flagDoc

	flags.VisitAll(func(flag *pflag.Flag) {
		if flag.Hidden {
			return
		}

		value := flag.DefValue
		if slices.Contains(zeroDefaults, value) {
			value = ""
		}

		docs = append(docs, flagDoc{
			Name:      flag.Name,
			Shorthand: flag.Shorthand,
			Type:      flag.Value.Type(),
			Default:   value,
			Usage:     flag.Usage,
		})
	})

	return docs
}

// dedent removes the indentation every non-blank line of text shares, and the blank lines and
// trailing spaces around it.
//
// Parameters:
//   - text: the text, such as a cobra example.
//
// Returns:
//   - string: the text without its common indentation.
func dedent(text string) string {
	lines := strings.Split(strings.Trim(text, "\n"), "\n")
	indent := -1

	for _, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}

		width := len(line) - len(strings.TrimLeft(line, " \t"))
		if indent < 0 || width < indent {
			indent = width
		}
	}

	for i, line := range lines {
		lines[i] = line[min(max(indent, 0), len(line)):]
	}

	return strings.TrimRight(strings.Join(lines, "\n"), " \t\n")
}
