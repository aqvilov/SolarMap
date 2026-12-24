export PATH := $(PATH):/usr/local/go/bin
.PHONY: run test build
run:
	./run.sh
test:
	go vet -buildvcs=false ./...
	go test -buildvcs=false -cover ./...
	go test -buildvcs=false -race ./...
build:
	go build -buildvcs=false -o solarmap .
