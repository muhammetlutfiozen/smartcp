# Smart CP geliştirme ve dağıtım komutları.
BINARY_DIR := bin
VERSION    ?= 1.0.0
LDFLAGS    := -s -w -X main.version=$(VERSION)
GO         ?= go

.DEFAULT_GOAL := help

.PHONY: help
help: ## Bu yardımı göster
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) \
		| awk 'BEGIN {FS = ":.*?## "}; {printf "  \033[36m%-18s\033[0m %s\n", $$1, $$2}'

## ─── Geliştirme ──────────────────────────────────────────────────────────────

.PHONY: dev
dev: ## API sunucusunu çalıştır
	$(GO) run ./cmd/smartcpd

.PHONY: dev-web
dev-web: ## Arayüzü geliştirme modunda çalıştır
	cd web && npm run dev

.PHONY: setup
setup: ## Bağımlılıkları kur ve veritabanını hazırla
	$(GO) mod download
	cd web && npm install
	$(GO) run ./cmd/smartcp migrate
	$(GO) run ./cmd/smartcp seed

## ─── Derleme ─────────────────────────────────────────────────────────────────

.PHONY: build
build: build-web build-go ## Her şeyi derle

.PHONY: build-go
build-go: ## Go ikili dosyalarını derle
	@mkdir -p $(BINARY_DIR)
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY_DIR)/smartcpd ./cmd/smartcpd
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY_DIR)/smartcp ./cmd/smartcp
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BINARY_DIR)/smartcp-cron ./cmd/smartcp-cron
	@echo "✓ $(BINARY_DIR)/ altına derlendi"

.PHONY: build-web
build-web: ## Arayüzü derle
	cd web && npm run build

## ─── Kalite ──────────────────────────────────────────────────────────────────

.PHONY: test
test: ## Testleri çalıştır
	$(GO) test ./... -race -count=1

.PHONY: cover
cover: ## Test kapsamı raporu üret
	$(GO) test ./... -coverprofile=coverage.out -covermode=atomic
	$(GO) tool cover -func=coverage.out | tail -1

.PHONY: lint
lint: ## Statik analiz
	$(GO) vet ./...
	gofmt -l ./cmd ./internal
	cd web && npm run lint

.PHONY: fmt
fmt: ## Kodu biçimlendir
	gofmt -w ./cmd ./internal

## ─── Veritabanı ──────────────────────────────────────────────────────────────

.PHONY: migrate
migrate: ## Şemayı güncelle
	$(GO) run ./cmd/smartcp migrate

.PHONY: seed
seed: ## Başlangıç verilerini kur
	$(GO) run ./cmd/smartcp seed

.PHONY: demo
demo: ## Örnek katalog ekle
	$(GO) run ./cmd/smartcp demo

.PHONY: admin
admin: ## Yönetici hesabı oluştur
	$(GO) run ./cmd/smartcp admin:create

## ─── Otomasyon ───────────────────────────────────────────────────────────────

.PHONY: cron
cron: ## Tüm otomasyon görevlerini bir kez çalıştır
	$(GO) run ./cmd/smartcp-cron

.PHONY: modules
modules: ## Derlenmiş modülleri listele
	$(GO) run ./cmd/smartcp modules

## ─── WHMCS ───────────────────────────────────────────────────────────────────

.PHONY: whmcs-check
whmcs-check: ## Kaynak WHMCS veritabanını incele
	$(GO) run ./cmd/smartcp whmcs:check

.PHONY: whmcs-dry
whmcs-dry: ## Aktarımı deneme modunda çalıştır
	$(GO) run ./cmd/smartcp whmcs:import --dry-run

.PHONY: whmcs-import
whmcs-import: ## WHMCS verilerini aktar
	$(GO) run ./cmd/smartcp whmcs:import

## ─── Docker ──────────────────────────────────────────────────────────────────

.PHONY: docker
docker: ## Docker imajı derle
	docker build -t smartcp:$(VERSION) -t smartcp:latest .

.PHONY: up
up: ## Docker Compose ile ayağa kaldır
	docker compose up -d

.PHONY: down
down: ## Docker Compose yığınını durdur
	docker compose down
