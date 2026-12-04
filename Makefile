MIGRATION_DATABASE_URL ?=
BACKUP_DIR ?= backups
BACKUP_FILE ?=

.PHONY: db-up db-down db-logs db-shell db-tables db-backup db-restore migrate-up migrate-down test fmt vet

db-up:
	docker compose -f compose.yaml -f compose.local.yaml up -d --wait postgres

db-down:
	docker compose down

db-logs:
	docker compose logs -f postgres

db-shell:
	docker compose exec postgres sh -c 'exec psql -U "$${POSTGRES_USER}" -d "$${POSTGRES_DB}"'

db-tables:
	docker compose exec -T postgres sh -c 'exec psql -U "$${POSTGRES_USER}" -d "$${POSTGRES_DB}" -c "$$1"' sh '\dt'

db-backup:
	mkdir -p "$(BACKUP_DIR)"
	@umask 077; docker compose exec -T postgres sh -c 'exec pg_dump -U "$${POSTGRES_USER}" -d "$${POSTGRES_DB}" --format=custom --no-owner --no-acl' > "$(BACKUP_DIR)/campuslost_$$(date +%Y%m%d_%H%M%S).dump"

db-restore:
	@test -n "$(BACKUP_FILE)" || (echo "BACKUP_FILE is required" && exit 1)
	@test -f "$(BACKUP_FILE)" || (echo "backup file not found: $(BACKUP_FILE)" && exit 1)
	@test "$(CONFIRM_RESTORE)" = yes || (echo "Stop the backend and pass CONFIRM_RESTORE=yes to restore into the current database" && exit 1)
	docker compose exec -T postgres sh -c 'exec pg_restore -U "$${POSTGRES_USER}" -d "$${POSTGRES_DB}" --single-transaction --exit-on-error --no-owner --no-acl --clean --if-exists' < "$(BACKUP_FILE)"

migrate-up:
	docker compose -f compose.yaml -f compose.local.yaml run --rm --build -e MIGRATION_DATABASE_URL="$(MIGRATION_DATABASE_URL)" migrate up

migrate-down:
	docker compose -f compose.yaml -f compose.local.yaml run --rm --build -e MIGRATION_DATABASE_URL="$(MIGRATION_DATABASE_URL)" migrate down 1

test:
	go test ./...

fmt:
	gofmt -w $$(rg --files cmd internal -g '*.go')

vet:
	go vet ./...
