.PHONY: run test build
run:   ; go run ./cmd/api
test:  ; go test ./...
build: ; CGO_ENABLED=0 go build -o bin/busca-api ./cmd/api
