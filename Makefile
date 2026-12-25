APP_NAME := culina
BUILD_TAGS := gtk3,desktop,production,webkit2_41
PREFIX ?= $(HOME)/.local
BINDIR := $(PREFIX)/bin
ICONDIR := $(PREFIX)/share/icons/hicolor/scalable/apps
DESKTOPDIR := $(PREFIX)/share/applications

.PHONY: all frontend build test run install-desktop clean

all: build

frontend:
	cd frontend && npm install && npm run build

build: frontend
	go build -tags "$(BUILD_TAGS)" -ldflags="-s -w" -o $(APP_NAME) .

test:
	go test -tags "gtk3,desktop,webkit2_41" -v -race ./...

run: build
	./$(APP_NAME)

install-desktop: build
	install -Dm755 $(APP_NAME) "$(BINDIR)/$(APP_NAME)"
	install -Dm644 assets/culina.svg "$(ICONDIR)/culina.svg"
	install -Dm644 assets/culina.desktop "$(DESKTOPDIR)/culina.desktop"

clean:
	rm -f $(APP_NAME)
	rm -rf frontend/dist
