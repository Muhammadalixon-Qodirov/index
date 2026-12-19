# INDEX — ishlab chiqish buyruqlari.  `make help`

SHELL := /bin/bash
PG_BIN ?= $(shell pg_config --bindir 2>/dev/null || echo /usr/lib/postgresql/18/bin)
PG_PORT ?= 5433
PG_DATA := .pgdata
DB_URL ?= postgres://index@localhost:$(PG_PORT)/index?sslmode=disable
TEST_DB_URL ?= postgres://index@localhost:$(PG_PORT)/postgres?sslmode=disable
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)

export INDEX_DATABASE_URL ?= $(DB_URL)

PYTHON ?= python3
VENV := analytics/.venv

.PHONY: help db-init db-start db-stop db-reset build migrate seed compute demo quality siat-check siat-sync verify run test test-unit test-analytics analytics-setup analyze vet fmt web-setup web web-build test-web

help: ## buyruqlar ro'yxati
	@grep -E '^[a-z-]+:.*## ' $(MAKEFILE_LIST) | awk -F':.*## ' '{printf "  %-16s %s\n", $$1, $$2}'

db-init: ## lokal PostgreSQL klasterini yaratish (.pgdata, port $(PG_PORT))
	$(PG_BIN)/initdb -D $(PG_DATA) -U index --auth=trust -E UTF8 --locale=C.UTF-8
	$(MAKE) db-start
	$(PG_BIN)/createdb -h localhost -p $(PG_PORT) -U index index

db-start: ## lokal PostgreSQL ni ishga tushirish
	@mkdir -p var
	$(PG_BIN)/pg_ctl -D $(PG_DATA) -l var/pg.log -w \
		-o "-p $(PG_PORT) -k $(CURDIR)/var -c listen_addresses=localhost" start

db-stop: ## lokal PostgreSQL ni to'xtatish
	$(PG_BIN)/pg_ctl -D $(PG_DATA) -m fast stop

db-reset: ## lokal bazani qaytadan yaratish va to'ldirish
	$(PG_BIN)/dropdb -h localhost -p $(PG_PORT) -U index --if-exists --force index
	$(PG_BIN)/createdb -h localhost -p $(PG_PORT) -U index index
	$(MAKE) migrate seed

build: ## bin/indexd ni yig'ish
	go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/indexd ./core/cmd/indexd

migrate: build ## migratsiyalarni qo'llash
	./bin/indexd migrate

seed: build ## data/ paketini yuklash
	./bin/indexd seed -data data

compute: build ## hisob siklini bajarish (METHODOLOGY=1.1 — boshqa versiya)
	./bin/indexd compute -methodology "$(METHODOLOGY)"

demo: build ## namoyish foydalanuvchilari, hisob va rasmiy natija
	./bin/indexd demo

quality: build ## paneldagi qiymatlarni validatsiya qoidalari bo'yicha tekshirish
	./bin/indexd quality scan

siat-check: build ## SIAT to'plamlarini bazadagi qiymatlar bilan solishtirish
	./bin/indexd siat check

siat-sync: build ## operator tasdiqlagan SIAT to'plamlarini yuklash
	./bin/indexd siat sync

verify: build ## oraliq hisobotni bazasiz qayta hosil qilish
	./bin/indexd verify -data data

run: build ## API ni ishga tushirish (:8080)
	./bin/indexd serve -migrate

test: ## barcha testlar (integratsion testlar lokal bazada)
	INDEX_TEST_DATABASE_URL="$(TEST_DB_URL)" go test -race -count=1 ./...

test-unit: ## faqat bazasiz testlar
	go test -count=1 ./...

analytics-setup: ## tahlil moduli uchun Python muhiti
	$(PYTHON) -m venv $(VENV)
	$(VENV)/bin/pip install -q -e "analytics[dev]"

analyze: ## prognoz, anomaliya, klaster, sezgirlik, xavf zonalari va tumanlar tahlili
	cd analytics && .venv/bin/python -m index_analytics $(ARGS)

test-analytics: ## tahlil moduli testlari
	cd analytics && .venv/bin/ruff check . --exclude .venv && INDEX_TEST_DATABASE_URL="$(TEST_DB_URL)" .venv/bin/python -m pytest -q

vet: ## statik tahlil va format tekshiruvi
	go vet ./...
	@out="$$(gofmt -l core db)"; if [ -n "$$out" ]; then echo "$$out"; exit 1; fi

fmt: ## kodni formatlash
	gofmt -w core db

web-setup: ## sayt uchun paketlar
	cd web && npm ci

web: ## saytni ishlab chiqish rejimida ishga tushirish (:3000, API :8080 da bo'lishi kerak)
	cd web && npm run dev

web-build: ## saytni yig'ish
	cd web && npm run build

test-web: ## sayt testlari va tiplar tekshiruvi
	cd web && npx next typegen && npm run typecheck && npm test
