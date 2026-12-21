---
title: "gofi podcast add"
linkTitle: "add"
description: "Subscribe to a podcast by its feed URL"
type: docs
---

Subscribe to a podcast by its feed URL

Subscribe to a podcast by its feed URL. A private feed's URL carries a token or a password, so it stays off the command line. With - in place of the URL, gofi asks for it without showing it. It keeps a private feed's URL in the secrets store. A URL with a user name or a query string is private, and so is one added with --private, for a feed whose token is in its path. gofi asks for the secrets file's passphrase when your credentials live there. A private feed is added while gofi is closed.

## Usage

```text
gofi podcast add URL | - [flags]
```

## Examples

```bash
gofi podcast add https://feeds.example.com/song-exploder.xml
gofi podcast add -
gofi podcast add - --private
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--private` | bool | | Keep the URL in the secrets store, for a feed whose token is in its path (with -) |

## Global Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `--data-dir` | string | | Directory for the database and other data (env GOFI_DATA_DIR) |
| `--debug` | bool | | Log at the debug level, as --log-level debug does (--log-level wins when both are given) |
| `--log-level` | string | `info` | Log level: debug, info, warn or error (env GOFI_LOG_LEVEL) |
