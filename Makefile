NAME := tether

.PHONY: build web run dev clean

build: web
	go build -o bin/$(NAME) ./cmd/$(NAME)

# Vite empties dist/ on build; put .gitkeep back so `go build` works on a fresh clone.
web:
	npm --prefix web ci
	npm --prefix web run build
	touch web/dist/.gitkeep

run: build
	./bin/$(NAME)

# Two terminals: `make dev` (UI with hot reload on :5173) and `go run ./cmd/$(NAME)` (API on :7878).
dev:
	npm --prefix web run dev

clean:
	rm -rf bin
	find web/dist -mindepth 1 ! -name .gitkeep -delete
