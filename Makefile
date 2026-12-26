.PHONY: test test-coverage bench

test:
	go vet ./...
	go test -race ./...

test-coverage:
	# test with coverage and output to coverage.html and open it
	go test -coverprofile=coverage.out ./...
	go tool cover -html=coverage.out

bench:
	go test -run '^$$' -bench . -benchmem .
