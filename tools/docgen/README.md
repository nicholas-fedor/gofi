# docgen

docgen writes gofi's CLI reference to `docs/content/usage/cli-reference/`.

```bash
task docs:gen
```

Run it after you change a command's description, arguments, examples, or flags, and commit the pages. `task test` fails while they are out of date. Never edit them by hand.

To write the pages to another directory, run docgen with `-out`.

```bash
go run ./tools/docgen -out ./out
```

## How It Works

- docgen reads the same command tree as the gofi binary. It runs none of the commands.
- Each command gets an `_index.md` in a directory named after it, inside its parent command's directory.
- Hidden and deprecated commands get no page.
- docgen removes the page of a command that no longer exists.
- The pages show the built-in defaults, even with `GOFI_DATA_DIR` or `GOFI_LOG_LEVEL` set.

## Files

| File           | Does                                           |
|----------------|------------------------------------------------|
| `main.go`      | Reads the flags                                |
| `extractor.go` | Collects each command's details                |
| `markdown.go`  | Turns help text into Markdown                  |
| `renderer.go`  | Fills in the templates                         |
| `generator.go` | Writes the pages and removes stale ones        |
| `templates/`   | Holds the templates of a command and the index |
