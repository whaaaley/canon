package code

import "testing"

func TestR1ModelComesFromGrammar(t *testing.T) {
	m := languages["go"].model()
	if m.kinds[m.root].sym.name != "source_file" {
		t.Fatal("root is not source_file")
	}
	for _, name := range []string{"call_expression", "identifier", "argument_list"} {
		if _, ok := m.index[symbol{name, true}]; !ok {
			t.Errorf("model lacks %s", name)
		}
	}
}

func TestR2HiddenRecursionOverApproximates(t *testing.T) {
	m := buildModel(`{"root":"source_file","parents":["item"],"rules":{
		"source_file":{"type":"REPEAT","content":{"type":"SYMBOL","name":"_list"}},
		"_list":{"type":"CHOICE","members":[
			{"type":"SYMBOL","name":"item"},
			{"type":"SYMBOL","name":"_more"},
			{"type":"ALIAS","named":true,"value":"renamed","content":{"type":"SYMBOL","name":"item"}},
			{"type":"ALIAS","named":false,"value":"plain","content":{"type":"STRING","value":"p"}},
			{"type":"TOKEN","content":{"type":"STRING","value":"tok"}},
			{"type":"SEQ","members":[{"type":"SYMBOL","name":"_list"},{"type":"STRING","value":","},{"type":"SYMBOL","name":"_list"}]}]},
		"_more":{"type":"SYMBOL","name":"_list"},
		"item":{"type":"ALIAS","named":false,"value":"x","content":{"type":"STRING","value":"y"}}
	}}`)
	for _, s := range []symbol{{"item", true}, {"renamed", true}, {"plain", false}, {"tok", false}, {",", false}, {"x", false}} {
		k, ok := m.index[s]
		if !ok {
			t.Fatalf("recursive hidden rule lost %v", s)
		}
		if s.named && m.kinds[k].children == nil && !m.kinds[k].leaf {
			t.Fatalf("%v has no children", s)
		}
	}
}

func TestModelAllocsOnceBuilt(t *testing.T) {
	g := languages["go"]
	g.model()
	if n := testing.AllocsPerRun(10, func() { g.model() }); n != 0 {
		t.Fatalf("model allocates %v times", n)
	}
}

func TestR1NodeTypesOverrideTokenLeaves(t *testing.T) {
	rules := `"rules":{"source_file":{"type":"SYMBOL","name":"word"},"word":{"type":"STRING","value":"w"}}`
	if m := buildModel(`{"root":"source_file",` + rules + `}`); !m.kinds[m.index[symbol{"word", true}]].leaf {
		t.Fatal("word should be a leaf without node-types children")
	}
	m := buildModel(`{"root":"source_file","parents":["word"],` + rules + `}`)
	if m.kinds[m.index[symbol{"word", true}]].leaf {
		t.Fatal("node-types gives word children, so it is not a leaf")
	}
}

func TestR2ExternalTokensStayPossible(t *testing.T) {
	m := buildModel(`{"root":"source_file","rules":{
		"source_file":{"type":"SEQ","members":[{"type":"SYMBOL","name":"_indent"},{"type":"SYMBOL","name":"string_content"}]}
	}}`)
	k, ok := m.index[symbol{"string_content", true}]
	if !ok || !m.kinds[k].leaf || !m.kinds[k].free {
		t.Fatal("a visible external token must be a leaf with any text")
	}
	if m.kinds[m.root].children == nil {
		t.Fatal("a hidden external token must not block its parent")
	}
}
