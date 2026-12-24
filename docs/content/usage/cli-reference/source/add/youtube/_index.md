---
title: "gofi source add youtube"
linkTitle: "youtube"
description: "Add YouTube and YouTube Music"
type: docs
---

Add YouTube and YouTube Music. The source is called YouTube unless you name it.

Browser cookies and live streams need yt-dlp and a JavaScript runtime like Deno. gofi doctor checks both.

Without a flag, gofi searches and plays without an account. Use one flag or both to list your playlists. Quit gofi first.

## Usage

```text
gofi source add youtube [NAME] [flags]
```

## Examples

```bash
gofi source add youtube
gofi source add youtube --cookies-from-browser firefox
gofi source add youtube --google
gofi source add youtube --cookies-from-browser brave --google
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--cookies-from-browser` | string | | Use your YouTube session from BROWSER[:PROFILE] like firefox or chrome:"Profile 1" |
| `--google` | bool | | List your playlists through a Google account and your own Google Cloud OAuth client |
