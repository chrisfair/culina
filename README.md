# Culina

Native offline desktop recipe manager for Linux built with Go, Wails v3, Vue 3, and SQLite.

All recipes, images, meal plans, and shopping lists live locally in `~/Documents/Recipes` (`culina.db`, `images/`, `exports/`). Normal launch opens a desktop window with no background server or open port.

## Features

- Recipe library with search, categories, tags, favorites, ratings, cook history, and random picker
- Find by Ingredients: instant match against your local book plus live internet search (via `agy` or Gemini API with Google Search grounding) and one-click import
- Serving scaler (`1/2x`, `1x`, `2x`, `3x`, or custom) with fraction formatting
- Interactive cook mode with step timers and audio chime
- Weekly meal planner that sends ingredients to the shopping list
- Multi-list shopping list grouped by aisle with unit-aware quantity merging
- Web recipe URL importer (`schema.org/Recipe` JSON-LD, with AI fallback)
- YouTube-to-recipe importer using `yt-dlp` and the Antigravity CLI (`agy`) by default, or an optional Gemini API key in Settings
- Export to Markdown, Cooklang (`.cook`), and full JSON backup/restore
- Optional in-app LAN sharing toggle under Settings so other devices on your home Wi-Fi can open Culina in a browser (off by default)

## Build and Run

```bash
make help
make check
make coverage
make build
make run
```

Other targets:

- `make test` run Go `-race` tests and Vitest frontend tests
- `make web` run as a local HTTP server on `127.0.0.1:8765`
- `make install-desktop` install binary, icon, and `.desktop` launcher into `~/.local`
- `make pkg` / `make pacman-install` build or install the Arch package locally
- `make aur` verify checksums via `makepkg` and push to AUR
- `make release VERSION=X.Y.Z` run coverage gate, bump version, tag, verify `makepkg`, push to AUR, and publish a GitHub release
- `make deploy [VERSION=X.Y.Z]` runs `release` when `VERSION` is set, otherwise `aur`

Optional flags:

- `--data-dir <path>` override data directory (default `~/Documents/Recipes`)
- `--web` run as a local HTTP server for browser dev or testing
- `--addr <host:port>` listen address for `--web` (default `127.0.0.1:8765`)
- `--version` print version and exit

Install a desktop launcher entry into `~/.local`:

```bash
make install-desktop
```

## YouTube Extraction Setup

Culina uses your existing `agy` sign-in by default (run `agy` once in a terminal if you have not signed in yet) plus `yt-dlp` for metadata, thumbnails, and captions. Alternatively, switch to a Gemini API key under Settings.
