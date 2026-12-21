// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command docgen writes the CLI reference of gofi as Hugo content.
//
// Each command gets one page with frontmatter, in the CLI reference section of the site under docs,
// from the same cobra command tree the binary runs. docgen executes none of the commands.
//
//	go run ./tools/docgen -out ./docs/content/usage/cli-reference
package main
