// Copyright (c) Nicholas Fedor 2026 <nick@nickfedor.com>
// SPDX-License-Identifier: AGPL-3.0-or-later

// Command docgen writes the CLI reference of gofi as Hugo content, one page with frontmatter per
// command. The pages go into the CLI reference section of the site under docs. They come from the
// same cobra command tree the binary runs. docgen executes none of the commands.
//
//	go run ./tools/docgen -out ./docs/content/reference/cli-reference
package main
