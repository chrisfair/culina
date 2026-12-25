package main

import (
	"embed"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"runtime"

	"github.com/wailsapp/wails/v3/pkg/application"

	"culina/internal/api"
	"culina/internal/store"
)

const appVersion = "0.3.0"

//go:embed all:frontend/dist
var assets embed.FS

func init() {
	if runtime.GOOS != "linux" {
		return
	}
	// Keep GPU acceleration and Wayland backend clean under Hyprland/NVIDIA.
	_ = os.Unsetenv("LIBGL_ALWAYS_SOFTWARE")
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if os.Getenv("XDG_SESSION_TYPE") == "" {
			_ = os.Setenv("XDG_SESSION_TYPE", "wayland")
		}
		if os.Getenv("GDK_BACKEND") == "x11" {
			_ = os.Unsetenv("GDK_BACKEND")
		}
	}
	if os.Getenv("WEBKIT_DISABLE_DMABUF_RENDERER") == "" {
		_ = os.Setenv("WEBKIT_DISABLE_DMABUF_RENDERER", "1")
	}
}

func main() {
	var (
		dataDir = flag.String("data-dir", "", "Directory for culina.db, images, and exports (default ~/Documents/Recipes)")
		webMode = flag.Bool("web", false, "Run as a local HTTP server instead of opening the desktop window")
		addr    = flag.String("addr", "127.0.0.1:8765", "Listen address for --web mode")
		verFlag = flag.Bool("version", false, "Print version and exit")
	)
	flag.Parse()

	if *verFlag {
		fmt.Printf("culina v%s\n", appVersion)
		return
	}

	st, err := store.Open(*dataDir)
	if err != nil {
		log.Fatalf("failed to open recipe store: %v", err)
	}
	defer func() { _ = st.Close() }()

	distFS, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		distFS = assets
	}
	srv := api.NewServer(st, distFS)
	defer srv.Close()

	if *webMode {
		log.Printf("culina v%s serving %s on http://%s", appVersion, st.DataDir(), *addr)
		if err := http.ListenAndServe(*addr, srv.Handler()); err != nil {
			log.Fatalf("server failed: %v", err)
		}
		return
	}

	srv.StartLANIfEnabled()

	app := application.New(application.Options{
		Name:        "Culina",
		Description: "Culina - Local Recipe Book & Meal Planner",
		Assets: application.AssetOptions{
			Handler: srv.Handler(),
		},
		Linux: application.LinuxOptions{
			ProgramName: "culina",
		},
		Mac: application.MacOptions{
			ApplicationShouldTerminateAfterLastWindowClosed: true,
		},
	})

	app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "Culina — Local Recipe Book",
		Width:            1360,
		Height:           880,
		MinWidth:         960,
		MinHeight:        640,
		BackgroundColour: application.NewRGBA(24, 20, 17, 255),
		URL:              "/",
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
