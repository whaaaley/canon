package check

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"

	"github.com/whaaaley/canon/lib/shown"
	"github.com/whaaaley/canon/src/engine/value"
	"github.com/whaaaley/canon/src/rules"
)

func settingProblems(file rules.File, idle func(int) bool, tree fileTree, open func() (Reader, error)) ([]string, error) {
	held := map[string][]value.Entry{}
	for i, r := range file.Rules {
		own := map[string][]value.Rule{}
		for _, v := range r.Values {
			if file.Keys[v.Key].Source.Path != "" && !idle(i) {
				own[v.Key] = append(own[v.Key], v)
			}
		}
		for key, values := range own {
			held[key] = append(held[key], value.Entry{Name: r.Name, Values: values})
		}
	}
	if len(held) == 0 {
		return nil, nil
	}
	reader, err := open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	var problems []string
	for _, name := range slices.Sorted(maps.Keys(held)) {
		key := file.Keys[name]
		source := shown.Path(key.Source.Path)
		actual, problem := readSetting(key.Source, tree, reader)
		if problem == "" && len(value.Unlisted(value.Rule{Op: value.Equal, Value: actual}, key)) > 0 {
			problem = " holds " + value.Shown(actual) + ", which is not in the key's values"
		}
		if problem != "" {
			problems = append(problems, "keys "+name+": "+source+problem)
			continue
		}
		for _, entry := range held[name] {
			if len(value.Conflicting([]value.Entry{entry}, []any{actual})) > 0 {
				problems = append(problems, fmt.Sprintf("%s: %s is %s in %s, and the rule allows %s", entry.Name, name, value.Shown(actual), source, value.Allowed(entry.Values)))
			}
		}
	}
	return problems, nil
}

func readSetting(source value.Source, tree fileTree, reader Reader) (any, string) {
	if !tree.hasFile(source.Path) {
		return nil, " is not a regular file in the checked tree"
	}
	content, err := reader.Read(source.Path)
	if err != nil {
		return nil, " cannot be read: " + err.Error()
	}
	var at any
	if strings.HasSuffix(source.Path, ".json") {
		at, err = decodeJSON(content)
	} else {
		err = toml.Unmarshal(content, &at)
	}
	if err != nil {
		return nil, " does not parse: " + err.Error()
	}
	place := strings.Join(source.At, " > ")
	for _, part := range source.At {
		table, _ := at.(map[string]any)
		next, present := table[part]
		if !present {
			return nil, " holds no " + place
		}
		at = next
	}
	if number, ok := at.(json.Number); ok {
		text := number.String()
		if at = numberOf(text); at == nil {
			if len(text) > 40 {
				text = text[:40] + "..."
			}
			return nil, " holds " + text + " at " + place + ", which cannot be compared exactly"
		}
	}
	if float, ok := at.(float64); value.KindOf(at) == value.NoType || ok && (math.IsNaN(float) || math.IsInf(float, 0)) {
		return nil, " holds no text, number or bool at " + place
	}
	return at, ""
}

func decodeJSON(content []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(content))
	decoder.UseNumber()
	var out any
	if err := decoder.Decode(&out); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("more follows the first value")
	}
	return out, nil
}

func numberOf(text string) any {
	if whole, err := strconv.ParseInt(text, 10, 64); err == nil {
		return whole
	}
	float, err := strconv.ParseFloat(text, 64)
	if err != nil {
		return nil
	}
	mantissa, _, _ := strings.Cut(strings.ToLower(text), "e")
	if float == 0 {
		if strings.ContainsAny(mantissa, "123456789") {
			return nil
		}
		return int64(0)
	}
	exact, ok := new(big.Rat).SetString(text)
	if !ok {
		return nil
	}
	if exact.IsInt() && exact.Num().IsInt64() {
		return exact.Num().Int64()
	}
	shortest, _ := new(big.Rat).SetString(strconv.FormatFloat(float, 'g', -1, 64))
	if exact.Cmp(shortest) != 0 {
		return nil
	}
	return float
}
