ifneq (,$(wildcard ./.env))
    include .env
    export
endif

.PHONY : generate serve db-migrate db-check

build_dungeons:
	cd dungeons && npm run build

build_www:
	npm run build -w www

build_design_docs:
	npm run design:build

generate:
	go generate ./...

compose:
	docker compose -f infrastructure/docker-compose.yml --env-file=.env $(filter-out $@,$(MAKECMDGOALS))

serve:
	air -c .air.toml

# Write a migration for what changed in internal/models: make db-migrate name=add_bio
db-migrate:
	go run ./cmd/migrate diff $(name)

# Fail if a model changed with no migration.
db-check:
	go run ./cmd/migrate check
