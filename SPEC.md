# OpenDDL 3.0 conformance plan

Authority: [OpenDDL specification, version 3.0](https://openddl.org/openddl-spec.pdf),
revision displayed December 5, 2026. Reference oracle: [Lengyel's C++ parser](https://github.com/EricLengyel/OpenDDL).

This library is independent of Henshusha. An OpenDDL file is a forest with named
structures and references; application-specific semantics are not part of the language.

| Spec | Requirement | Initial implementation status |
|---|---|---|
| §§2, 4 | Ordered derived/primitive structures, identifier syntax and reserved short names | Core parser; future reserved types rejected |
| §3.1 | Boolean words and numeric aliases | Core parser |
| §3.2 | Width-specific signed/unsigned integers, all four radices, separators, packed ASCII character literals | Core parser; signed bit-pattern behavior needs oracle comparison |
| §3.3 | Binary16/32/64 decimals and exact bit-pattern literals | Exact binary16 decimal rounding with bounded storage; signed bit patterns need oracle comparison |
| §3.4 | UTF-8, escaped bytes, four/six-digit Unicode escapes, concatenated strings | Core parser |
| §3.5 | Base64 with optional padding and internal whitespace; slash is data, not a comment | Core parser; flat single-empty ambiguity documented |
| §5 | Global name uniqueness, local sibling name uniqueness | Core parser |
| §6 | Global/local paths, null, forward references | Syntax and resolver; unresolved-reference policy needs oracle comparison |
| §7 | Flat data, fixed-arity subarrays, inherited state identifiers | Core parser |
| §8 | Properties only on derived nodes; boolean shorthand; last occurrence wins; type is schema-dependent | Optional declared property types at parsing, unknown literals retained; full schema semantics later |
| §9 | ASCII whitespace, non-nesting comments, UTF-8 comments | Core parser |
| §10 | Complete grammar and malformed-input rejection | Test suite in progress; not certified |

## Design decisions

- Context-sensitive scanner: Base64, quoted strings, character literals and numeric literals need distinct scanning modes.
- Store floating-point values as bits to preserve NaN payloads and signed zero.
- Store explicit array state markers; interpretation and the initial state belong to the derived format.
- Retain unrecognized derived structures in the generic tree. An application schema can ignore unknown structures/properties.
- Keep properties as raw literals until a caller provides the externally declared type. Numeric literal 1 could be bool, integer, floating point, or Base64 depending on context. Do not infer semantic types.
- Reference resolution is separate from syntax parsing, so forward references and cycles are possible. References are paths, not containment.
- Do not promise source-text fidelity: encoding will produce valid equivalent data, not restore original comments or whitespace.
- Bound recursive nesting and input size to prevent avoidable resource exhaustion; limits must be configurable before a stable release.
- No public API compatibility guarantee during initial development.

Next gates: expand encoder and round-trip tests; full schema semantics; differential corpus against the official C++ implementation; fuzzing and resource-limit review.

## Initial verification

The initial implementation includes deterministic encoding and a reusable reference index.
No differential conformance claim is made yet. The parser retains raw property spelling;
schema-directed disambiguation of comments vs Base64 is supported via ParseOptions.


## Review hardening

- Binary16 decimals: normalize at most 32 significant digits, plus a sticky bit,
  and compare to exact midpoint decimals. Each midpoint has at most 25
  fractional places and at most five integral places; the retained prefix is
  sufficient for ties-to-even. Exponents saturate relative to source length,
  preventing huge integer allocations even under exponent cancellation.
- Relative references require a source structure. Global and null references
  permit a nil source.
- Explicit property kinds disambiguate literal grammar. The generic reader
  refuses conflicting delimiter boundaries; raw spelling remains when
  candidates share a boundary.
- Resource budgets bound output size, node count, value count, property count,
  and array width as well as input size and depth. These are library policy
  rather than OpenDDL grammar restrictions.
