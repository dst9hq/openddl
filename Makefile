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
	OPENDDL_BUDGETS=1 $(GO) test -count=1 -v -run '^Test(Parse|Index)Budgets$$' .

BENCH ?= .
BENCHTIME ?= 200ms
COUNT ?= 5
MEMORY ?= small
PROFILE_DIR ?= $(CURDIR)/../M85-profiles
ifndef PROFILE_BENCH
PROFILE_BENCH := ^BenchmarkParse$$/^Newlines$$/^Bytes$$
endif

.PHONY: bench memory profile
bench:
	$(GO) test -run '^$$' -bench '$(value BENCH)' -benchmem -benchtime=$(BENCHTIME) -count=$(COUNT) .

memory:
	OPENDDL_MEMORY=$(MEMORY) $(GO) test -run '^TestMemoryMatrix$$' -count=1 -timeout=60m -v .

profile:
	mkdir -p "$(PROFILE_DIR)"
	$(GO) test -c -o "$(PROFILE_DIR)/openddl.test" .
	"$(PROFILE_DIR)/openddl.test" -test.run '^$$' -test.bench '$(value PROFILE_BENCH)' -test.benchtime=2s -test.cpuprofile "$(PROFILE_DIR)/cpu.pprof" -test.memprofile "$(PROFILE_DIR)/heap.pprof"

.PHONY: path-memory
path-memory:
	OPENDDL_PATH_MEMORY=1 $(GO) test -run '^TestPathMemory$$' -count=1 -timeout=12m -v .
	OPENDDL_PATH_MEMORY=1 $(GO) test -run '^TestResolvePaths$$' -count=1 -timeout=90s -v .
