GO ?= go

.PHONY: test check fuzz
test:
	$(GO) test ./...

check:
	$(GO) vet ./...
	$(GO) test -race ./...

fuzz:
	$(GO) test -run='^$$' -fuzz='^FuzzParse$$' -fuzztime=30s
	$(GO) test -run='^$$' -fuzz='^FuzzTypedProperties$$' -fuzztime=30s
