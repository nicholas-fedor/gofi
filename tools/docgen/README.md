# docgen

docgen writes gofi's CLI reference as Markdown, one page per command, into `docs/cli/`.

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

Each page has the command's description, usage lines, examples, subcommands, its own flags, the global flags it inherits, and links back to its parent and the index. Defaults that are their type's zero value are left blank, as `--help` leaves them out. Help text keeps its wording. Its tab-indented command lines, as in cobra's completion help, become code blocks, and its headings become bold lines, so every page keeps one heading outline.

## Usage

```bash
task docs
```

or directly:

```bash
go run ./tools/docgen -out ./docs/cli
```

| Flag   | Default      | Description                              |
|--------|--------------|------------------------------------------|
| `-out` | `./docs/cli` | Directory to write the Markdown pages to |

## Output

```text
docs/cli/
    README.md                      Index: every command and the global flags
    gofi_auth.md
    gofi_auth_init.md
    ...
    gofi_volume.md
```

Pages are named after the command path, such as `gofi_source_add_jellyfin.md`. A run removes the `gofi_*.md` pages of commands the tree no longer has and leaves every other file in the directory alone.

## Notes

- docgen is part of the main module. It has no `go.mod` of its own.
- The templates are embedded, so docgen runs from any working directory.
- Run `task docs` after any change to a command's descriptions, arguments, examples or flags, and commit the regenerated pages.
