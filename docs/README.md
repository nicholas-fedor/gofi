# gofi Documentation

This directory is the source of gofi's documentation site at <https://gofi.nickfedor.com/>. [Hugo](https://gohugo.io/) builds the site with the [Hextra](https://github.com/imfing/hextra) theme.

## Prerequisites

- [Hugo](https://gohugo.io/installation/), the version the docs workflow pins or later
- [Go](https://go.dev/), which Hugo Modules need
- [Task](https://taskfile.dev/)
- [lychee](https://lychee.cli.rs/guides/getting-started/) and Python 3 for the preview and its link check

## Local Development

Run the tasks from the repository's root.

```bash
task docs
```

The task serves the site at <http://localhost:1313/> and reloads it on each change. `task docs:build` writes the site to `docs/public/` instead.

To preview the published site with this checkout as `nightly`:

```bash
task docs:preview:build
task docs:preview:serve
```

The preview runs at <http://localhost:1314/>. `task docs:check` assembles the preview and checks its links, as the docs workflow does.

## Layout

| Path          | Contents                                                   |
|---------------|------------------------------------------------------------|
| `content/`    | The pages                                                  |
| `layouts/`    | The site's overrides of the theme's templates and partials |
| `assets/`     | The site's styles and the version selector's script        |
| `static/`     | The web fonts                                              |
| `root/`       | The pages at the site's root, outside every version        |
| `hugo.yaml`   | The site's configuration                                   |
| `go.mod`      | The theme's version, as a Hugo Module                      |
| `lychee.toml` | The settings of the link check                             |

The navbar logo and the favicons are gofi's logo in `.github/assets/`, which `hugo.yaml` mounts.

## The Demo

The home page shows a recording of gofi in `static/images/demo.webm` and `demo.mp4`, with a still of it in `demo.png`. `task docs:demo` records them again with `demo/record.sh`. The script runs the gofi of `task build` as `gofi serve` on your own library, in Ghostty in a nested Xwayland window, and types the demo's keys there with xdotool while ffmpeg records. Playback is real, so you hear it, and the queue ends up holding the track the demo plays. It needs Xwayland, Ghostty, xdotool and ffmpeg, and gofi must not be running.

## Writing Pages

- A page has no top-level heading. The theme renders the `title`.
- Write links between pages relative to the page, such as `../../../reference/files/#logs` on `usage/tui/keys.md`. Each version has its own directory, so a link that starts with `/` would leave the version. The build fails on such a link, on a link to a missing page, and on an anchor the page does not have.
- Use the theme's shortcodes for callouts, tabs and cards.
- `task docs:gen` writes the CLI reference in `content/reference/cli-reference/` from gofi's command tree. Never edit those pages by hand.
- `task generate` writes the gofi Light and gofi Dark colors into `assets/css/custom.css` and `root/site.css` from `design/tokens.json`.

## Versions

The published site keeps one directory for each version, such as `nightly/` or `v0.1.0/`, beside a `versions.json` that lists them. The `cf-pages` branch holds that tree, and Cloudflare Pages deploys the branch unchanged.

The Publish Documentation workflow builds the site and pushes it to `cf-pages`. A push to `main` rebuilds `nightly`. A release publishes its own version, and the newest release is also published as `latest`. Each version is built once, from its own checkout.

The root pages send a visitor to `latest`, or to `nightly` before the first release. The root 404 page answers every missing path. Inside a version it offers that version's home page. Elsewhere it looks for the same page in `latest`.

The workflow builds on the existing `cf-pages` branch. Before the first publish, create it as an empty branch:

```bash
git switch --orphan cf-pages
git commit --allow-empty -m "docs: start the published site"
git push origin cf-pages
```
