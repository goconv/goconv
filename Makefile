.PHONY: init build run test lint fmt tidy swag docker docker-tools docker-local docker-run up down logs clean

TOOLS_IMAGE ?= goconv-tools:latest
APP_IMAGE   ?= goconv:latest
BIN         ?= ./bin/server

init:
	go install github.com/google/wire/cmd/wire@latest
	go install github.com/swaggo/swag/cmd/swag@latest
	go install honnef.co/go/tools/cmd/staticcheck@latest

build:
	go build -ldflags="-s -w" -o $(BIN) ./cmd/server

run:
	go run ./cmd/server

test:
	go test -race -cover ./...

lint:
	go vet ./...
	staticcheck ./...

fmt:
	gofmt -s -w .

tidy:
	go mod tidy

swag:
	swag init -g cmd/server/main.go -o ./docs

docker:
	docker build --build-arg TOOLS_IMAGE=$(TOOLS_IMAGE) -t $(APP_IMAGE) .

docker-tools:
	docker build -f Dockerfile.tools -t $(TOOLS_IMAGE) .

docker-local: docker-tools docker

docker-run:
	docker run --rm -p 8000:8000 -e GOCONV_TOKEN=secret $(APP_IMAGE)

up: docker-local
	docker compose up -d

down:
	docker compose down

logs:
	docker compose logs -f --tail=200 goconv

clean:
	rm -rf ./bin ./coverage.out ./coverage.html ./storage/outputs/*
