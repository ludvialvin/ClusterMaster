SHELL := /bin/bash
BIN   := cluster-master
GO    := go

.PHONY: build run css css-watch test test-short vet fmt clean tidy

build: css
	$(GO) build -o $(BIN) .

run: build
	./$(BIN) -addr :8080 -state data/state.json

css:
	cd web && npm install --no-audit --no-fund && npm run build:css

css-watch:
	cd web && npm run watch:css

test:
	$(GO) test ./... -count=1

test-short:
	$(GO) test -short ./...

vet:
	$(GO) vet ./...

fmt:
	gofmt -w .

tidy:
	$(GO) mod tidy

clean:
	rm -f $(BIN)
