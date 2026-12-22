package jmap

import "testing"

func TestParseSort(t *testing.T) {
	for _, raw := range []any{nil, []any{}} {
		if got, err := ParseSort(raw, 0); err != nil || len(got) != 0 {
			t.Fatal(got, err)
		}
	}
	raw := []any{Object{"property": "hasKeyword", "keyword": "$seen"}, Object{"property": "name", "isAscending": false, "collation": "i;unicode-casemap"}}
	keys, err := ParseSort(raw, 2)
	if err != nil || len(keys) != 2 || !keys[0].Ascending || keys[0].Arguments["keyword"] != "$seen" || keys[1].Ascending || keys[1].Property != "name" || keys[1].Collation != "i;unicode-casemap" {
		t.Fatal(keys, err)
	}
	for _, bad := range []any{false, Object{}, []any{false}, []any{nil}, []any{Object{}}, []any{Object{"property": ""}}, []any{Object{"property": "id", "isAscending": nil}}, []any{Object{"property": "id", "collation": 42}}} {
		if got, err := ParseSort(bad, 0); err == nil || err.Type != "invalidArguments" || got != nil {
			t.Fatal(bad, got, err)
		}
	}
	for _, limit := range []int{-1, 1} {
		if got, err := ParseSort(raw, limit); err == nil || got != nil || limit > 0 && err.Type != "unsupportedSort" {
			t.Fatal(got, err)
		}
	}
	if _, err := ParseSort(make([]any, 17), 0); err == nil || err.Type != "unsupportedSort" {
		t.Fatal(err)
	}
}
