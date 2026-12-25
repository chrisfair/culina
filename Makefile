APP_NAME := culina
BUILD_TAGS := gtk3,desktop,production,webkit2_41
PREFIX ?= /usr
LOCAL_PREFIX := $(HOME)/.local
BINDIR := $(LOCAL_PREFIX)/bin
ICONDIR := $(LOCAL_PREFIX)/share/icons/hicolor/scalable/apps
DESKTOPDIR := $(LOCAL_PREFIX)/share/applications

.PHONY: all frontend build test coverage run install install-desktop aur clean

all: build

frontend:
	cd frontend && (npm ci --no-audit --no-fund || npm install --no-audit --no-fund) && npm run build

build: frontend
	go build -tags "$(BUILD_TAGS)" -ldflags="-s -w" -o $(APP_NAME) .

test:
	go test -tags "gtk3,desktop,webkit2_41" -v -race ./...
	cd frontend && npm run test

coverage:
	bash ./scripts/run-coverage.sh

run: build
	./$(APP_NAME)

install:
	install -Dm755 $(APP_NAME) "$(DESTDIR)$(PREFIX)/bin/$(APP_NAME)"
	install -Dm644 assets/culina.svg "$(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps/culina.svg"
	install -Dm644 assets/culina.desktop "$(DESTDIR)$(PREFIX)/share/applications/culina.desktop"

install-desktop: build
	install -Dm755 $(APP_NAME) "$(BINDIR)/$(APP_NAME)"
	install -Dm644 assets/culina.svg "$(ICONDIR)/culina.svg"
	install -Dm644 assets/culina.desktop "$(DESKTOPDIR)/culina.desktop"

aur:
	./scripts/push-aur.sh

clean:
	rm -f $(APP_NAME) *.pkg.tar* *.tar.gz
	rm -rf frontend/dist pkg src
