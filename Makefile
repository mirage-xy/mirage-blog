.PHONY: test run seed assets build

test:
	go test ./...

run:
	go run ./cmd/mirage-server -dev

seed:
	go run ./cmd/seed

assets:
	go run ./cmd/build-assets

build: assets
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/mirage-server ./cmd/mirage-server
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags="-s -w" -o dist/mirage-seed ./cmd/seed
