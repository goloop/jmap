package jmap

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestBlobRanges(t *testing.T) {
	for _, test := range []struct {
		offset, length any
		from, to       int64
		truncated      bool
	}{
		{nil, nil, 0, 7, false}, {nil, 0, 0, 0, false}, {2, nil, 2, 7, false},
		{2, json.Number("4"), 2, 6, false}, {int64(7), 0, 7, 7, false},
		{7.0, 2, 7, 7, true}, {int64(9), nil, 7, 7, true}, {int64(1<<53 - 1), int64(1<<53 - 1), 7, 7, true},
	} {
		r, e := ParseBlobRange(Object{"offset": test.offset, "length": test.length})
		if e != nil {
			t.Fatal(e)
		}
		x, y, truncated := r.Bounds(7)
		if x != test.from || y != test.to || truncated != test.truncated {
			t.Fatal(test, x, y, truncated)
		}
	}
	for _, bad := range []any{int64(-1), "10", true, Object{}, []any{}, 0.1, json.Number("NaN"), int64(1 << 53)} {
		if _, e := ParseBlobGet(Object{"offset": bad}); e == nil {
			t.Fatal(bad)
		}
		if _, e := ParseBlobRange(Object{"length": bad}); e == nil {
			t.Fatal(bad)
		}
	}
	if _, _, truncated := (BlobRange{}).Bounds(-1); !truncated {
		t.Fatal("invalid size")
	}
}

func TestBlobRead(t *testing.T) {
	g, e := ParseBlobGet(Object{"offset": 4, "length": 9, "properties": []any{"data:asText", "digest:sha-256", "digest:sha-512", "size"}})
	if e != nil || !g.NeedsData() {
		t.Fatal(g, e)
	}
	row, e := g.Result("b", 45, []byte("quick bro"))
	if e != nil || row["data:asText"] != "quick bro" || row["size"] != int64(45) || row["digest:sha-256"] != "gdg9INW7lwHK6OQ9u0dwDz2ZY/gubi0En0xlFpKt0OA=" {
		t.Fatal(row, e)
	}
	for _, algo := range BlobDigests() {
		if row["digest:"+algo] == nil {
			t.Fatal("unavailable algorithm", algo)
		}
	}
	if _, e = g.Result("b", 45, []byte("quick")); e == nil {
		t.Fatal("short read")
	}
	g, e = ParseBlobGet(Object{"length": 2, "properties": []any{"size", "id"}})
	row, p := g.Result("b", 32, nil)
	if e != nil || p != nil || g.NeedsData() || len(row) != 2 || row["size"] != int64(32) {
		t.Fatal(row, p)
	}
	g, e = ParseBlobGet(Object{"offset": 5})
	row, p = g.Result("a", 3, nil)
	if e != nil || p != nil || row["isTruncated"] != true || row["data:asText"] != "" {
		t.Fatal(row, p)
	}
	for _, props := range []any{nil, []any{"data"}, []any{"data:asText"}, []any{"data:asBase64"}, []any{"data:asText", "data:asBase64"}} {
		g, e := ParseBlobGet(Object{"properties": props})
		if e != nil {
			t.Fatal(props, e)
		}
		row, e := g.Result("bad", 1, []byte{0xff})
		if e != nil || row["data:asText"] != nil || (g.auto || g.encoded) != (row["data:asBase64"] == "/w==") || (g.auto || g.text) != (row["isEncodingProblem"] == true) {
			t.Fatal(props, row, e)
		}
	}
	for _, bad := range []any{[]any{"digest:unknown"}, "data", []any{false}, []any{Object{}}} {
		if _, e = ParseBlobGet(Object{"properties": bad}); e == nil {
			t.Fatal("accepted", bad)
		}
	}
}

func TestBlobSources(t *testing.T) {
	parts, e := ParseBlobSources([]any{Object{"data:asText": "word"}, Object{"data:asBase64": "/w=="}, Object{"blobId": "#new", "offset": 2, "length": 0}}, 0)
	if e != nil || len(parts) != 3 || string(parts[0].Data) != "word" || !bytes.Equal(parts[1].Data, []byte{255}) || parts[2].BlobID != "#new" {
		t.Fatal(parts, e)
	}
	if s, e := ParseBlobSources([]any{}, 64); e != nil || len(s) != 0 {
		t.Fatal(s, e)
	}
	if _, e := ParseBlobSources(make([]any, 65), 0); e == nil {
		t.Fatal("too many sources")
	}
	if _, e := ParseBlobSources(nil, 64); e == nil {
		t.Fatal("no array")
	}
	if _, e := ParseBlobSources([]any{nil}, 64); e == nil {
		t.Fatal("null source")
	}
	for _, bad := range []Object{
		{}, {"data:asBase64": true}, {"data:asBase64": "YQ==\n"}, {"data:asBase64": "@@@@@"}, {"data:asBase64": "aB=="},
		{"data:asText": "", "data:asBase64": ""}, {"data:asText": 1}, {"data:asText": "\xff"},
		{"blobId": "#"}, {"blobId": "#b", "data:asText": ""}, {"blobId": "invalid id"}, {"blobId": "a", "offset": -1},
		{"url": "https://example.invalid/"}, {"data:asText": "text", "length": 0},
	} {
		if _, e := ParseBlobSources([]any{bad}, 0); e == nil || e.Type != "invalidProperties" {
			t.Fatal("accepted", bad)
		}
	}
}

func FuzzBlobGet(f *testing.F) {
	f.Add("word", int64(0), int64(4))
	f.Add("\u043f\u043e\u0448\u0442\u0430", int64(1), int64(3))
	f.Add("x", int64(1<<53-1), int64(1<<53-1))
	f.Fuzz(func(t *testing.T, raw string, offset, length int64) {
		if len(raw) > 65536 {
			t.Skip()
		}
		g, e := ParseBlobGet(Object{"offset": offset, "length": length})
		if e != nil {
			return
		}
		size := int64(len(raw))
		left, right, truncated := g.Range.Bounds(size)
		selected := raw[left:right]
		v, e := g.Result("wire", size, []byte(selected))
		if e != nil || truncated != (offset+length > size) || v["size"] != size {
			t.Fatal(v, e)
		}
		if utf8.ValidString(selected) {
			if v["data:asText"] != selected || v["isEncodingProblem"] != nil {
				t.Fatal(v)
			}
		} else {
			text := v["data:asBase64"].(string)
			b, e := base64.StdEncoding.Strict().DecodeString(text)
			if e != nil || strings.ContainsAny(text, "\r\n") || string(b) != selected || v["isEncodingProblem"] != true {
				t.Fatal(v)
			}
		}
	})
}
