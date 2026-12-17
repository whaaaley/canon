package value

type Scope string

const (
	ScopeFile    Scope = "file"
	ScopeProject Scope = "project"
)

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

type Type string

const (
	NoType     Type = ""
	TextType   Type = "text"
	NumberType Type = "number"
	BoolType   Type = "bool"
)
