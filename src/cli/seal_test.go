package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/BurntSushi/toml"

	"github.com/whaaaley/decide/src/testtree"
	"github.com/whaaaley/decide/src/trust"
)

type place struct {
	root  string
	state string
}

type request struct {
	id    string
	key   string
	kind  string
	title string
}

func project(t *testing.T, files map[string]string) place {
	t.Helper()
	return place{root: testtree.With(t, files), state: t.TempDir()}
}

func (at place) run(t *testing.T, stdin string, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := Run(args, at.root, at.state, strings.NewReader(stdin), &out)
	return code, out.String()
}

func (at place) folder() string {
	return filepath.Join(at.state, "decide", strings.TrimPrefix(at.root, "/"))
}

// The request folder in saga's unlock folder, where the window reads them.
func (at place) requestFolder() string {
	return filepath.Join(at.state, "saga", "unlock", strings.TrimPrefix(at.root, "/"), "decide")
}

// Lists the open requests, reading each one's key the way a front end would.
func (at place) requests(t *testing.T) []request {
	t.Helper()
	names, _ := filepath.Glob(filepath.Join(at.requestFolder(), "*.toml"))
	var found []request
	for _, name := range names {
		var fields struct {
			Kind  string
			Title string
		}
		if _, err := toml.DecodeFile(name, &fields); err != nil {
			t.Fatal(err)
		}
		id := strings.TrimSuffix(filepath.Base(name), ".toml")
		key, err := os.ReadFile(filepath.Join(at.requestFolder(), id+".key"))
		if err != nil {
			t.Fatal(err)
		}
		found = append(found, request{id: id, key: strings.TrimSpace(string(key)), kind: fields.Kind, title: fields.Title})
	}
	return found
}

// Fails unless exactly one request is open, returning it.
func (at place) only(t *testing.T) request {
	t.Helper()
	found := at.requests(t)
	if len(found) != 1 {
		t.Fatalf("%d requests open, want 1: %v", len(found), found)
	}
	return found[0]
}

func (at place) edit(t *testing.T, from, to string) {
	t.Helper()
	name := filepath.Join(at.root, "decisions.toml")
	text, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(text), from) {
		t.Fatalf("decisions.toml lacks %q", from)
	}
	if err := os.WriteFile(name, []byte(strings.Replace(string(text), from, to, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A project whose log the user has accepted as written.
func pinnedProject(t *testing.T, decisions ...string) place {
	t.Helper()
	at := project(t, logWith(decisions...))
	at.run(t, "", "check")
	first := at.only(t)
	if code, out := at.run(t, "", "decide", first.id, "accept", "--key", first.key); code != 0 {
		t.Fatalf("accepting the first pin exited %d:\n%s", code, out)
	}
	return at
}

// Fails unless a refused decide changed nothing: no record for the request, the request still open, and check still refusing.
func (at place) unchanged(t *testing.T, pending request) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(at.folder(), "decided", pending.id+".toml")); err == nil {
		t.Fatalf("a refused decide wrote a record for %s", pending.id)
	}
	if got := at.only(t); got.id != pending.id {
		t.Fatalf("open request %s, want %s", got.id, pending.id)
	}
	if code, out := at.run(t, "", "check"); code != 2 {
		t.Fatalf("check exited %d after a refused decide, want 2:\n%s", code, out)
	}
}

var claimed = decision("D-0001", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`, `rules = [{ key = "code.layout", op = "=", value = 1 }]`)

func TestSealFirstUse(t *testing.T) {
	t.Run("refuses an unseen log and raises one unpinned request", func(t *testing.T) {
		at := project(t, logWith(claimed))

		code, out := at.run(t, "", "check")

		expect(t, code, out, 2, "is not pinned yet")
		if got := at.only(t); got.kind != "unpinned" {
			t.Fatalf("request kind %q, want unpinned", got.kind)
		}
	})

	t.Run("passes once the user accepts the unpinned request", func(t *testing.T) {
		at := pinnedProject(t, claimed)

		code, out := at.run(t, "", "check")

		expect(t, code, out, 0)
	})

	t.Run("refuses with no state home", func(t *testing.T) {
		at := project(t, logWith(claimed))
		at.state = ""

		code, out := at.run(t, "", "check")

		expect(t, code, out, 2, "no state folder")
	})

	t.Run("refuses a state file changed outside decide", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		if err := os.WriteFile(filepath.Join(at.folder(), "state.json"), []byte(`{"body":{},"signature":"00"}`), 0o600); err != nil {
			t.Fatal(err)
		}

		code, out := at.run(t, "", "check")

		expect(t, code, out, 2, "was changed outside decide")
	})
}

func TestSealChanges(t *testing.T) {
	cases := []struct {
		name    string
		from    string
		to      string
		message string
		kind    string
	}{
		{"refuses a widened keys table", `"code.lines" = { scope = "file" }`, `"code.lines" = { scope = "file" }
"code.x" = { scope = "file" }`, "decisions.toml: keys changed outside decide", "list-changed"},
		{"refuses a widened unclaimed list", "unclaimed = []", `unclaimed = ["D-0009"]`, "decisions.toml: unclaimed changed outside decide", "list-changed"},
		{"refuses a widened ignore list", "ignore = []", `ignore = ["src/**"]`, "decisions.toml: ignore changed outside decide", "list-changed"},
		{"refuses an edited decision", `claims = [{ op = "contains", value = "package" }]`, `claims = [{ op = "contains", value = "pack" }]`, "decisions.toml: decision D-0001 changed outside decide", "decision-changed"},
		{"refuses a rule whose integer became a float", `value = 1 }]`, `value = 1.0 }]`, "decisions.toml: decision D-0001 changed outside decide", "decision-changed"},
		{"refuses a removed decision", claimed, "", "decisions.toml: decision D-0001 removed outside decide", "decision-removed"},
		{"holds a new decision for the user", "", decision("D-0002", `["src/**"]`, `claims = [{ op = "contains", value = "package" }]`), "decisions.toml: decision D-0002 is new and waits on the user", "decision-added"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			at := pinnedProject(t, claimed)
			if c.from == "" {
				at.edit(t, claimed, claimed+"\n"+c.to)
			} else {
				at.edit(t, c.from, c.to)
			}

			code, out := at.run(t, "", "check")

			expect(t, code, out, 2, c.message, "next: wait for the user's decision on request ")
			if got := at.only(t); got.kind != c.kind || got.title != c.message {
				t.Fatalf("request %+v, want kind %q titled %q", got, c.kind, c.message)
			}
		})
	}

	t.Run("clears the refusal and its request when the entry is put back", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		at.edit(t, "unclaimed = []", `unclaimed = ["D-0009"]`)
		at.run(t, "", "check")
		at.edit(t, `unclaimed = ["D-0009"]`, "unclaimed = []")

		code, out := at.run(t, "", "check")

		expect(t, code, out, 0)
		if found := at.requests(t); len(found) != 0 {
			t.Fatalf("requests still open: %v", found)
		}
	})
}

func TestSealRequestFolder(t *testing.T) {
	t.Run("writes requests to saga's unlock folder, not decide's own state folder", func(t *testing.T) {
		at := project(t, logWith(claimed))

		at.run(t, "", "check")

		at.only(t)
		if _, err := os.Stat(filepath.Join(at.folder(), "requests")); err == nil {
			t.Fatal("decide made a requests folder in its own state folder")
		}
	})

}

func TestSealDecide(t *testing.T) {
	t.Run("accepting a change pins it, so check passes", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		at.edit(t, "ignore = []", `ignore = ["build/**"]`)
		at.run(t, "", "check")
		pending := at.only(t)

		code, out := at.run(t, "", "decide", pending.id, "accept", "--key", pending.key)

		if code != 0 || out != "accepted ignore\n" {
			t.Fatalf("exit %d, want 0 and only the result line; output:\n%s", code, out)
		}
		code, out = at.run(t, "", "check")
		expect(t, code, out, 0)
	})

	t.Run("rejecting a change keeps refusing without a new request", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		at.edit(t, "ignore = []", `ignore = ["build/**"]`)
		at.run(t, "", "check")
		pending := at.only(t)

		code, out := at.run(t, "", "decide", pending.id, "reject", "--key", pending.key)

		if code != 0 || out != "rejected ignore\n" {
			t.Fatalf("exit %d, want 0 and only the result line; output:\n%s", code, out)
		}
		code, out = at.run(t, "", "check")
		expect(t, code, out, 2, "next: put ignore back as pinned")
		if found := at.requests(t); len(found) != 0 {
			t.Fatalf("a rejected value raised a new request: %v", found)
		}
	})

	t.Run("refuses a key that is not the request's", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		at.edit(t, "ignore = []", `ignore = ["build/**"]`)
		at.run(t, "", "check")
		pending := at.only(t)

		code, out := at.run(t, "", "decide", pending.id, "accept", "--key", strings.Repeat("0", 32))

		expect(t, code, out, 2, "that key is not request "+pending.id+"'s")
		at.unchanged(t, pending)
	})

	t.Run("refuses a request whose entry changed since it was raised", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		at.edit(t, "ignore = []", `ignore = ["build/**"]`)
		at.run(t, "", "check")
		pending := at.only(t)
		at.edit(t, `ignore = ["build/**"]`, `ignore = ["dist/**"]`)

		code, out := at.run(t, "", "decide", pending.id, "accept", "--key", pending.key)

		expect(t, code, out, 2, "request "+pending.id+" is stale: a newer request replaces it")
		if _, err := os.Stat(filepath.Join(at.folder(), "decided", pending.id+".toml")); err == nil {
			t.Fatalf("a stale decide wrote a record for %s", pending.id)
		}
	})

	t.Run("refuses a code on standard input that is not hex", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		at.edit(t, "ignore = []", `ignore = ["build/**"]`)
		at.run(t, "", "check")
		pending := at.only(t)

		code, out := at.run(t, "zz\n", "decide", pending.id, "accept", "--key", pending.key)

		expect(t, code, out, 2, "the code on standard input must be lowercase hex digits, at most 128")
		at.unchanged(t, pending)
	})

	t.Run("refuses a code on standard input in uppercase hex", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		at.edit(t, "ignore = []", `ignore = ["build/**"]`)
		at.run(t, "", "check")
		pending := at.only(t)

		code, out := at.run(t, "AB\n", "decide", pending.id, "accept", "--key", pending.key)

		expect(t, code, out, 2, "the code on standard input must be lowercase hex digits, at most 128")
		at.unchanged(t, pending)
	})

	t.Run("refuses a code on standard input longer than 128", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		at.edit(t, "ignore = []", `ignore = ["build/**"]`)
		at.run(t, "", "check")
		pending := at.only(t)

		code, out := at.run(t, strings.Repeat("a", 129)+"\n", "decide", pending.id, "accept", "--key", pending.key)

		expect(t, code, out, 2, "the code on standard input must be lowercase hex digits, at most 128")
		at.unchanged(t, pending)
	})

	t.Run("accepts a code of 128 hex digits and keeps it in the signed record", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		at.edit(t, "ignore = []", `ignore = ["build/**"]`)
		at.run(t, "", "check")
		pending := at.only(t)
		code128 := strings.Repeat("ab", 64)

		code, out := at.run(t, code128+"\n", "decide", pending.id, "accept", "--key", pending.key)

		if code != 0 || out != "accepted ignore\n" {
			t.Fatalf("exit %d, want 0 and only the result line; output:\n%s", code, out)
		}
		var record struct {
			Window    string
			Signature string
		}
		if _, err := toml.DecodeFile(filepath.Join(at.folder(), "decided", pending.id+".toml"), &record); err != nil {
			t.Fatal(err)
		}
		if record.Window != code128 || record.Signature == "" {
			t.Fatalf("record window %q signature %q, want the code and a signature", record.Window, record.Signature)
		}
	})

	t.Run("finishes a decision recorded before decide acted on it, once", func(t *testing.T) {
		at := pinnedProject(t, claimed)
		at.edit(t, "ignore = []", `ignore = ["build/**"]`)
		at.run(t, "", "check")
		pending := at.only(t)
		store, err := trust.Open(at.root, at.state)
		if err != nil {
			t.Fatal(err)
		}
		held := store.State.Requests[pending.id]
		err = store.Record(trust.Decision{ID: pending.id, Entry: held.Entry, Kind: held.Kind, Binding: held.Binding, Accepted: true})
		store.Close()
		if err != nil {
			t.Fatal(err)
		}

		code, out := at.run(t, "", "check")

		expect(t, code, out, 0)
		if found := at.requests(t); len(found) != 0 {
			t.Fatalf("requests still open after replay: %v", found)
		}
		code, out = at.run(t, "", "check")
		expect(t, code, out, 0)
	})

	t.Run("refuses decide with the wrong arguments", func(t *testing.T) {
		at := pinnedProject(t, claimed)

		code, out := at.run(t, "", "decide", "abc", "maybe", "--key", "k")

		expect(t, code, out, 2, "usage: decide check | decide lint | decide decide <id> accept|reject --key <k>")
	})
}
