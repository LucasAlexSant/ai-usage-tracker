.PHONY: help up down logs seed

help:
	@echo "make up      - Compila os servicos e aguarda o ambiente ficar pronto"
	@echo "make seed    - Carrega os eventos de exemplo"
	@echo "make logs    - Acompanha os logs dos servicos"
	@echo "make down    - Encerra os servicos e descarta os dados locais"

up:
	docker compose up -d --build --wait

down:
	docker compose down

logs:
	docker compose logs --tail=100 -f

seed:
	bash scripts/seed.sh
