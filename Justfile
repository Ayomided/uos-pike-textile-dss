@default:
    @just --list

@build:
    CGO_ENABLED=0 go build -trimpath -o bin/pike ./cmd/

@run log_type:
    PIKE_LOG={{ log_type }} go run ./cmd/ serve

@test:
    go test -race -count=1 ./...

@vet:
    go vet ./...

@fmt:
    gofmt -l -w .

@check-rules *dir: build
    bin/pike check-rules {{ dir }}

@ci: vet test check-rules

@deploy:
    docker compose up -d --build
