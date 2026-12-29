package openddl

type Kind string

const (
	Bool   Kind = "bool"
	Int8   Kind = "int8"
	Int16  Kind = "int16"
	Int32  Kind = "int32"
	Int64  Kind = "int64"
	Uint8  Kind = "uint8"
	Uint16 Kind = "uint16"
	Uint32 Kind = "uint32"
	Uint64 Kind = "uint64"
	Half   Kind = "half"
	Float  Kind = "float"
	Double Kind = "double"
	String Kind = "string"
	Ref    Kind = "ref"
	Type   Kind = "type"
	Base64 Kind = "base64"
)

var kinds = map[string]Kind{
	"bool": Bool, "b": Bool,
	"int8": Int8, "i8": Int8, "int16": Int16, "i16": Int16,
	"int32": Int32, "i32": Int32, "int64": Int64, "i64": Int64,
	"uint8": Uint8, "u8": Uint8, "uint16": Uint16, "u16": Uint16,
	"uint32": Uint32, "u32": Uint32, "uint64": Uint64, "u64": Uint64,
	"half": Half, "h": Half, "float16": Half, "f16": Half,
	"float": Float, "f": Float, "float32": Float, "f32": Float,
	"double": Double, "d": Double, "float64": Double, "f64": Double,
	"string": String, "s": String, "ref": Ref, "r": Ref,
	"type": Type, "t": Type, "base64": Base64, "z": Base64,
}

type Document struct {
	Roots []*Structure
}

type Structure struct {
	Type       string
	Name       string
	Properties []Property
	Children   []*Structure
	Data       *Primitive
	Position   Position
}

type Primitive struct {
	Kind      Kind
	ArraySize int
	Stateful  bool
	Values    []Value
	Arrays    []Array
}

type Array struct {
	State  string
	Values []Value
}

type Property struct {
	Name     string
	Kind     Kind
	Literal  string
	Implicit bool
	Position Position
}

type Reference struct {
	Parts []string
}

type Value struct {
	Kind Kind
	Data any
}

type Float16 uint16
type Float32 uint32
type Float64 uint64

type Position struct {
	Offset int
	Line   int
	Column int
}

func (s *Structure) Property(name string) (Property, bool) {
	for i := len(s.Properties) - 1; i >= 0; i-- {
		if s.Properties[i].Name == name {
			return s.Properties[i], true
		}
	}
	return Property{}, false
}
