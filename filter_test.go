package jmap

import (
	"encoding/json"
	"fmt"
	"testing"
)

func checkLetter(v Object) (string, *Error) {
	if len(v) == 0 {
		return "*", nil
	}
	s, ok := v["letter"].(string)
	if !ok || len(v) != 1 {
		return "", &Error{Type: "unsupportedFilter"}
	}
	return s, nil
}

func filterOp(op string, a ...any) Object {
	return Object{"operator": op, "conditions": append([]any{}, a...)}
}

func TestParseFilter(t *testing.T) {
	a, b := Object{"letter": "a"}, Object{"letter": "b"}
	for _, tc := range []struct {
		in      any
		matches string
	}{
		{nil, "abc"}, {Object{}, "abc"}, {a, "a"},
		{filterOp("AND"), "abc"}, {filterOp("OR"), ""}, {filterOp("NOT"), "abc"},
		{filterOp("OR", a, b), "ab"}, {filterOp("NOT", a, b), "c"},
		{filterOp("AND", a, b), ""},
		{filterOp("AND", filterOp("OR", a, b), filterOp("NOT", b)), "a"},
	} {
		f, err := ParseFilter(tc.in, FilterLimits{}, checkLetter)
		if err != nil {
			t.Fatal(tc, err)
		}
		found := ""
		for _, value := range []string{"a", "b", "c"} {
			if f.Match(func(s string) bool { return s == "*" || s == value }) {
				found += value
			}
		}
		if found != tc.matches {
			t.Errorf("%v: got %q, want %q", tc.in, found, tc.matches)
		}
	}
	if (Filter[string]{Operator: "bad"}).Match(func(string) bool { return true }) {
		t.Fatal("unrecognized operator matched")
	}
}

func TestFilterErrors(t *testing.T) {
	one := filterOp("AND", Object{})
	for _, v := range []any{
		"AND", []any{}, Object(nil), filterOp("OR", nil), filterOp("AND", "value"),
		Object{"operator": "OR"}, Object{"operator": "OR", "conditions": nil},
		Object{"operator": "OR", "conditions": Object{}},
		Object{"operator": "OR", "conditions": []any{}, "letter": "a"},
		filterOp("and"), filterOp("NOR"), Object{"operator": nil, "conditions": []any{}},
	} {
		if _, err := ParseFilter(v, FilterLimits{}, checkLetter); err == nil || err.Type != "invalidArguments" {
			t.Errorf("%v: %v", v, err)
		}
	}
	if _, err := ParseFilter(Object{}, FilterLimits{}, (func(Object) (string, *Error))(nil)); err == nil {
		t.Fatal("nil callback")
	}
	if _, err := ParseFilter(one, FilterLimits{MaxDepth: -1}, checkLetter); err == nil {
		t.Fatal("negative depth")
	}
	if _, err := ParseFilter(one, FilterLimits{MaxNodes: 2, MaxDepth: 2}, checkLetter); err != nil {
		t.Fatal(err)
	}
	cycle := filterOp("AND")
	cycle["conditions"] = []any{cycle}
	for _, tc := range []struct {
		v Object
		l FilterLimits
	}{
		{one, FilterLimits{MaxDepth: 1}},
		{one, FilterLimits{MaxNodes: 1}},
		{cycle, FilterLimits{}},
		{filterOp("AND", one, Object{}), FilterLimits{MaxNodes: 3}},
		{filterOp("OR", Object{}, Object{"invalid": true}), FilterLimits{}},
	} {
		if _, err := ParseFilter(tc.v, tc.l, checkLetter); err == nil || err.Type != "unsupportedFilter" {
			t.Errorf("expected unsupportedFilter, got %v", err)
		}
	}
}

func TestMatchStopsEarly(t *testing.T) {
	f, err := ParseFilter(filterOp("OR", Object{}, Object{"letter": "x"}), FilterLimits{}, checkLetter)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	if !f.Match(func(string) bool { calls++; return true }) || calls != 1 {
		t.Fatal("match did not short-circuit")
	}
}

func ExampleParseFilter() {
	query := Object{
		"operator":   "NOT",
		"conditions": []any{Object{"role": "trash"}, Object{"role": "junk"}},
	}
	f, err := ParseFilter(query, FilterLimits{}, func(v Object) (string, *Error) {
		role, ok := v["role"].(string)
		if !ok || len(v) != 1 {
			return "", &Error{Type: "unsupportedFilter"}
		}
		return role, nil
	})
	if err != nil {
		panic(err.Type)
	}
	for _, role := range []string{"inbox", "junk", "trash"} {
		fmt.Println(role, f.Match(func(value string) bool { return value == role }))
	}
	// Output:
	// inbox true
	// junk false
	// trash false
}

func FuzzParseFilter(f *testing.F) {
	for _, sample := range []string{`{}`, `null`, `[]`, `{"operator":"NOT","conditions":[{"letter":"a"},{}]}`, `{"operator":"OR","conditions":null}`} {
		f.Add(sample)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 16384 {
			return
		}
		var raw any
		if json.Unmarshal([]byte(src), &raw) != nil {
			return
		}
		seen := 0
		parsed, err := ParseFilter(raw, FilterLimits{MaxNodes: 16, MaxDepth: 6}, func(v Object) (string, *Error) {
			seen++
			return checkLetter(v)
		})
		if seen > 16 {
			t.Fatal("node budget exceeded")
		}
		if err == nil {
			parsed.Match(func(v string) bool { return v == "a" })
		}
	})
}
