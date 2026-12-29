# openddl

A pure-Go implementation of the Open Data Description Language, independent of
any application or editor. Target: [OpenDDL 3.0](https://openddl.org/openddl-spec.pdf).

**Status: experimental foundation, not a conformance-certified release.**
The public API is provisional. No dependencies outside the standard library.
Go 1.24 or newer.

## Use

```go
package main

import (
    "fmt"
    "log"
    "strings"

    "github.com/dst9hq/openddl"
)

func main() {
    doc, err := openddl.Parse(strings.NewReader(`
        Person $alice {
            string {"Alice"}
            ref {$bob}
        }
        Person $bob {
            string {"Bob"}
            ref {$alice}
        }
    `))
    if err != nil {
        log.Fatal(err)
    }

    resolver, err := doc.Resolver()
    if err != nil {
        log.Fatal(err)
    }
    edge := doc.Roots[0].Children[1]
    target, err := resolver.Resolve(edge, edge.Data.Values[0].Data.(openddl.Reference))
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(target.Name)

    data, err := openddl.Marshal(doc)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Print(string(data))
}
```

## Data model

- Document: ordered forest of structures.
- Derived structure: named or anonymous node with ordered children and properties.
- Primitive structure: homogeneous values or fixed-width subarrays.
- Reference: a path of names; an empty path is null.
- Resolver: an index over a particular document revision. Rebuild it after
  renaming or moving nodes; references are resolved against the index.
- Property: a raw literal (or implicit Boolean). Use `Decode(kind)` to interpret
  it using an externally supplied type. Last occurrence wins when retrieved
  with `Structure.Property`. Optional `ParseOptions.PropertyTypes` provides declared property kinds at parse time;
  untyped properties retain raw ambiguous spelling where boundaries agree.

Signed and unsigned integer payloads use int64 and uint64 respectively; their
declared widths are validated. Float16, Float32 and Float64 store raw IEEE bits,
not promoted float64 values. Strings use Go strings, Base64 uses []byte,
references use Reference, and type values use Kind.

The encoder produces deterministic OpenDDL, not original formatting.
Comments are not retained as independent objects. The parser and encoder limit input/output to 32 MiB and nesting to 256 levels.
Additional limits: 1,048,576 total primitive values and subarray width,
262,144 structures and properties each. Limits are provisional. Decoded data
can occupy more memory than encoded input; documents that expand beyond the
output budget cannot be serialized in one operation.

## Development

```sh
make test
make check
make fuzz
```

See [SPEC.md](SPEC.md) for the conformance matrix and open questions.

The initial tests cover primitive aliases and values, overflow, escapes,
Base64, properties, array state markers, name scope, local/global resolution,
invalid input, nesting limits and deterministic parsing/encoding. Fuzzing
checks that accepted documents can be encoded and reparsed.

Before v1.0: differential testing against the official reference parser,
full schema semantics (defaults, required properties, unknown extensions), resource-limit
review, and API review. No external repository has been created or published.


## Schema-directed properties

```go
opts := openddl.ParseOptions{
    PropertyTypes: map[string]map[string]openddl.Kind{
        "Node": {"flags": openddl.Bool, "bytes": openddl.Base64},
    },
}
doc, err := openddl.ParseBytesWithOptions(input, opts)
```

OpenDDL property values are context-dependent. For instance, slash characters
can be Base64 digits or start a comment in a non-Base64 property.
Use the same options when reading serialized typed properties. The generic
parser rejects ambiguous delimiter boundaries instead of guessing, and preserves
ambiguous literal spelling where the boundary is identical. A declared property
kind is retained on `Property.Kind`; decoding as a different kind is an error.
This is lexical/type validation, not a complete derivative-format schema system.

## Base64 and Unicode policies

The grammar permits empty Base64 literals; a flat empty body denotes no values,
while a size-one subarray with an empty body denotes one zero-byte value.
The encoder rejects a flat one-element empty payload because it is indistinguishable
from an empty list. Empty Base64 property assignments are valid only when
interpreted as Base64; the declared kind disambiguates. Comments are forbidden
inside Base64 values; ordinary comments can occur between subarrays.

Strings validate UTF-8 after adjacent literals are concatenated. Direct
noncharacters U+FFFE/U+FFFF are not permitted, but their Unicode escapes are
accepted (as nonzero Unicode scalar values). Use Base64 for arbitrary bytes.

See [REVIEW.md](REVIEW.md) for the peer-review disposition.
