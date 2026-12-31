package main

import (
	"fmt"
	"strings"
	"testing"
)

func chartsWith(groups int, names []string) string {
	var all []string
	for i := range groups {
		var rows []string
		for _, name := range names {
			if i < 2 || name != "alint" {
				rows = append(rows, fmt.Sprintf(`{"name":%q,"value":1,"measured":"%d %s"}`, name, i+1, name))
			}
		}
		all = append(all, `{"title":"w","rows":[`+strings.Join(rows, ",")+`]}`)
	}
	var charts []string
	for _, file := range chartFiles {
		charts = append(charts, fmt.Sprintf(`{"file":%q,"title":"T","groups":[%s]}`, file, strings.Join(all, ",")))
	}
	return `{"version":1,"charts":[` + strings.Join(charts, ",") + `]}`
}

func TestFillRefusesWhatItCannotPlace(t *testing.T) {
	out := results{Workloads: []workload{{Name: "w", Rows: []row{{Tool: "canon", Version: "v2"}}}}}
	for _, test := range []struct{ name, text, want string }{
		{"a chart that is not there", `{"version":1,"charts":[]}`, "charts.json has 0 of the charts"},
		{"a workload too few", chartsWith(2, []string{"canon"}), "2 groups for 1 workloads"},
		{"a tool without a row", chartsWith(1, []string{"other"}), `no row has "1 canon" as measured`},
		{"a file that is no JSON", "{", "unexpected end"},
	} {
		t.Run(test.name, func(t *testing.T) {
			if _, err := fill([]byte(test.text), out, "2026-12-31", "a computer"); err == nil || !strings.Contains(err.Error(), test.want) {
				t.Fatalf("got the error %v, want %s", err, test.want)
			}
		})
	}
}

func TestProcessorIsNamedShort(t *testing.T) {
	for _, test := range []struct{ text, want string }{
		{"processor\t: 0\nmodel name\t: Intel(R) Core(TM) i7-8700K CPU @ 3.70GHz\n", "Core i7-8700K"},
		{"model name\t: AMD Ryzen 9 7950X\n", "AMD Ryzen 9 7950X"},
		{"", "unknown processor"},
	} {
		if got := processor(test.text); got != test.want {
			t.Errorf("got %q, want %q", got, test.want)
		}
	}
}
