# docgen

docgen writes gofi's CLI reference as Hugo content, one page with frontmatter per command, into `docs/content/cli-reference/`, the CLI reference section of the documentation site under `docs/`.

## How it works

docgen builds the same cobra command tree the binary runs, with `cmd.NewRootCmd`, and reads its metadata. No command is executed, so the pages cannot drift from the shipped commands. It adds cobra's `completion` command the way the binary does when it runs.

The bootstrap flags `--data-dir` and `--log-level` take their defaults from `GOFI_DATA_DIR` and `GOFI_LOG_LEVEL`. docgen clears both before it builds the tree, so the pages show the built-in defaults and not the environment of whoever ran it.

## Layout

```text
tools/docgen/
    doc.go            Package comment
    main.go           Flags and the entry point
    models.go         Page data for the templates
    extractor.go      Walks the command tree into page data
    markdown.go       Turns help text into Markdown
    generator.go      Writes every page and removes stale ones
    renderer.go       Renders the embedded templates
    templates/
        command.tmpl  A command's page
        index.tmpl    The index page, which is also the root command's page
```

## What is documented

Every command that `gofi --help` lists except `help`, and their subcommands. Hidden commands, such as `gofi debug`, and deprecated commands get no page.

Each page starts with Hugo frontmatter: the command path as the `title`, the command's own name as the `linkTitle` the site's navigation shows, its one-line description as the `description`, and `type: docs`. The values are double-quoted, so a colon or a quote in a description cannot change the frontmatter. The page then has the command's description, usage lines, examples, subcommands, its own flags and the global flags it inherits. Links between pages use the site's addresses, such as `/cli-reference/config/set/`. Defaults that are their type's zero value are left blank, as `--help` leaves them out. Help text keeps its wording. Its tab-indented command lines, as in cobra's completion help, become code blocks, and its headings become bold lines, so every page keeps one heading outline.

## Usage

```bash
task docs
```

or directly:

```bash
go run ./tools/docgen -out ./docs/content/cli-reference
```

| Flag   | Default                        | Description                          |
|--------|--------------------------------|--------------------------------------|
| `-out` | `./docs/content/cli-reference` | Directory to write the Hugo pages to |

## Output

Each command's page is the `_index.md` of a directory named after the command, nested below its parent command's directory, so the site lists subcommands below their parent:

```text
docs/content/cli-reference/
    _index.md                      Index: every command and the global flags
    auth/_index.md
    auth/init/_index.md
    ...
    source/add/jellyfin/_index.md
    ...
    volume/_index.md
```

A run removes the `_index.md` of every directory whose command the tree no longer has, and then each directory left empty. Every other file stays.

## Checks

`TestReferenceIsCurrent` generates the reference into a temporary directory and fails when a committed page differs, is missing, or documents no command, so `task test` and `task check` catch a reference that `task docs` was not run for.

## Notes

- docgen is part of the main module. It has no `go.mod` of its own. The site's `docs/go.mod` only pins the Hugo theme module.
- The templates are embedded, so docgen runs from any working directory.
- Run `task docs` after any change to a command's descriptions, arguments, examples or flags, and commit the regenerated pages.
