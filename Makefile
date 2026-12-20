.PHONY: build run test vet fmt clean

build:
	go build -o bin/remind ./cmd/remind

run: build
	./bin/remind

test:
	go test ./... -count=1

vet:
	go vet ./...

fmt:
	gofmt -w cmd internal

clean:
	rm -rf bin data/prayer.db data/prayer.db-wal data/prayer.db-shm
