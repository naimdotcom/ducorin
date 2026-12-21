NAME := ducorin
APP_NAME := Ducorin
APP_BUNDLE := bin/$(APP_NAME).app

.PHONY: build app windows linux web run dev clean

# -s -w drops debug symbols and -trimpath drops local folder paths from the binary: about a third smaller.
build: web
	go build -trimpath -ldflags="-s -w" -o bin/$(NAME) ./cmd/$(NAME)

windows: web
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags="-s -w -H=windowsgui" -o bin/$(NAME).exe ./cmd/$(NAME)

linux: web
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o bin/$(NAME)-linux ./cmd/$(NAME)

# Vite empties dist/ on build; put .gitkeep back so `go build` works on a fresh clone.
web:
	npm --prefix web ci
	npm --prefix web run build
	touch web/dist/.gitkeep

# macOS menu bar app: no Dock icon (LSUIElement), double-click to start.
# Signed ad-hoc because macOS lets only a signed bundle ask to show notifications.
app: build
	rm -rf $(APP_BUNDLE)
	mkdir -p $(APP_BUNDLE)/Contents/MacOS $(APP_BUNDLE)/Contents/Resources
	cp packaging/macos/Info.plist $(APP_BUNDLE)/Contents/Info.plist
	cp packaging/macos/AppIcon.icns $(APP_BUNDLE)/Contents/Resources/AppIcon.icns
	cp bin/$(NAME) $(APP_BUNDLE)/Contents/MacOS/$(NAME)
	codesign --force --sign - $(APP_BUNDLE)

run: build
	./bin/$(NAME)

# Two terminals: `make dev` (UI with hot reload on :5173) and `go run ./cmd/$(NAME)` (API on :7878).
dev:
	npm --prefix web run dev

clean:
	rm -rf bin
	find web/dist -mindepth 1 ! -name .gitkeep -delete
