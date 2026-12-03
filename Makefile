.PHONY: build test race vet validate migrate

build:
	go build -mod=readonly -trimpath -o portfolio ./cmd/server
	go build -mod=readonly -trimpath -o portfolio-cli ./cmd/cli
	go build -mod=readonly -trimpath -o portfolio-archive ./cmd/archive

test:
	go test -mod=readonly ./...

race:
	go test -mod=readonly -race ./...

vet:
	go vet -mod=readonly ./...

validate:
	go run ./cmd/cli validate

migrate:
	go run ./cmd/cli migrate
