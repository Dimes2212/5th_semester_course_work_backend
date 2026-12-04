FROM golang:1.26.0-alpine AS build
WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/campuslost ./cmd/api

FROM migrate/migrate:v4.18.3 AS migrations
COPY migrations /migrations
COPY scripts/migrate.sh /campuslost-migrate.sh
ENTRYPOINT ["/bin/sh", "/campuslost-migrate.sh"]
CMD ["up"]

FROM alpine:3.23 AS runtime
RUN apk add --no-cache ca-certificates
COPY --from=build /out/campuslost /usr/local/bin/campuslost
USER 65534:65534
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/campuslost"]
