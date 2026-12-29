# OpenDDL verification, first differential run

Go baseline 5beb0920980881a427a574aa2bf377da1535c7fe.
The uploaded [reference](https://github.com/EricLengyel/OpenDDL) was clean at
83314f877141470c99b112f20cd4673979044bec. Tested on linux/amd64 with Go
1.24.6 and GCC 14.2.0. The reference is external and only used by the
differential target. Use a trusted checkout of the indicated revision.

    git -C /tmp/openddl-reference rev-parse HEAD
    make differential REFERENCE=/tmp/openddl-reference
    make budgets
    make check

The make target builds a temporary executable and runs one document per
line. It sets -msse4.1 on x86-64. Other platforms are unverified.
Ordinary go test runs the Go expectations alone. Both sets of expectations
are explicit, so a change to either side fails the differential target.
Rerun on the pinned revision before changing the expected output.

## Results

65,843 executions, 65,811 equal observations, 32 differences. The count
includes overlapping generated cases. All 65,536 raw half patterns passed.
80 signed integer checks across four widths and four bases matched.
All 162 float bit-pattern checks (three widths, three bases, six patterns
and three sign forms) matched. A minus toggles the sign bit, including on
negative zero. For signed integers, -0x80 fits int8 and 0xff does not.

| Cases | Input example | Go | C++ |
|---:|---|---|---|
| 16 | uint8{-1} | error | 255 |
| 12 | uint8{256} | error | 0 |
| 2 | half{1.00048828125} and its negative | 3c00 / bc00 | 3c01 / bc01 |
| 2 | base64{//8=} and Node(payload=//8=){} | bytes ff ff | error |

Keep the Go range checks and Base64 behavior under the
[OpenDDL 3.0 specification](https://openddl.org/openddl-spec.pdf),
Table 1 and sections 3.2 and 3.5. A slash is Base64 data.
The decimal example lies exactly halfway between 1 and 1 + 2^-10.
Ties-to-even is the Go library's rounding policy. Section 3.3 does
not specify a tie break. The table records observed differences, without
making them automatic conformance failures.

The probe compares acceptance and decoded values for single-root fixtures.
It flattens arrays, collapses errors to ERR and compares three typed Node
properties with fixture defaults. It does not compare error positions,
nested tree shape, state inheritance, reference resolution, or complete
derivative-format validation. No application schema is frozen here.

## Resource checks

ParseBytes accepted the exact limit and rejected one above it with the
expected diagnostic for depth, declared array width, structures, shorthand
properties, primitive values and input bytes. The width fixture uses an
empty body. The tests measure allocation traffic after input construction
using runtime.MemStats.TotalAlloc. The figures are approximate cumulative
MiB per parse, not peak resident memory or retained heap.

| Accepted input | MiB allocated |
|---|---:|
| 262,144 empty structures | 108.07 |
| 262,144 shorthand properties | 105.34 |
| 1,048,576 bool values | 168.44 |
| 1 MiB of newlines followed by Node{} | 41.76 |
| 2 MiB of newlines followed by Node{} | 101.87 |
| 4 MiB of newlines followed by Node{} | 199.78 |

The newline case warrants a follow-up. scanner.lineIndex appends an int
per newline and grows its backing array. Profile peak memory, evaluate a
sparser index and recheck byte offsets, line and column reporting before
freezing limits. The allocation figures are observations, not test thresholds.
Full schema checks, broader differential coverage and resource review remain
open. This patch changes no parser, encoder or public API behavior.
