.PHONY: test run seed

test:
	go test ./...

run:
	go run ./cmd/mirage-server -dev

seed:
	go run ./cmd/seed
