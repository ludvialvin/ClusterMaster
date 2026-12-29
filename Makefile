SHELL := /bin/bash
BIN      := cluster-master
GO       := go
DEVWATCH := .devwatch/devwatch
ADDR     := :8080
STATE    := data/state.json

.PHONY: build run watch dev css css-watch test test-short cover cover-html vet fmt clean tidy

build: css
	$(GO) build -o $(BIN) .

run: build
	./$(BIN) -addr $(ADDR) -state $(STATE)

# Biner watcher dibangun sekali dan dipakai ulang; dibangun lebih dulu (bukan
# `go run`) supaya Ctrl+C benar-benar sampai ke devwatch sehingga server anaknya
# berhenti dengan rapi dan port tidak tertinggal.
$(DEVWATCH): $(wildcard tools/devwatch/*.go)
	@mkdir -p $(dir $(DEVWATCH))
	@$(GO) build -o $(DEVWATCH) ./tools/devwatch

# Hanya watcher Go/template. CSS di-build sekali di awal, lalu Tailwind tidak
# ikut berjalan — pakai `make dev` bila class Tailwind juga berubah.
watch: css $(DEVWATCH)
	@./$(DEVWATCH) -addr $(ADDR) -state $(STATE)

# Mode pengembangan lengkap: Tailwind watch untuk CSS + watcher Go/template.
# CSS di-build sekali di awal (bukan lewat `watch`) agar tidak ada dua proses
# yang menulis internal/ui/assets/app.css secara bersamaan.
dev: css $(DEVWATCH)
	@( cd web && npm run watch:css ) & \
	 CSS_PID=$$!; \
	 trap 'kill $$CSS_PID 2>/dev/null' EXIT INT TERM; \
	 echo "make dev: Tailwind watch berjalan (pid $$CSS_PID)"; \
	 ./$(DEVWATCH) -addr $(ADDR) -state $(STATE)

css:
	cd web && npm install --no-audit --no-fund && npm run build:css

css-watch:
	cd web && npm run watch:css

test:
	$(GO) test ./... -count=1

# Laporan cakupan tes ke stdout dan file coverage.out.
cover:
	$(GO) test ./... -count=1 -coverprofile=coverage.out -covermode=atomic
	$(GO) tool cover -func=coverage.out | tail -1

# Buka laporan coverage dalam bentuk HTML (butuh browser).
cover-html: cover
	$(GO) tool cover -html=coverage.out -o coverage.html
	echo "buka coverage.html di browser"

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
	rm -rf $(dir $(DEVWATCH))
