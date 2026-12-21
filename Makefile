NAME := ducorin
APP_NAME := Ducorin
APP_BUNDLE := bin/$(APP_NAME).app

# The version comes from the git tag (v1.0.0 → 1.0.0), so it is written in one place. The release
# workflow passes it explicitly; a build between tags reads like 1.0.0-3-gabc1234.
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//')
# macOS only accepts numbers here, so a between-tags version keeps just its 1.0.0 part.
BUNDLE_VERSION := $(or $(shell echo '$(VERSION)' | grep -Eo '^[0-9]+\.[0-9]+\.[0-9]+'),0.0.0)

# Without this, Apple's compiler marks the binary as needing the macOS it was built on, and older
# Macs refuse to open the app. The minimum is read from Info.plist so it is written in one place.
ifeq ($(shell uname -s),Darwin)
export MACOSX_DEPLOYMENT_TARGET := $(shell sed -n '/LSMinimumSystemVersion/{n;s/.*<string>\(.*\)<\/string>.*/\1/p;}' packaging/macos/Info.plist)
# CGO_CFLAGS also changes Go's build cache key, so C parts compiled for a newer macOS are not reused.
export CGO_CFLAGS := -mmacosx-version-min=$(MACOSX_DEPLOYMENT_TARGET) -O2 -g
export CGO_LDFLAGS := -mmacosx-version-min=$(MACOSX_DEPLOYMENT_TARGET)
endif

# -s -w drops debug symbols and -trimpath drops local folder paths from the binary: about a third smaller.
LDFLAGS := -s -w -X ducorin/internal/server.Version=$(VERSION)
GO_BUILD := go build -trimpath -ldflags="$(LDFLAGS)"

.PHONY: build app windows linux release-mac release-windows-linux web run dev clean

build: web
	$(GO_BUILD) -o bin/$(NAME) ./cmd/$(NAME)

windows: web
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS) -H=windowsgui" -o bin/$(NAME).exe ./cmd/$(NAME)

linux: web
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO_BUILD) -o bin/$(NAME)-linux ./cmd/$(NAME)

# Vite empties dist/ on build; put .gitkeep back so `go build` works on a fresh clone.
web:
	npm --prefix web ci
	npm --prefix web run build
	touch web/dist/.gitkeep

# macOS menu bar app: no Dock icon (LSUIElement), double-click to start.
# Signed ad-hoc because macOS lets only a signed bundle ask to show notifications.
define bundle_app
	rm -rf $(APP_BUNDLE)
	mkdir -p $(APP_BUNDLE)/Contents/MacOS $(APP_BUNDLE)/Contents/Resources
	cp packaging/macos/Info.plist $(APP_BUNDLE)/Contents/Info.plist
	plutil -replace CFBundleShortVersionString -string $(BUNDLE_VERSION) $(APP_BUNDLE)/Contents/Info.plist
	plutil -replace CFBundleVersion -string $(BUNDLE_VERSION) $(APP_BUNDLE)/Contents/Info.plist
	cp packaging/macos/AppIcon.icns $(APP_BUNDLE)/Contents/Resources/AppIcon.icns
	cp $(1) $(APP_BUNDLE)/Contents/MacOS/$(NAME)
	codesign --force --sign - $(APP_BUNDLE)
endef

app: build
	$(call bundle_app,bin/$(NAME))

# Release files go in dist/. The Mac app holds one binary for both Apple silicon and Intel Macs.
release-mac: web
	CGO_ENABLED=1 GOARCH=arm64 $(GO_BUILD) -o bin/mac-arm64/$(NAME) ./cmd/$(NAME)
	CGO_ENABLED=1 GOARCH=amd64 $(GO_BUILD) -o bin/mac-amd64/$(NAME) ./cmd/$(NAME)
	lipo -create -output bin/$(NAME)-universal bin/mac-arm64/$(NAME) bin/mac-amd64/$(NAME)
	$(call bundle_app,bin/$(NAME)-universal)
	mkdir -p dist
	ditto -c -k --keepParent $(APP_BUNDLE) dist/$(APP_NAME)-macos.zip

release-windows-linux: web
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="$(LDFLAGS) -H=windowsgui" -o bin/windows-amd64/$(NAME).exe ./cmd/$(NAME)
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 $(GO_BUILD) -o bin/linux-amd64/$(NAME) ./cmd/$(NAME)
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 $(GO_BUILD) -o bin/linux-arm64/$(NAME) ./cmd/$(NAME)
	mkdir -p dist
	cd bin/windows-amd64 && zip -q ../../dist/$(APP_NAME)-windows-amd64.zip $(NAME).exe
	tar -czf dist/$(APP_NAME)-linux-amd64.tar.gz -C bin/linux-amd64 $(NAME)
	tar -czf dist/$(APP_NAME)-linux-arm64.tar.gz -C bin/linux-arm64 $(NAME)

run: build
	./bin/$(NAME)

# Two terminals: `make dev` (UI with hot reload on :5173) and `go run ./cmd/$(NAME)` (API on :7878).
dev:
	npm --prefix web run dev

clean:
	rm -rf bin dist
	find web/dist -mindepth 1 ! -name .gitkeep -delete
