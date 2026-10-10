---
title: "gofi source add youtube"
linkTitle: "youtube"
description: "Turn on YouTube and YouTube Music, played through the yt-dlp you install"
type: docs
---

Turn on YouTube and YouTube Music, played through the yt-dlp you install

Turn on YouTube and YouTube Music, played through the yt-dlp you install, which needs a JavaScript runtime such as Deno. gofi doctor checks both. The source is called youtube unless you name it, keeps no credentials, and shows in gofi from its next start. gofi source remove youtube turns it off.

## Usage

```text
gofi source add youtube [NAME] [flags]
```

## Examples

```bash
gofi source add youtube
```

## Global flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
