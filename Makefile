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

REFERENCE ?= /tmp/openddl-reference
CODE = $(REFERENCE)/OpenDDL/Code
ORACLE_FLAGS ?= $(if $(filter x86_64 amd64,$(shell uname -m)),-msse4.1)

.PHONY: differential
differential:
	@set -eu; dir=$$(mktemp -d); trap 'rm -rf "$$dir"' EXIT; \
	$(CXX) -std=c++17 -O2 -Wno-multichar $(ORACLE_FLAGS) -I"$(CODE)" testdata/oracle.cpp "$(CODE)"/*.cpp -o "$$dir/oracle"; \
	OPENDDL_ORACLE="$$dir/oracle" $(GO) test -count=1 -v -run '^TestDifferential$$' .

.PHONY: budgets
budgets:
	OPENDDL_BUDGETS=1 $(GO) test -count=1 -v -run '^TestParseBudgets$$' .
