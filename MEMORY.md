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
