package value

// Scope is where a key's value rules must agree: across the whole project, or per file.
type Scope string

const (
	ScopeFile    Scope = "file"
	ScopeProject Scope = "project"
)

// Op is a value rule's comparison.
type Op string

const (
	Equal        Op = "="
	NotEqual     Op = "!="
	Less         Op = "<"
	LessEqual    Op = "<="
	Greater      Op = ">"
	GreaterEqual Op = ">="
	In           Op = "in"
	NotIn        Op = "not in"
)

// Type is the type of a value in canon.toml, as messages name it; NoType is a value of any other type.
type Type string

const (
	NoType     Type = ""
	TextType   Type = "text"
	NumberType Type = "number"
	BoolType   Type = "bool"
)
