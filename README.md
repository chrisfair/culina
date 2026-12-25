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

## Build and Run

```bash
make test
make build
./culina
```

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
