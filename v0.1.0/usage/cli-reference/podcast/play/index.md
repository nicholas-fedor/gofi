# gofi podcast play

Play an episode of a podcast from where it stopped. The default is the newest episode you have not finished. gofi must be running.

## Usage

```text
gofi podcast play NAME... [flags]
```

## Examples

```bash
gofi podcast play Song Exploder
gofi podcast play Song Exploder --episode 3
```

## Flags

| Flag | Type | Default | Description |
| --- | --- | --- | --- |
| `-e`, `--episode` | string | | Title of the episode or its number in podcast episodes (1 is the newest) |

