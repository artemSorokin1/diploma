.PHONY: build test coverage docker-build docker-up docker-down experiments experiments-extended report clean

build:
	go build -o bin/sdsync ./cmd/sdsync

test:
	go test ./... -count=1

coverage:
	go test ./... -coverprofile=artifacts/coverage.out -count=1
	go tool cover -func=artifacts/coverage.out | tail -1

docker-build:
	docker compose build

docker-up:
	docker compose up -d

docker-up-3:
	docker compose --profile 3node up -d

docker-up-5:
	docker compose --profile 5node up -d

docker-down:
	docker compose down -v --remove-orphans

experiments: docker-build
	./scripts/docker/run_experiments.sh

experiments-extended: docker-build
	./scripts/docker/run_extended.sh

report:
	./scripts/docker/generate_report.sh

clean:
	rm -rf artifacts/docker/* bin/sdsync
	docker compose down -v --remove-orphans 2>/dev/null || true
