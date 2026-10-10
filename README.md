<!-- markdownlint-disable -->

<p align="center">
  <img src=".github/assets/logo.svg" alt="gofi logo" width="128"/>
</p>

<h1 align="center">gofi</h1>

<p align="center">
  <em>A terminal music player.</em>
</p>

<!-- markdownlint-enable -->

## Installation

### Release

### Go Install

Run the following CLI command:

```bash
go install github.com/nicholas-fedor/gofi@latest
```

### From Source

1. Clone the repository

    ```bash
    git clone https://github.com/nicholas-fedor/gofi
    ```

2. Enter the directory

    ```bash
    cd gofi
    ```

3. Build the binary

    ```bash
    go build -o ./bin/gofi
    ```

## Quick Start

1. Run the application from the terminal

    ```bash
    gofi
    ```

2. Use the navigation keys to select the provider
3. Follow the prompts to setup the provider
4. Navigate through the provider menu to select your music
5. Start playing

## Configuration

All configuration is done through either the TUI or CLI. Configuration data is stored locally in a SQLite database under the XDG data directory.

## Music Providers

### Filesystem

### Internet Radio

### Navidrome

### Plex

### Youtube
