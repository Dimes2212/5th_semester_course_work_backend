#!/bin/sh
set -eu

if [ "${APP_ENV:-}" = production ]; then
    case "${PGPASSWORD:-}" in
        campuslost|postgres|password|changeme|replace-*|local-development-*)
            echo 'Set a unique PostgreSQL password in .env.' >&2
            exit 1
            ;;
    esac
    if [ "${#PGPASSWORD}" -lt 20 ]; then
        echo 'POSTGRES_PASSWORD must have at least 20 characters in production.' >&2
        exit 1
    fi
fi

exec migrate -path=/migrations -database="${MIGRATION_DATABASE_URL:-postgres://postgres:5432?sslmode=disable}" "$@"
