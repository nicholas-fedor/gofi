// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"path"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// commandDoc is one command's page. Fields stay exported because text/template reads only
// exported fields.
type commandDoc struct {
	// Path is the full command path, such as gofi config set.
	Path string
	// Name is the command's own name, such as set, which the site's navigation shows.
	Name string
	// Short is the one-line description.
	Short string
	// Long is the full description, or empty when the command has none beyond Short.
	Long string
	// Example is the example block without its common indentation.
	Example string
	// Dir is the page's directory below the reference, such as config/set. It is empty for the
	// root command, whose page is the reference's index.
	Dir string
	// URL is the page's address on the site, such as /cli-reference/config/set/.
	URL string
	// Usage lists the usage lines, as the command's help prints them.
	Usage []string
	// Flags lists the command's own flags.
	Flags []flagDoc
	// Inherited lists the flags the command inherits from its parents.
	Inherited []flagDoc
	// Subcommands lists the pages of the available subcommands, in help order.
	Subcommands []*commandDoc
}

// flagDoc is one flag's row in a flag table.
type flagDoc struct {
	// Name is the long flag name, without dashes.
	Name string
	// Shorthand is the one-letter shorthand, or empty.
	Shorthand string
	// Type is the value type, such as string or bool.
	Type string
	// Default is the default value, or empty when it is the type's zero value.
	Default string
	// Usage is the flag's description.
	Usage string
}

// indexDoc is the reference's index page, which is also the root command's page.
type indexDoc struct {
	// Root is the root command's page.
	Root *commandDoc
	// Commands lists every other command's page, depth first in help order.
	Commands []*commandDoc
}

// Where the pages go on the site.
const (
	// indexFile is the page of every directory. For the root command it is the reference's index.
	// Each other command's page is in a directory of its own, and the pages of its subcommands
	// nest below it.
	indexFile = "_index.md"
	// sectionURL is the address of the reference on the site, which every page's address starts
	// with.
	sectionURL = "/cli-reference/"
)

// zeroDefaults lists the default values that cobra's help leaves out, because they are the zero
// value of their flag's type.
var zeroDefaults = []string{"", "false", "0", "0s", "[]"}

// extract builds the pages of a command and of its available subcommands. Hidden and deprecated
// commands and cobra's help command are left out, as the binary's help leaves them out.
//
// Parameters:
//   - cmd: the command to document.
//
// Returns:
//   - *commandDoc: the command's page, with its subcommands' pages.
func extract(cmd *cobra.Command) *commandDoc {
	// Reading the inherited flags first merges them into the command's flag set, as running the
	// command does. The usage line then matches the binary's help.
	inherited := flagDocs(cmd.InheritedFlags())

	dir := pageDir(cmd)

	doc := &commandDoc{
		Path:        cmd.CommandPath(),
		Name:        cmd.Name(),
		Short:       cmd.Short,
		Long:        longText(cmd),
		Example:     dedent(cmd.Example),
		Dir:         dir,
		URL:         pageURL(dir),
		Usage:       usageLines(cmd),
		Flags:       flagDocs(cmd.LocalFlags()),
		Inherited:   inherited,
		Subcommands: nil,
	}

	for _, child := range cmd.Commands() {
		if !child.IsAvailableCommand() || child.IsAdditionalHelpTopicCommand() {
			continue
		}

		doc.Subcommands = append(doc.Subcommands, extract(child))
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

// pageDir names a command's directory below the reference after its path without the root
// command, such as config/set for gofi config set. The root command's page is the index.
//
// Parameters:
//   - cmd: the command.
//
// Returns:
//   - string: the directory, with slashes, or empty for the root command.
func pageDir(cmd *cobra.Command) string {
	names := strings.Fields(cmd.CommandPath())

	return path.Join(names[1:]...)
}

// pageURL returns the site address of the page in a directory below the reference.
//
// Parameters:
//   - dir: the page's directory, or empty for the index.
//
// Returns:
//   - string: the address, such as /cli-reference/config/set/.
func pageURL(dir string) string {
	if dir == "" {
		return sectionURL
	}

	return sectionURL + dir + "/"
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
