# M8.5 memory baseline

Production revision `5cafba2122678e121c183ce4e05dd5820e1b1283`. Measurements
used Go 1.27.5, linux/amd64, Intel Core i7-6600U, four logical CPUs,
default GC settings and no race instrumentation. The module targets Go 1.24.
Compare revisions on the same machine and toolchain. These observations
are neither worst-case bounds nor new resource limits.

## Reproduction

```sh
go version
go test -v -run '^Test(ModelSizes|MemoryWorkloads|MemoryDiagnostics|MemoryPositions)$' .
make bench > bench.log
make bench BENCH='^BenchmarkParse$/^Mixed$/^Bytes$' COUNT=5 BENCHTIME=1s
make memory > small.log
make memory MEMORY=full > full.log
grep '^memory,' full.log > memory.csv
make profile
go tool pprof -top ../M85-profiles/cpu.pprof
go tool pprof -top -alloc_space ../M85-profiles/heap.pprof
make profile PROFILE_BENCH='^BenchmarkResolver$/^Empty$' PROFILE_DIR=../resolver
make budgets
make check
make differential REFERENCE=/tmp/openddl-reference
```

Use a separate profile directory per case to preserve results. The default
profile selects Newlines/Bytes. Each profile run writes a test binary and
sampled CPU and heap profiles outside the checkout. Heap profile allocation
sites include setup and repeated operations. Use the single-parse experiment
below for retained heap. The existing differential oracle requires the
external checkout pinned in [VERIFICATION.md](VERIFICATION.md).

### Timed runs

`make bench` runs five 200 ms samples per case using Go's benchmark loop.
Input generation and options are outside timing. Bytes and Reader use
ParseBytesWithOptions and ParseWithOptions respectively. Reader includes
constructing a fresh bytes.Reader. Inputs target 64 KiB rounded down to
whole tokens or the applicable count limit. MiB/s uses actual input length.
The Go benchmark output also reports decimal MB/s, ns/op, B/op and allocs/op.
Resolver measures building the public resolver from an already parsed
document. References exercises forward, multi-part reference values during
parsing. Parsing does not resolve each value.

### Single-parse runs

Each row runs in a fresh test process, serially, with a 90 second deadline.
On Linux the child lowers its soft RLIMIT_AS to at most 3 GiB before building
the input. This caps virtual address space including runtime reservations.
It does not reserve physical memory. Allow ample free RAM even with the cap.
The full tier requires 64-bit Linux. Elsewhere the small tier has a timeout
only and reports -1 for unsupported peak RSS. A failed child or timeout
fails the run. Keep the log and check the make exit status before extracting
rows. Run separately from profiling and race detection.

Small targets are 4, 16, 64, 256 KiB and 1 MiB. Full adds 4, 16 and 32 MiB.
Each generator stops at complete tokens and applicable limits. Once the
actual length falls more than 64 bytes short of target (more than any
repeated token), larger targets are skipped. An exact fit at a count limit
can therefore appear twice. Depth reaches 256 at the first target. Combined
runs once at 32 MiB with 262,144 structures, 262,144 properties, 1,048,576
booleans and trailing LF padding. Existing budget tests separately check
limit and limit-plus-one behavior.

There are three rows per case and target. Control builds the same source
and skips parsing. Bytes and Reader parse once and check the expected
outcome. The CSV fields after the memory tag, case, target bytes and API are:

| Field | Meaning |
|---|---|
| input | Actual source bytes |
| allocated | TotalAlloc delta from post-setup GC through parse return, bytes |
| live | HeapAlloc delta after another GC with the document or error kept alive, bytes |
| objects | Corresponding HeapObjects delta |
| stack | StackInuse delta at parse return, bytes, not a stack high-water mark |
| peak_KiB | Linux child ru_maxrss for the entire process, KiB |

The source and options remain alive across both collections. Live excludes
the original caller buffer but includes source storage retained by the
result. Runtime activity can produce small signed deltas, including negative
ones. Peak RSS includes startup, input generation, garbage collection and
runtime overhead. Control provides context. Subtracting high-water marks
cannot isolate the parser's peak. Repeated timing runs and single-run
process measurements answer different questions.

## Single-parse observations

The full run completed 188 case/target combinations in 564 children.
Largest measured Bytes input per workload, using the last row on ties.
Allocation, live heap and peak RSS are in MiB. Ratios use unrounded values.
A displayed zero can include a small nonzero retained result.

| Workload | Input bytes | Allocated | Live | Peak RSS | Allocated/input |
|---|---:|---:|---:|---:|---:|
| Whitespace | 33554432 | 64.00 | 0.00 | 102.29 | 2.0× |
| NewlinesOnly | 33554432 | 64.00 | 0.00 | 102.29 | 2.0× |
| Newlines | 33554432 | 1497.50 | 32.00 | 1098.42 | 46.8× |
| NewlineError | 33554432 | 1497.50 | 0.00 | 1098.54 | 46.8× |
| Comments | 33554430 | 533.21 | 32.00 | 464.42 | 16.7× |
| BlockComment | 33554432 | 64.00 | 32.00 | 102.35 | 2.0× |
| SmallLiteral | 33554432 | 64.00 | 32.00 | 102.04 | 2.0× |
| Mixed | 4106907 | 171.08 | 76.65 | 154.54 | 43.7× |
| Depth | 1536 | 0.10 | 0.03 | 6.54 | 67.3× |
| Wide | 1572864 | 108.06 | 31.76 | 97.29 | 72.0× |
| Empty | 1572864 | 108.06 | 31.76 | 90.04 | 72.0× |
| ShortLines | 1048576 | 117.13 | 31.26 | 97.79 | 117.1× |
| Globals | 3932160 | 139.22 | 34.01 | 123.67 | 37.1× |
| Locals | 3932160 | 139.22 | 34.01 | 124.17 | 37.1× |
| LocalScopes | 1179648 | 128.81 | 31.28 | 118.42 | 114.5× |
| Bool | 2097157 | 168.45 | 35.10 | 107.46 | 84.2× |
| Integer | 6291462 | 184.45 | 47.10 | 102.09 | 30.7× |
| Half | 14680069 | 674.46 | 49.10 | 158.81 | 48.2× |
| Subarrays | 4194312 | 245.56 | 77.37 | 193.92 | 61.4× |
| String | 33554432 | 287.79 | 64.00 | 249.04 | 9.0× |
| Adjacent | 33554432 | 307.90 | 36.12 | 223.17 | 9.6× |
| Base64 | 33554432 | 279.79 | 56.00 | 217.04 | 8.7× |
| Implicit | 1310727 | 105.34 | 22.19 | 75.04 | 84.3× |
| Untyped | 1835015 | 116.34 | 22.69 | 79.17 | 66.5× |
| Typed | 1835015 | 106.34 | 22.69 | 83.92 | 60.8× |
| Ambiguous | 1310743 | 105.34 | 0.01 | 76.03 | 84.3× |
| Malformed | 2097155 | 168.45 | 0.01 | 97.14 | 84.2× |
| References | 5242899 | 246.45 | 94.10 | 168.42 | 49.3× |
| Combined | 33554432 | 1582.94 | 116.27 | 859.67 | 49.5× |

### What the controls establish

* NewlinesOnly reaches EOF without a position request. Newlines replaces
  the final six bytes with `Node{}`. Allocations rose from 64 to 1,497.50 MiB.
  The latter's control peaked at 37.92 MiB. NewlineError ends in an invalid
  identifier and releases nearly everything after the error. Its peak was
  still about 1.07 GiB. Comments uses repeated three-byte line comments.
* BlockComment and SmallLiteral both retain about 32 MiB through a tiny
  result. A source substring can keep the backing string live. String also
  retains a decoded payload. Separate these costs from transient indexing.
* At 32 MiB, Reader allocated 137.67 MiB for whitespace, 1,571.17 MiB for
  Newlines and 1,656.62 MiB for Combined. Their respective peak RSS values
  were 175.92, 970.29 and 971.79 MiB. Collection timing can change the order
  of peaks even when cumulative allocations increase.
* Implicit uses flags without a value. Untyped and Typed use identical
  `p=true` text. Declaring Bool saved about 10 MiB across 262,144 properties
  with similar retained heap. Ambiguous ends with conflicting comment and
  Base64 boundaries. Malformed ends a boolean list with an invalid token.
* Empty represents root siblings, Wide puts siblings under one parent.
  Globals and Locals use unique names in one scope. LocalScopes uses one
  local child per parent. Subarrays uses groups of one boolean. Half parses
  decimal midpoints. Mixed repeats a group with properties, integers and
  a string. Adjacent joins quoted strings separated by multiline comments.

### Representation costs

On this host reflect.Type.Size reports 24 bytes for Position, 32 for Value,
80 for Property, 40 for Array, 112 for Structure, 80 for Primitive and 8
for a structure pointer. At the limits, boolean Value slots alone require
32 MiB, implicit Property slots 20 MiB and empty structures plus root
pointers 30 MiB. Including retained source and capacity, the measured live
costs were about 35 bytes per boolean, 89 bytes per implicit property and
127 bytes per empty structure. Allocation across the parse was about 168,
421 and 432 bytes per item respectively. Combined retains about 116 MiB.
These are workload observations. They cannot establish a safe aggregate
budget for all combinations of decoded payloads, arrays and names.

## Timing and profiles

Newlines/Bytes scaling in fresh processes. The node is included in the
input size here. The older budget test appends it to the target size.

| Input bytes | Allocated MiB | Live MiB | Peak RSS MiB | Allocated/input |
|---|---:|---:|---:|---:|
| 4096 | 0.13 | 0.00 | 6.42 | 33.5× |
| 16384 | 0.50 | 0.02 | 9.79 | 31.9× |
| 65536 | 2.52 | 0.06 | 10.67 | 40.3× |
| 262144 | 10.58 | 0.25 | 14.54 | 42.3× |
| 1048576 | 41.75 | 1.00 | 34.54 | 41.7× |
| 4194304 | 199.76 | 4.00 | 135.42 | 49.9× |
| 16777216 | 765.57 | 16.01 | 519.17 | 47.8× |
| 33554432 | 1497.50 | 32.00 | 1098.42 | 46.8× |

Medians of five benchmark samples per metric. The 64 KiB Mixed case is
the primary representative workload. Compare individual cases on both
APIs and rerun noisy comparisons before applying the 10% regression target.

| Benchmark | ns/op | MiB/s | B/op | allocs/op |
|---|---:|---:|---:|---:|
| Parse/Newlines/Bytes | 892653 | 70.02 | 2644130 | 42 |
| Parse/Newlines/Reader | 1271658 | 49.15 | 2782318 | 60 |
| Parse/Comments/Bytes | 1688732 | 37.01 | 1013905 | 38 |
| Parse/Comments/Reader | 2024031 | 30.88 | 1152089 | 56 |
| Parse/Empty/Bytes | 9630399 | 6.489 | 3964202 | 22113 |
| Parse/Empty/Reader | 10236343 | 6.105 | 4102409 | 22131 |
| Parse/Bool/Bytes | 10546973 | 5.926 | 5535334 | 42 |
| Parse/Bool/Reader | 11867916 | 5.266 | 5673520 | 60 |
| Parse/Integer/Bytes | 8833247 | 7.075 | 1690840 | 10959 |
| Parse/Integer/Reader | 9536726 | 6.553 | 1829127 | 10978 |
| Parse/Half/Bytes | 40114303 | 1.558 | 2983043 | 74917 |
| Parse/Half/Reader | 33352833 | 1.874 | 3121162 | 74934 |
| Parse/String/Bytes | 1057136 | 59.12 | 483097 | 43 |
| Parse/String/Reader | 1045638 | 59.77 | 621281 | 61 |
| Parse/Base64/Bytes | 580214 | 107.7 | 466721 | 43 |
| Parse/Base64/Reader | 615416 | 101.6 | 604906 | 61 |
| Parse/Implicit/Bytes | 5531731 | 11.3 | 4850210 | 37 |
| Parse/Implicit/Reader | 5940099 | 10.52 | 4988397 | 55 |
| Parse/Typed/Bytes | 4915675 | 12.71 | 3711522 | 36 |
| Parse/Typed/Reader | 5762037 | 10.85 | 3849702 | 54 |
| Parse/Untyped/Bytes | 7191302 | 8.691 | 4085971 | 28119 |
| Parse/Untyped/Reader | 6428508 | 9.722 | 4224147 | 28137 |
| Parse/References/Bytes | 3820545 | 16.36 | 3014281 | 39355 |
| Parse/References/Reader | 6982292 | 8.951 | 3152471 | 39373 |
| Parse/Mixed/Bytes | 9352908 | 6.681 | 2806996 | 30846 |
| Parse/Mixed/Reader | 8549006 | 7.309 | 2945197 | 30865 |
| Resolver/Empty | 9819098 | – | 2299414 | 11168 |

### Profile evidence

In separate two-second Bytes runs, lineIndex accounted for 94.97% of
sampled allocation space on Newlines and 47.66% of cumulative CPU samples.
On Bool, list accounted for 97.05% of allocation space. On Empty, the
index traversal accounted for 58.74% and structure parsing for 29.64%.
These shares apply to the profiled input sizes. They support measuring
position tracking, list growth and reference indexing independently.

The timings come from a shared host. Some Reader medians were faster
despite higher allocation. Repeat matched runs under stable load before
interpreting small timing changes. No optimization or limit change is
included in this baseline.

## M8.5.2 — Lazy byte positions

The scanner keeps the last checked offset, the number of LF bytes seen
and the start of the current line. Each requested position counts LF in
the unchecked span. A backwards request resets the checkpoint. On a
forward pass the spans are disjoint. Auxiliary position storage is O(1).
Offsets remain zero-based, lines and byte columns one-based. CR alone
does not start a new line.

Property candidates skip discarded diagnostic construction. They share
one cached interval from a possible line comment to the next LF or EOF.
This avoids repeatedly searching a long line of slash-prefixed Base64
properties. Each candidate has its own byte offset. Only the selected
boundary advances the real scanner. The cache contains no source bytes.

An eager prototype updated line state during whitespace, comments and
Base64 scanning and restored state on string lookahead. Both prototypes
passed the original diagnostic fixtures. The lazy approach keeps the
literal and rewind paths unchanged and needs fewer synchronization points.

### Paired rerun

The M8 verification tree was reconstructed from 5beb092 plus the M8
verification diff, then the supplied 0001 benchmark patch was applied.
Both binaries used Go 1.24.6, linux/amd64, AMD EPYC 9V74. Compare within
this table. Earlier measurements on the i7 used another Go release.
Values are MiB from one isolated Bytes process per cell pair at the
32 MiB target, with the same TestMemoryChild generator and Linux wait4
peak RSS. Comments is two bytes short of the target.

| Workload | Alloc before | Alloc after | RSS before | RSS after |
|---|---:|---:|---:|---:|
| Newlines | 1497.50 | 64.00 | 1097.85 | 101.60 |
| NewlineError | 1497.50 | 64.00 | 1097.85 | 101.73 |
| Combined | 1582.95 | 436.33 | 857.98 | 257.85 |
| Comments | 533.21 | 64.00 | 433.73 | 101.35 |
| Whitespace | 64.00 | 64.01 | 101.10 | 101.10 |

Live heap for Newlines stayed at 32 MiB. The node type retains a slice
of the immutable source. Combined retained 116.29 MiB in both runs.
Reader allocated about 255.79 MiB on Newlines after the change. Its
input buffering remains a separate cost. On the 64 KiB Newlines/Bytes
profile, lineIndex accounted for 94.79% of baseline allocation space.
After removal, ParseBytesWithOptions accounted for 99.12% directly.

### Timing and verification

The initial five 250 ms samples per case were noisy. Untyped throughput
fell about 20% in that run. Seven alternating fixed-iteration runs on
one pinned CPU with GOMAXPROCS=1 produced the following medians for
64 KiB Bytes workloads. Shared host load varied. Confirm the 10%
throughput gate on a quiet target host before declaring it closed.

| Case | Iterations per run | Before ns/op | After ns/op |
|---|---:|---:|---:|
| Mixed | 60 | 7887552 | 6278826 |
| Untyped | 70 | 6921290 | 6887864 |
| Whitespace | 1600 | 151863 | 140009 |
| Newlines | 500 | 615396 | 114542 |

Run the earlier reproduction commands on each revision. For example,
use BENCH='^BenchmarkParse$/^Mixed$/^Bytes$' BENCHTIME=60x COUNT=1
with make bench and alternate the binaries. TestLinePositionStorage
checks zero allocations for whitespace scanning and position lookup
on a prebuilt 1 MiB LF string. TestPositionCursor exercises byte offsets,
repeated queries and backwards movement. TestLinePositionAfterTrials
covers speculative properties, comments, literal lookahead, radix
rewinds, and the location of a trailing error.

A separate deterministic comparison used 15,000 mutated documents with
both default and typed options. All 30,000 serialized observations agreed
with the pre-change parser, including returned diagnostics and positions.
No API, document layout or resource ceiling changed.

## M8.5.3 — Source validation and ownership

Compared with `e610d22` on Go 1.27.5 linux/amd64, checking for raw NUL
with bytes.IndexByte removes one full conversion. Compiler output shows
one remaining runtime.slicebytetostring call in ParseBytesWithOptions.
The Newlines/Bytes allocation profile places the large allocation on the
scanner's immutable source copy. TestParseBytesSourceOwnership clears
the caller buffer after parsing and compares the entire document with
an independent parse. TestParseBytesSourceValidation checks the diagnostic
for raw NUL and malformed UTF-8, including inside comments.

Fresh TestMemoryChild processes measured the following 32 MiB inputs.
All figures are MiB. Peak RSS is an absolute single-run observation.

| Workload | Allocated before | Allocated after | Live after | Peak before | Peak after |
|---|---:|---:|---:|---:|---:|
| Newlines/Bytes | 64.00 | 32.00 | 32.00 | 102.13 | 70.22 |
| Newlines/Reader | 137.67 | 105.67 | 32.01 | 176.13 | 144.13 |
| Combined/Bytes | 436.31 | 404.31 | 116.27 | 227.38 | 229.10 |

For Newlines/Bytes at 1, 4, 16 and 32 MiB, allocation equaled input
length plus 1,016 bytes in each run. This is a measured result for these
aligned sizes and one trailing node. Other lengths may incur allocator
rounding. Document substrings still retain the source. Combined retained
the same heap and its peak varied despite lower cumulative allocation.
Reader still pays for buffering. Slice growth and indexing are unchanged.

Seven alternating runs per revision used the M8.5.2 fixed iteration counts
with GOMAXPROCS=1 on CPU 2. Median ns/op for the 64 KiB Bytes cases follow.

| Workload | Before | After | Throughput change |
|---|---:|---:|---:|
| Mixed | 5000211 | 5007856 | −0.2% |
| Untyped | 4269516 | 4563666 | −6.4% |
| Whitespace | 132676 | 120112 | +10.5% |
| Newlines | 140548 | 127239 | +10.5% |

These samples were within the provisional 10% regression allowance for
this patch. The separate M8.5.2 quiet-host qualification remains open.

## M8.5.4 — Reference index

The parser constructs fresh nodes and checks MaxStructures and MaxDepth
as it reads. Its final traversal now checks names without building a
parent map. Duplicate checks still happen after the syntax pass, in
depth-first order. An unnamed tree requires no symbol tables.

Marshal and Resolver accept caller-built trees. Both retain nil, repeated
node, cycle, depth, count and duplicate-name checks. Presence in the
parent map establishes membership even when the parent is nil at the
root. Only Resolver retains sibling tables, and only scopes containing
a local name get one. Globals still have document-wide scope. Building
a resolver after parsing performs a separate traversal as before.

### Measurements

Compared the M8.5.3 source after applying the supplied 0003 patch with
this revision. Go 1.24.6, linux/amd64, AMD EPYC 9V74. Each entry below
is the median of three fresh TestMemoryChild processes using Bytes,
GOMAXPROCS=2 and the existing Linux address space guard. The target
size was 4 MiB except for Combined and Newlines at 32 MiB. Actual sizes
vary with generator limits. All values are MiB. Live heap rounded to
the same values on both revisions.

| Workload | Input | Alloc before | Alloc after | Live | Peak RSS before | Peak RSS after |
|---|---:|---:|---:|---:|---:|---:|
| Empty | 1.50 | 106.56 | 40.44 | 31.76 | 92.50 | 42.76 |
| Wide | 1.50 | 106.56 | 40.44 | 31.76 | 98.12 | 42.76 |
| Globals | 3.75 | 135.47 | 69.35 | 34.01 | 118.37 | 68.76 |
| Locals | 3.75 | 135.47 | 69.35 | 34.01 | 121.12 | 69.45 |
| LocalScopes | 1.125 | 127.68 | 67.56 | 31.27 | 127.25 | 72.38 |
| Mixed | 3.92 | 164.09 | 97.96 | 76.65 | 162.37 | 100.45 |
| Combined | 32.00 | 404.31 | 338.18 | 116.27 | 245.12 | 242.01 |
| Newlines | 32.00 | 32.00 | 32.00 | 32.00 | 69.12 | 69.26 |

Empty has 262,144 roots. The index traversal accounted for 60.37% of
sampled baseline allocation space on the 64 KiB Empty/Bytes benchmark.
After the change the profile attributed 76.49% directly to structure
creation. Combined still exercises value and property slice growth.
Its allocation reduction did not translate to a similar drop in peak
RSS. The measurements give no general upper bound on process memory.

### Resolver construction

Median of five alternating 20-iteration runs on the existing 64 KiB
fixtures with GOMAXPROCS=1. Setup parses the fixture outside the timer.
These measurements cover index construction only.

| Workload | B/op before | B/op after | allocs/op before | allocs/op after |
|---|---:|---:|---:|---:|
| Empty | 2299408 | 591704 | 11169 | 83 |
| Globals | 1534824 | 732816 | 4564 | 98 |
| Locals | 1534824 | 733008 | 4564 | 100 |
| LocalScopes | 5183964 | 3350377 | 22222 | 14759 |
| References | 1272 | 928 | 15 | 10 |

Use make bench BENCH='^BenchmarkResolver$' BENCHTIME=20x COUNT=5 to
sample resolver construction. Use make budgets for parsed and manually
extended tree counts. Run go test ./... for sparse scopes, root-level
membership, foreign sources, duplicate names, cycles, shared children
and depth boundaries. An independent seeded comparison on 5,000 trees
produced identical resolver construction and marshaling observations
plus 405,000 identical lookup results and errors across the two builds.
Shared-host timing samples are provisional. The earlier M8.5.2
quiet-host throughput check remains open.

## M8.5.5a — Exact reference paths

The scanner validates the first name and each following local name with
the existing name scanner. It counts only names in the current path.
Once validation succeeds it allocates one slice of the exact length
and locates the remaining boundaries in the validated span. The first
and last names need no second scan. The path scan is linear and uses
constant auxiliary space outside the returned slice. Null retains nil
Parts. Each non-null reference owns its own string headers and continues
to use the immutable document source for the names.

Property matching uses only success and the candidate endpoint. It now
skips path materialization on that speculative scanner. Property.Decode
still creates the complete reference on demand. Name resolution remains
separate from syntax. The new path-memory target includes a single
unresolved reference near the input limit.

### Reproduction

    go test -run 'TestExactReferenceParts|TestReferenceDiagnostics' .
    make bench BENCH='^BenchmarkReferencePaths$' COUNT=5 BENCHTIME=100ms
    GOMAXPROCS=2 make path-memory

The last target runs large fixtures on 64-bit Linux in isolated processes
with the existing 3 GiB address space guard. Provide sufficient free RAM.
It does not change the ordinary memory matrix. The measurement children
run separately from the resolver check. That check verifies the identity
of each target and exact path capacity across 409,604 nine-part paths
and 638,972 seventeen-part paths (14,548,960 components). It also checks
the structure and property totals against the current limits.

### Observations

The baseline used the reconstructed M8.5.4 tree and the supplied policy
fixtures. The measurements here use Go 1.24.6 linux/amd64 on AMD EPYC
9V74. Compare within this run, separately from the original Go 1.27.5
data. Values are medians of three isolated Bytes runs per revision in
MiB. Flat9 reaches MaxValues at about 19 MiB. The other inputs are at or
within one byte of 32 MiB. Late is Paths with a malformed final delimiter.

| Workload | Alloc before | Alloc after | Live before | Live after | Peak RSS before | Peak RSS after |
|---|---:|---:|---:|---:|---:|---:|
| Flat9 | 703.44 | 351.44 | 332.09 | 220.10 | 509.30 | 298.59 |
| Flat17 | 1139.97 | 481.69 | 555.14 | 350.34 | 893.31 | 478.95 |
| Paths | 1263.30 | 687.06 | 612.54 | 432.30 | 972.78 | 592.99 |
| Late | 1263.30 | 687.05 | <0.01 | <0.01 | 988.22 | 580.53 |
| Single | 1573.18 | 288.00 | 340.45 | 288.00 | 1029.52 | 325.78 |

At nine parts the isolated scanner benchmark fell from 496 B and five
allocations to 144 B and one. At seventeen it fell from 1008 B and six
allocations to 288 B and one. Validating the same candidates in a trial
used zero allocations. These are path-only costs. The allocator rounded
17 times 16 bytes to 288 bytes even with capacity 17. Across 638,972 such
paths this accounts for about 9.75 MiB. The combined live reduction was
about 180.25 MiB including allocator rounding.

The separate 30,000-case compatibility experiment compared primitive
references, generic properties and typed properties, including malformed
paths, decoded values, diagnostics, byte positions, encoding and lookup
results. Both builds produced identical observations. Timing remains
subject to shared host load. The combined workload still exceeded 512 MiB
peak RSS, as did its malformed variant. No aggregate ceiling, public type
change or new grammar restriction is introduced by this patch.

## M8.5.5b — Bounded growth for values, properties and arrays

Base 56a9a74, Go 1.27.5 linux/amd64, Intel Core i7-6600U. Compared parser
variants on the same host. Use these paired baselines when assessing this
patch. Earlier Go 1.24.6 RSS results came from a different environment.

### Selection

The initial screen measured cumulative allocation in MiB in one isolated
byte-slice parse per cell. The normal list, property and array limits apply.
The sum of obsolete backing arrays in three separate maximum-size cases
does not predict the savings on any one document.

| Case | append | Two passes | Doubling | Segments of 1,024 |
|---|---:|---:|---:|---:|
| Bool | 166.44 | 34.01 | 71.90 | 66.15 |
| Implicit | 104.08 | 21.26 | 45.25 | 41.37 |
| Subarrays | 241.56 | 76.01 | 123.99 | 116.11 |
| Combined | 338.18 | 122.94 | 184.82 | 175.18 |
| Paths | 687.06 | 700.44 | 510.66 | 498.90 |
| Late | 687.05 | 372.69 | 510.65 | 458.90 |

The two-pass prototype used a private scanner and budget to validate and
count, then reserved exact lengths. Repeating literal decoding increased
allocation on Paths. In five rotating 12-iteration runs at 64 KiB it lost
26% throughput on Mixed and 41% on Integer. These results apply to the
full validating pass. A separate token counter would have to handle
quoted delimiters, comments, Base64 and speculative property boundaries.

Doubling full slices from 256 elements up to the applicable limit avoided
a final copy but left size-dependent spare capacity and allocated more
than segments on every maximum-size case. Segments of 256 reduced the
cost for medium lists but allocated 181.62 MiB on Combined and 502.87 MiB
on Paths and required more backing arrays.

The selected implementation keeps ordinary append until a full backing
array holds at least 1,024 elements. The first capacity depends on the
Go runtime and element size. Each subsequent segment has 1,024 slots.
A completed segmented list is flattened once to its exact length. Segments
and the final allocation coexist during that copy. A failed list can skip
the copy. No reservation depends on a declared subarray width. The parser
still checks logical lengths across all segments.

There is a transition cost. In a single allocation probe at 1,281 implicit
properties, append used 305,680 bytes and this approach used 371,240.
At 4,097 properties the figures were 1,459,344 and 853,304. Workloads with
many lists just over the transition can allocate more. This threshold
prioritizes the largest inputs and leaves short lists on ordinary append.

### Confirmation

Medians of three isolated processes per revision and case, in MiB.
Input generation and post-GC retention follow the single-parse protocol
above. RSS includes the caller's buffer. Late corrupts the last array
delimiter in Paths. Its live heap was below 0.01 MiB on both revisions.

| Case | Alloc before | Alloc after | Live before | Live after | Peak before | Peak after |
|---|---:|---:|---:|---:|---:|---:|
| Bool | 166.44 | 66.15 | 35.10 | 34.01 | 101.22 | 74.18 |
| Implicit | 104.08 | 41.37 | 22.19 | 21.26 | 75.77 | 48.55 |
| Subarrays | 241.56 | 116.11 | 77.37 | 76.01 | 192.20 | 128.43 |
| Combined | 338.18 | 175.18 | 116.27 | 114.26 | 213.20 | 195.18 |
| Paths | 687.06 | 498.90 | 432.30 | 430.01 | 575.46 | 533.27 |
| Late | 687.05 | 458.90 | <0.01 | <0.01 | 570.55 | 493.18 |

The main saving is cumulative allocation. Paths still exceeded 512 MiB
peak RSS. The results cannot justify a process memory guarantee.

Median ns/op for seven alternating 30-iteration samples per revision,
64 KiB Bytes cases, GOMAXPROCS=1 pinned to CPU 2. Timing is provisional
on this shared host. This comparison does not close M8.5.2 qualification.

| Case | Before | After | Throughput change |
|---|---:|---:|---:|
| Mixed | 3668816 | 3597512 | +2.0% |
| Bool | 4594119 | 2708565 | +69.6% |
| Integer | 5209489 | 5230935 | −0.4% |
| Implicit | 2721361 | 1379846 | +97.2% |
| Subarrays | 3728809 | 2798762 | +33.2% |
| Untyped | 4053475 | 3437130 | +17.9% |
| References | 2619507 | 2782153 | −5.8% |

Use make memory MEMORY=full and make path-memory for the large cases.
For timing, alternate test binaries built from each revision, for example
with make bench BENCH='^BenchmarkParse$/^Mixed$/^Bytes$' BENCHTIME=30x
COUNT=1 under the affinity and processor settings above.
