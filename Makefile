.PHONY: up down migrate sqlc seed test eval sim-demo
.DEFAULT_GOAL := test

up:
	docker compose up --build -d

down:
	docker compose down

migrate:
	@echo "migrate: not implemented yet (Phase 2)"

sqlc:
	sqlc generate

seed:
	@echo "seed: not implemented yet (Phase 11)"

test:
	go test -race ./...

eval:
	@echo "eval: not implemented yet (Phase 4)"

sim-demo:
	@echo "sim-demo: not implemented yet (Phase 11)"
