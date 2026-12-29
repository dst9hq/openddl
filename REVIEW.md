# Peer-review disposition

## Findings

| Finding | Disposition |
|---|---|
| P1 — binary16 big.Rat resource amplification | Addressed. Removed unbounded rational construction; decimal normalization uses fixed-size storage, saturating exponent and sticky bit, with exact comparison to bounded midpoint decimals. |
| P2 — string escape mismatch | Not reproduced. Section 3.4 distinguishes directly written characters from Unicode escapes; escaped U+FFFE/U+FFFF are valid scalar values. U+FFFD is not in the malformed test list. Invalid final UTF-8 is rejected. Added positive and negative round-trip regressions. |
| P3 — property comment/Base64 ambiguity | Addressed at lexical/type level. Parse options supply property kinds; generic parsing rejects conflicting successful delimiter positions, preserves raw spelling if interpretations share a boundary, and normalizes unambiguous comments. Encoder does not indiscriminately append newlines for quoted slash sequences. |
| P4 — Base64 comments | Proposed blanket comment skipping rejected: sections 3.5 and 9 forbid comments within a Base64 value. Slash is data in this context. Comments outside subarray value bodies remain supported. |
| P5 — binary16 rounding / decimal underflow | Exact binary16 rounding now has no float64 intermediate input. Float32/64 decimal conversion uses Go's strconv, which does not report a range error for underflow to zero; report's claimed underflow failures were not reproduced. Added signed-zero regressions. |
| P6 — missing source for local reference | Fixed. Nil source permitted for global/null references only. |
| P7 — empty Base64 | The formal production permits zero characters. Retain empty values in explicitly sized arrays and comma-separated lists, and interpret a flat empty body as no values. Reject serialization of the indistinguishable single empty flat value. A typed non-Base64 property cannot use an empty operand. |
| P8 — resource limits | Addressed with explicit width, total value, property, structure, and output budgets. Enforce subarray width while parsing. Keep independent input and nesting caps. |

## Remaining gates

- Signed integer and floating-point radix semantics need a run against the
  reference implementation. We have not changed the existing interpretation.
- Optional Base64 padding and unused low-bit handling are specified in section
  3.5. Tests establish padded/unpadded equivalence; empty flat bodies remain
  ambiguous without application context.
- Unresolved references remain a separate resolver operation, not a syntax
  failure. Schema-specific defaults, required properties, extension handling,
  and reference validation need wider conformance testing.
- Property type declarations are optional, not complete schema validation.
  Ambiguous generic delimiter boundaries are rejected deliberately. Full
  source-preserving reserialization is not a goal.
- Limits are fixed initial defensive policies, not guarantees of constant
  working memory or acceptance of arbitrarily large valid OpenDDL documents.

Authority: [OpenDDL 3.0 specification](https://openddl.org/openddl-spec.pdf),
sections 3, 6, 8, 9, and 10. The audit was independently compared to the
checked-out implementation; its stated line numbers and suggested fixes were
not presumed correct.

## Verification

The baseline probe reproduced the silent property-boundary ambiguity and
nil-source local-reference resolution. It also confirmed that the suspected
Unicode and floating-point-underflow failures were not present.

The revised tests check every positive finite binary16 midpoint (31,744
boundaries, including overflow) against an independently generated rational
boundary, with exact ties and sticky tails; the ordinary tests additionally
cover long compensating exponents, signed underflow, and Unicode escapes.
The fuzz tests compare typed primitive payloads and every decodable property
interpretation before/after serialization, not just byte stability.

Go 1.24.6: unit tests passed; race detector passed; go vet passed.
Final statement coverage: 85.5%. General and schema-directed semantic-round-trip
fuzz runs passed (35,310 and 59,655 executions respectively). An earlier
structural round-trip run passed 215,232 executions. Fuzzing is not a proof
of correctness. The C++ oracle was not acquired in this environment.
