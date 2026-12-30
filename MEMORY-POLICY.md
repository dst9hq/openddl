# M8.5.5 aggregate memory review

Reviewed production revision `0264b6c` on Go 1.27.5, linux/amd64.
This is a proposed policy. The parser, public model and limits are unchanged.

## Decision

Keep the existing input and count checks. They bound the source and the
number of several kinds of objects. They do not justify a 256 MiB or even
a 512 MiB process budget for a single parse. Treat Combined as a regression
fixture. Its 242.01 MiB peak in the M8.5.4 run is not an admission threshold.

For workloads requiring a hard ceiling, the host should isolate parsing,
limit worker memory and concurrency, and handle termination as a resource
failure. One active parse per worker is a starting point. Include caller
buffers, previously retained documents, resolver construction and encoding
in the host's capacity plan. A worker limit can reject a permitted document.
No particular worker size is certified here.

Before changing acceptance, measure lower-allocation representations of
the same public slices. Keep the reference-heavy cases below as required
qualification cases. If a deployment must reject excess work predictably
inside the library, it needs an explicit admission policy and a declared
budget. Do not infer that budget from a single machine's RSS.

## Counterexample

The existing combined fixture spends most unused input bytes on newlines.
In Paths the same four budgets buy more retained objects. A reference
counts as one value. Each name in its path adds a string header in
Reference.Parts, even when every name refers to the same source spelling.
Containment depth limits the tree, not the number of steps represented
during reference parsing.

Paths uses a global root followed by 16 nested local children, one node
with 262,144 implicit properties, 262,125 empty boolean primitives and one
ref[1] structure. Its 1,048,576 one-element subarrays contain 638,972
paths of length 17 and 409,604 of length 9. This gives 262,144 structures
and 14,548,960 path parts within 32 MiB. A separate resolver pass verified
every path. No resolver costs are included in the parse measurements.

Fresh processes used the existing memory harness, with a 90 second child
timeout and 3 GiB virtual address ceiling. Numbers are MiB, rounded.
The control for Paths peaked at 37.91 MiB. Peak is absolute process RSS.
This rerun of Combined illustrates the variability of the high-water mark.

| Workload | Input | Cumulative | Live after GC | Peak RSS |
|---|---:|---:|---:|---:|
| Combined | 32.00 | 338.18 | 116.27 | 213.28 |
| Boolean values | 2.00 | 166.44 | 35.10 | 101.73 |
| Implicit properties | 1.25 | 104.08 | 22.19 | 74.91 |
| One-element boolean subarrays | 4.00 | 241.56 | 77.37 | 192.28 |
| Flat 9-part references | 19.00 | 703.44 | 332.10 | 465.60 |
| Flat 17-part references | 32.00 | 1,139.97 | 555.15 | 801.67 |
| Paths, byte slice | 32.00 | 1,263.30 | 612.55 | 865.16 |
| Paths, reader | 32.00 | 1,336.98 | 612.55 | 850.54 |
| Paths with final closing brace corrupted | 32.00 | 1,263.30 | 0.01 | 880.94 |
| Single unresolved reference | 32.00 | 1,573.19 | 340.46 | 983.20 |

Except for the Reader row, all measurements use the byte-slice API.
The last row is syntactically accepted and unresolved. It repeats a minimal
local name after a global name in one reference. It illustrates parse cost
before resolution. The fully resolvable Paths row alone rules out a 512 MiB
retained-heap guarantee. None of these observations is an upper bound.

## Slice growth

A separate append trace started with nil slices and recorded every new
capacity on this toolchain. Multiplying by slot width gives the following
backing storage estimates in MiB. The sum includes the final backing array.
It excludes allocator rounding beyond visible capacity, headers, payloads,
and GC overhead. It is neither peak RSS nor simultaneous live storage.

| Slice | Populated | Final capacity | Sum of capacities | Superseded storage |
|---|---:|---:|---:|---:|
| 1,048,576 Value slots | 32.00 | 33.09 | 164.43 | 131.34 |
| 262,144 Property slots | 20.00 | 20.93 | 102.82 | 81.89 |
| 1,048,576 Array slots | 40.00 | 41.36 | 205.55 | 164.19 |
| Paths string headers | 222.00 | 412.00 | 808.00 | 396.00 |

Value and Property growth together explain about 213 MiB of allocation
churn in Combined. Their final unused capacity is only about 2 MiB.
Copying them to exact length at return would add a large allocation while
recovering little. Paths is different. Nine and seventeen names grow to
capacities of sixteen and thirty-two. Exact sizing here could recover
about 190 MiB of retained storage on this fixture. It would still leave
the cost of the used headers, subarrays, values, source and other nodes.

## Proposed engineering gates

1. Measure exact sizing of reference paths first. Count only verified
   path components, respect token boundaries and preserve failure positions.
   Measure speculative property parsing separately. Do not reject unresolved
   paths solely because they exceed containment depth.
2. Evaluate bounded chunks followed by one flattening copy for large flat
   values, properties and subarray descriptors. Compare against ordinary
   append on small and large inputs. Account for both chunks and the final
   slice during flattening. Never reserve memory from a declared array width
   alone. Adopt only with measured peak, allocation and throughput results.
3. Recheck both APIs, successful and late-failing inputs, source ownership,
   exact diagnostics, differential expectations and the 10% throughput gate.
   Keep RSS observational. Use deterministic counts and stable allocation
   measurements for regression tests. M8.5.2 throughput remains provisional.
4. If an aggregate admission rule is needed after those experiments, define
   deterministic units for source bytes, structures and primitive descriptors,
   values, properties, subarrays, reference parts, decoded data and names.
   Account for temporary growth and reader buffering separately. Check charges
   before allocation with overflow-safe arithmetic and an explicit resource
   diagnostic. Version and document any change to accepted inputs. Such a rule
   would bound charged work, while the host still controls total RSS.
