default: test lint

build:
	go build -o bin/hidden ./cmd/hidden

install:
	cd cmd/hidden && go install .

test:
	go test -race ./...

lint:
	golangci-lint run
	go mod tidy -v
