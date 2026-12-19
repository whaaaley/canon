package text

import "github.com/whaaaley/canon/src/engine/code"

const Mixed = "one states code and the other text"

func treeClash(required, forbidden *Claim) (Verdict, string) {
	if required.tree == nil || forbidden.tree == nil {
		return Uncompared, Mixed
	}
	if required.tree.Language() != forbidden.tree.Language() {
		return Escapes, ""
	}
	verdict, detail := code.Clash(required.tree, forbidden.tree)
	switch verdict {
	case code.Clashes:
		return Clashes, detail
	case code.Escapes:
		return Escapes, ""
	case code.Undecided:
	}
	switch detail {
	case code.Repeated:
		if !forbidden.tree.Repeated() {
			return Uncompared, required.ShownValue() + " " + detail
		}
	case code.Limit:
		return Undecided, ""
	case code.NoParse:
		return Uncompared, detail
	}
	return Uncompared, forbidden.ShownValue() + " " + detail
}

func treeCoexist(a, b *Claim) Verdict {
	if a.tree == nil || b.tree == nil {
		return Uncompared
	}
	if a.tree.Language() != b.tree.Language() {
		return Escapes
	}
	verdict, reason := code.Coexist(a.tree, b.tree)
	switch verdict {
	case code.Clashes:
		return Clashes
	case code.Escapes:
		return Escapes
	case code.Undecided:
	}
	if reason == code.Limit {
		return Undecided
	}
	return Uncompared
}

func Reason(a, b *Claim) string {
	if a.tree == nil || b.tree == nil {
		return Mixed
	}
	_, reason := code.Coexist(a.tree, b.tree)
	switch {
	case reason != code.Repeated:
		return reason
	case a.tree.Repeated():
		return a.ShownValue() + " " + reason
	}
	return b.ShownValue() + " " + reason
}

func (c *Claim) Wants(text []byte) bool { return c.tree.Wants(text) }

func (c *Claim) Code() *code.Pattern { return c.tree }
