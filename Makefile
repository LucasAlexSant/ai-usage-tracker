.PHONY: help up down logs seed
.PHONY: test test-api test-frontend build-api-test

help:
	@echo "make up      - Compila os servicos e aguarda o ambiente ficar pronto"
	@echo "make seed    - Carrega os eventos de exemplo"
	@echo "make logs    - Acompanha os logs dos servicos"
	@echo "make down    - Encerra os servicos e descarta os dados locais"
	@echo "make test    - Roda test-api e test-frontend usando Docker"

up:
	docker compose up -d --build --wait

down:
	docker compose down

logs:
	docker compose logs --tail=100 -f

seed:
	bash scripts/seed.sh

test: test-api test-frontend

build-api-test:
	docker build --target build -t ai-usage-tracker-test-api api

test-api: build-api-test
	docker run --rm ai-usage-tracker-test-api go test ./...

test-frontend:
	docker build --target build -t ai-usage-tracker-test-frontend frontend
	docker run --rm ai-usage-tracker-test-frontend npm test -- --watch=false
