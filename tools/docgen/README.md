# docgen

docgen writes gofi's CLI reference as Hugo content, one page with frontmatter per command, into `docs/content/reference/cli-reference/`, the CLI reference section of the documentation site under `docs/`.

## How It Works

docgen builds the same cobra command tree the binary runs, with `cmd.NewRootCmd`, and reads its metadata. docgen runs none of the commands. The pages always match the binary's commands. It adds cobra's `completion` command the way the binary does when it runs.

The bootstrap flags `--data-dir` and `--log-level` take `GOFI_DATA_DIR` and `GOFI_LOG_LEVEL` only when a command runs. The pages show the built-in defaults whatever the environment of whoever generates them.

## Layout

```text
tools/docgen/
    doc.go            Package comment
    main.go           Flags and the entry point
    extractor.go      Page data for the templates, and the walk of the command tree into it
    markdown.go       Turns help text into Markdown
    generator.go      Writes every page and removes stale ones
    renderer.go       Renders the embedded templates
    templates/
        command.tmpl  A command's page
        index.tmpl    The index page, which is also the root command's page
```

## What Is Documented

Every command that `gofi --help` lists except `help`, and their subcommands. Hidden commands, such as `gofi debug`, and deprecated commands get no page.

Each page starts with Hugo frontmatter: the command path as the `title`, the command's own name as the `linkTitle` the site's navigation shows, its one-line description as the `description`, and `type: docs`. The values are double-quoted, so a colon or a quote in a description cannot change the frontmatter. The page then has the command's description, usage lines, examples, subcommands, its own flags and the global flags it inherits. Links between pages are relative to the page, such as `set/` on the page of `gofi config`, so they stay inside the version of the site the page is published in. Defaults that are their type's zero value are left blank, as `--help` leaves them out. Help text keeps its wording. Its tab-indented command lines, as in cobra's completion help, become code blocks, and its headings become bold lines. Every page keeps one heading outline.

## Usage

```bash
task docs:gen
```

or directly:

```bash
go run ./tools/docgen -out ./docs/content/reference/cli-reference
```

| Flag   | Default                        | Description                          |
|--------|--------------------------------|--------------------------------------|
| `-out` | `./docs/content/reference/cli-reference` | Directory to write the Hugo pages to |

## Output

Each command's page is the `_index.md` of a directory named after the command, nested below its parent command's directory. The site lists subcommands below their parent:

```text
docs/content/reference/cli-reference/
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

`TestReferenceIsCurrent` generates the reference into a temporary directory and fails when a committed page differs, is missing, or documents no command, so `task test` and `task check` catch a reference that `task docs:gen` was not run for.

## Notes

- docgen is part of the main module. It has no `go.mod` of its own. The site's `docs/go.mod` only pins the Hugo theme module.
- The templates are embedded, so docgen runs from any working directory.
- Run `task docs:gen` after any change to a command's descriptions, arguments, examples or flags, and commit the regenerated pages.
