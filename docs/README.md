# gofi Documentation

This directory is the source of gofi's documentation site at <https://gofi.nickfedor.com/>. [Hugo](https://gohugo.io/) builds the site with the [Hextra](https://github.com/imfing/hextra) theme.

## Prerequisites

- [Hugo](https://gohugo.io/installation/) at the version the docs workflow pins or later
- [Go](https://go.dev/) for Hugo Modules
- [Task](https://taskfile.dev/)
- [lychee](https://lychee.cli.rs/guides/getting-started/) and Python 3 for the preview and its link check

## Local Development

Run the tasks from the repository's root.

```bash
task docs
```

The task serves the site at <http://localhost:1313/> and reloads it on each change. `task docs:build` writes the site to `docs/public/` instead.

Preview the published site with this checkout as `nightly`.

```bash
task docs:preview:build
task docs:preview:serve
```

The preview runs at <http://localhost:1314/>. `task docs:check` assembles the preview and checks its links. The docs workflow runs the same check.

## Layout

| Path          | Contents                                                   |
|---------------|------------------------------------------------------------|
| `content/`    | The pages                                                  |
| `layouts/`    | The site's overrides of the theme's templates and partials |
| `assets/`     | The site's styles and the version selector's script        |
| `static/`     | The web fonts                                              |
| `root/`       | The pages at the site's root                               |
| `hugo.yaml`   | The site's configuration                                   |
| `go.mod`      | The theme's version                                        |
| `lychee.toml` | The settings of the link check                             |

The navbar logo and the favicons are gofi's logo in `.github/assets/`. `hugo.yaml` mounts them.

## The Demo

The home page shows a recording of gofi from `static/images/`. The project's README shows the same recording from `.github/assets/demo.webp`. To record both again:

1. Install Xwayland, Ghostty, xdotool, ffmpeg, SQLite, PipeWire, and WirePlumber.
2. Run `task docs:demo`.
3. Watch the whole recording. Every album needs its cover, and nothing may look broken.

The recording shows a copy of your own library. It leaves your queue alone and plays without sound.

It also draws `.github/assets/social.png`, the preview image of a shared link. `docs/demo/social.sh` draws that image alone.

## Writing Pages

- Say each thing once on the page where a reader looks for it. Link to it from elsewhere.
- Describe tasks. Do not describe every message and dialog.
- Use steps, tables, and lists. Limit a paragraph to two short sentences.
- Use a colon only before a list.
- Put a comma before the last "and" or "or" in a list of three or more items.
- Use a comma only in a list or after an opening phrase. Do not attach a second thought to a sentence with one.
- The `group-*.md` files in `usage/` are the headings of its sidebar. A page belongs to the group whose `weight` comes before its own. Add a new page to the tables in `usage/_index.md` too.
- A page has no top-level heading. The theme renders the `title`.
- Write links between pages relative to the page. A link from `usage/sources/local.md` to the log is `../../files/#log`. The build fails on broken links and on links that start with `/`.
- Use the theme's shortcodes for callouts, tabs, and cards.
- `task docs:gen` writes the CLI reference in `content/usage/cli-reference/` from gofi's command tree. Never edit those pages by hand.
- `task generate` writes the gofi Light and gofi Dark colors into `assets/css/custom.css` and `root/site.css` from `design/tokens.json`.

## Versions

The published site keeps one directory for each version like `nightly/` or `v0.1.0/`. `versions.json` lists them. Cloudflare Pages deploys this tree from the `cf-pages` branch.

The Publish Documentation workflow builds the site and pushes it to `cf-pages`. A push to `main` rebuilds `nightly`. A release publishes its own version. The newest release is also published as `latest`. Each version is built once from its own checkout.

The root pages send a visitor to `latest`. Before the first release, they send a visitor to `nightly`. The root 404 page answers every missing path. Inside a version it offers that version's home page. Elsewhere it looks for the same page in `latest`.

The workflow builds on the existing `cf-pages` branch. Before the first publish, create it as an empty branch.

```bash
git switch --orphan cf-pages
git commit --allow-empty -m "docs: start the published site"
git push origin cf-pages
```
