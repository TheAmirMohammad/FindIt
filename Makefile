.PHONY: data build test lint eval bench up down demo
data:  ; go run ./cmd/gencatalog -n 3000 -seed 42 -out data
build: ; go build ./...
test:  ; go test -race ./... && cd embedder && uv run pytest -q
lint:  ; go vet ./... && test -z "$$(gofmt -l .)" && cd embedder && uv run ruff check . && uv run ruff format --check . && uv run mypy findit_embed tests
eval:  ; go run ./cmd/eval
bench: ; go run ./cmd/loadtest -d 10s -c 16 && go test -bench . -run '^$$' ./internal/search
up:    ; docker compose up --build
down:  ; docker compose down --volumes
demo:  ; STORE=memory go run ./cmd/findit
