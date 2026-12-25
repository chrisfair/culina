APP_NAME := culina
BUILD_TAGS := gtk3,desktop,production,webkit2_41
PREFIX ?= /usr
LOCAL_PREFIX := $(HOME)/.local
BINDIR := $(LOCAL_PREFIX)/bin
ICONDIR := $(LOCAL_PREFIX)/share/icons/hicolor/scalable/apps
DESKTOPDIR := $(LOCAL_PREFIX)/share/applications
ADDR ?= 127.0.0.1:8765

.PHONY: help all frontend build test coverage check run web windows install install-desktop pkg pacman pacman-install aur release deploy clean

all: build

help:
	@echo "Culina Makefile targets:"
	@echo "  make build                 Build Vue 3 frontend and native Wails v3 binary"
	@echo "  make test                  Run Go -race tests and Vitest frontend tests"
	@echo "  make coverage              Run coverage suite and enforce >= 95% gate"
	@echo "  make check                 Run coverage gate and full build"
	@echo "  make run                   Build and launch the desktop app"
	@echo "  make web                   Build and serve on http://$(ADDR)"
	@echo "  make windows               Cross-compile Windows x64 and ARM64 portable ZIPs"
	@echo "  make install-desktop       Build and install into ~/.local"
	@echo "  make install               Install into \$$(DESTDIR)\$$(PREFIX)"
	@echo "  make pkg / pacman          Build Arch package with makepkg"
	@echo "  make pacman-install        Build and install Arch package via pacman"
	@echo "  make aur                   Verify checksum/makepkg and push to AUR"
	@echo "  make release VERSION=X.Y.Z Bump, tag, verify, push AUR & GitHub release"
	@echo "  make deploy [VERSION=X.Y.Z] Run release (if VERSION set) or aur"
	@echo "  make clean                 Remove build artifacts and coverage output"

frontend:
	cd frontend && (npm ci --no-audit --no-fund || npm install --no-audit --no-fund) && npm run build

build: frontend
	go build -tags "$(BUILD_TAGS)" -ldflags="-s -w" -o $(APP_NAME) .

test:
	go test -tags "gtk3,desktop,webkit2_41" -v -race ./...
	cd frontend && npm run test

coverage:
	bash ./scripts/run-coverage.sh

check: coverage build

run: build
	./$(APP_NAME)

web: build
	./$(APP_NAME) --web --addr $(ADDR)

windows: frontend
	mkdir -p dist
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -tags "desktop,production" -ldflags="-s -w -H=windowsgui" -o dist/culina-amd64.exe .
	CGO_ENABLED=0 GOOS=windows GOARCH=arm64 go build -tags "desktop,production" -ldflags="-s -w -H=windowsgui" -o dist/culina-arm64.exe .
	rm -rf dist/stage-amd64 dist/stage-arm64
	mkdir -p dist/stage-amd64 dist/stage-arm64
	cp dist/culina-amd64.exe dist/stage-amd64/culina.exe && cp assets/culina.ico README.md dist/stage-amd64/
	cp dist/culina-arm64.exe dist/stage-arm64/culina.exe && cp assets/culina.ico README.md dist/stage-arm64/
	(cd dist/stage-amd64 && zip -q -r ../Culina-windows-amd64.zip .)
	(cd dist/stage-arm64 && zip -q -r ../Culina-windows-arm64.zip .)
	rm -rf dist/stage-amd64 dist/stage-arm64 dist/culina-amd64.exe dist/culina-arm64.exe
	@ls -lh dist/*.zip

install:
	install -Dm755 $(APP_NAME) "$(DESTDIR)$(PREFIX)/bin/$(APP_NAME)"
	install -Dm644 assets/culina.svg "$(DESTDIR)$(PREFIX)/share/icons/hicolor/scalable/apps/culina.svg"
	install -Dm644 assets/culina.desktop "$(DESTDIR)$(PREFIX)/share/applications/culina.desktop"

install-desktop: build
	install -Dm755 $(APP_NAME) "$(BINDIR)/$(APP_NAME)"
	install -Dm644 assets/culina.svg "$(ICONDIR)/culina.svg"
	install -Dm644 assets/culina.desktop "$(DESKTOPDIR)/culina.desktop"

pkg: pacman

pacman:
	makepkg -f -C --noconfirm

pacman-install: pacman
	sudo pacman -U --noconfirm $(APP_NAME)-*.pkg.tar*

aur:
	./scripts/push-aur.sh

release:
	@if [ -z "$(VERSION)" ]; then \
		echo "Usage: make release VERSION=0.2.2"; \
		exit 1; \
	fi
	bash ./scripts/release.sh $(VERSION)

deploy:
	@if [ -n "$(VERSION)" ]; then \
		$(MAKE) release VERSION=$(VERSION); \
	else \
		$(MAKE) aur; \
	fi

clean:
	rm -f $(APP_NAME) *.pkg.tar* *.tar.gz
	rm -rf frontend/dist pkg src dist coverage coverage.out
