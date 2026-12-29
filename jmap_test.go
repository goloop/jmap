package jmap

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestBatch(t *testing.T) {
	count := 0
	d := Dispatcher{Capabilities: []string{Mail}, Handle: func(ctx context.Context, c Call) (Object, *Error) {
		count++
		switch c.Name {
		case "Thread/get":
			c.Created["a"] = "m1"
			return Object{"list": []Object{{"emailIds": []string{"m1", "m2"}}, {"emailIds": []string{"m3"}}}}, nil
		case "Email/get":
			if c.Resolve("#a") != "m1" || c.Resolve("#x") != "" || !slices.Equal(c.Args["ids"].([]any), []any{"m1", "m2", "m3"}) {
				t.Fatal(c)
			}
			return Object{"list": []string{}}, nil
		}
		return nil, nil
	}}
	req := `{"using":["urn:ietf:params:jmap:core","urn:ietf:params:jmap:mail"],"createdIds":{},"methodCalls":[
 ["Thread/get",{},"1"],
 ["Email/get",{"#ids":{"resultOf":"1","name":"Thread/get","path":"/list/*/emailIds"}},"2"],
 ["Core/echo",{"#x":{"resultOf":"2","name":"Bad/name","path":"/list"}},"3"],
 ["Core/echo",{"#x":{},"x":null},"4"],
 ["Core/echo",{"value":true},"5"],
 ["Other/get",{},"6"]]}`
	out, err := d.Process(t.Context(), strings.NewReader(req), "state")
	if err != nil || len(out.Responses) != 6 || count != 3 || (*out.Created)["a"] != "m1" {
		t.Fatal(out, err)
	}
	for i, want := range []string{"invalidResultReference", "invalidArguments", "", "unknownMethod"} {
		v := out.Responses[i+2]
		if want == "" {
			if v[0] != "Core/echo" {
				t.Fatal(v)
			}
			continue
		}
		if v[0] != "error" || v[1].(*Error).Type != want {
			t.Fatal(v)
		}
	}
}

func TestRejectEntireEnvelope(t *testing.T) {
	d := Dispatcher{MaxCalls: 2, Handle: func(context.Context, Call) (Object, *Error) { t.Fatal("called"); return nil, nil }}
	for _, s := range []string{`{`, `[]`, `{}`, `{"using":["unknown"],"methodCalls":[]}`, `{"using":["urn:ietf:params:jmap:core"],"methodCalls":[["x",{},"ok"],["y",null,"bad"]]}`, `{"using":["urn:ietf:params:jmap:core"],"methodCalls":[[],[],[]]}`} {
		if _, e := d.Process(t.Context(), strings.NewReader(s), "s"); e == nil {
			t.Fatal(s)
		}
	}
	d.MaxBytes = 1
	if _, e := d.Process(t.Context(), strings.NewReader("{}"), "s"); e.Limit != "maxSizeRequest" {
		t.Fatal(e)
	}
}

func FuzzRequest(f *testing.F) {
	f.Add(`{"using":["urn:ietf:params:jmap:core"],"methodCalls":[["Core/echo",{},"1"]]}`)
	f.Fuzz(func(t *testing.T, s string) {
		resp, e := (Dispatcher{MaxBytes: 8192}).Process(t.Context(), strings.NewReader(s), "s")
		if e == nil {
			if _, err := json.Marshal(resp); err != nil {
				t.Fatal(err)
			}
			if !json.Valid([]byte(s)) {
				t.Fatal("accepted malformed JSON")
			}
		}
	})
}

func TestImplicitResponse(t *testing.T) {
	d := Dispatcher{Handle: func(ctx context.Context, c Call) (Object, *Error) {
		if !c.Respond("Email/set", Object{"destroyed": []string{"1"}}) {
			t.Fatal("missing response")
		}
		if c.ID == "bad" {
			return nil, &Error{Type: "notFound"}
		}
		return Object{}, nil
	}}
	result, p := d.Process(t.Context(), strings.NewReader(`{"using":["urn:ietf:params:jmap:core"],"methodCalls":[["EmailSubmission/set",{},"send"],["EmailSubmission/set",{},"bad"]]}`), "v")
	if p != nil || len(result.Responses) != 3 || result.Responses[1][0] != "Email/set" || result.Responses[1][2] != "send" || result.Responses[2][0] != "error" {
		t.Fatal(result, p)
	}
}

func TestEnvelope(t *testing.T) {
	called := 0
	d := Dispatcher{Capabilities: []string{Mail}, MaxCalls: 2, Handle: func(_ context.Context, c Call) (Object, *Error) {
		called++
		if c.Name == "Email/get" && slices.Contains(c.Using, Mail) {
			return Object{}, nil
		}
		return nil, nil
	}}
	problems := map[string]string{
		`{"using":["urn:ietf:params:jmap:core"],"methodCalls":[["Core/echo",{},"a"]],"methodCalls":[]}`: "notJSON",
		`{"using":["urn:ietf:params:jmap:core"],"using":[],"methodCalls":[]}`:                           "notJSON",
		`{"using":[],"methodCalls":[],"x":1,"x":2}`:                                                     "notJSON",
		`{"using":[],"methodCalls":[]} {}`:                                                              "notJSON",
		`{"using":[],"methodCalls":[],}`:                                                                "notJSON",
		`{"using":[] "methodCalls":[]}`:                                                                 "notJSON",
		"{\"using\":[\"\xff\"],\"methodCalls\":[]}":                                                     "notJSON",
		`{"USING":["urn:ietf:params:jmap:core"],"methodcalls":[]}`:                                      "notRequest",
		`{"using":null,"methodCalls":[]}`:                                                               "notRequest",
		`{"using":[1],"methodCalls":[]}`:                                                                "notRequest",
		`{"using":[],"methodCalls":[],"createdIds":{"a":"not valid"}}`:                                  "notRequest",
		`"text"`: "notRequest",
		`{"using":["urn:example:unknown"],"methodCalls":[]}`:                  "unknownCapability",
		`{"using":[],"methodCalls":[["a",{},"1"],["a",{},"2"],["a",{},"3"]]}`: "limit",
	}
	for body, want := range problems {
		_, p := d.Process(t.Context(), strings.NewReader(body), "s")
		if p == nil || p.Type != "urn:ietf:params:jmap:error:"+want || p.Status != 400 {
			t.Fatalf("%s: %+v", body, p)
		}
	}
	// The core capability is optional. Only its own method depends on it,
	// and without the capability the handler is not asked about it.
	out, p := d.Process(t.Context(), strings.NewReader(` { "using" : ["urn:ietf:params:jmap:mail"] , "other" : {"x":[1]} , "methodCalls" : [ [ "Email/get" , {} , "a" ] , ["Core/echo",{},"b"] ] } `), "s")
	if p != nil || len(out.Responses) != 2 || out.Responses[0][0] != "Email/get" || out.Responses[1][0] != "error" || out.Responses[1][1].(*Error).Type != "unknownMethod" || called != 1 {
		t.Fatal(out, p)
	}
	d.MaxBytes = 4
	if _, p = d.Process(t.Context(), strings.NewReader("{   }"), "s"); p == nil || p.Status != 413 || p.Limit != "maxSizeRequest" {
		t.Fatal(p)
	}
}

func TestReferenceIsolation(t *testing.T) {
	d := Dispatcher{MaxResultBytes: 64, Handle: func(_ context.Context, c Call) (Object, *Error) {
		switch c.Name {
		case "A/query":
			return Object{"ids": []any{"m1", "m2"}, "big": strings.Repeat("x", 100), "typed": []string{"t1"}}, nil
		case "A/change":
			// A handler owns its arguments and may alter them.
			c.Args["ids"].([]any)[0] = "altered"
			c.Args["nested"].(Object)["ids"].([]any)[1] = "altered"
			return Object{}, nil
		}
		return Object{"seen": c.Args["ids"]}, nil
	}}
	req := `{"using":["urn:ietf:params:jmap:core"],"methodCalls":[
 ["A/query",{},"q"],
 ["A/change",{"#ids":{"resultOf":"q","name":"A/query","path":"/ids"},"#nested":{"resultOf":"q","name":"A/query","path":""}},"c"],
 ["A/get",{"#ids":{"resultOf":"q","name":"A/query","path":"/ids"}},"g"],
 ["A/get",{"#ids":{"resultOf":"q","name":"A/query","path":"/typed"}},"t"],
 ["A/get",{"#ids":{"resultOf":"q","name":"A/query","path":"/big"}},"b"]]}`
	out, p := d.Process(t.Context(), strings.NewReader(req), "s")
	if p != nil || len(out.Responses) != 5 {
		t.Fatal(out, p)
	}
	// The whole response exceeds the budget of the second call.
	if out.Responses[1][0] != "error" || out.Responses[4][0] != "error" {
		t.Fatal(out.Responses)
	}
	d.MaxResultBytes = 1024
	out, p = d.Process(t.Context(), strings.NewReader(req), "s")
	if p != nil || out.Responses[1][0] != "A/change" || out.Responses[4][0] != "A/get" {
		t.Fatal(out, p)
	}
	b, _ := json.Marshal(out.Responses)
	if got := string(b); strings.Contains(got, "altered") || !strings.Contains(got, `{"seen":["m1","m2"]},"g"`) || !strings.Contains(got, `{"seen":["t1"]},"t"`) {
		t.Fatal(got)
	}
}

func BenchmarkProcess(b *testing.B) {
	var ids []string
	for i := range 1000 {
		ids = append(ids, `"M`+strings.Repeat("0", 7)+string(rune('0'+i%10))+`"`)
	}
	body := `{"using":["urn:ietf:params:jmap:core"],"methodCalls":[["Email/query",{"ids":[` + strings.Join(ids, ",") + `]},"q"]`
	for i := range 8 {
		body += `,["Email/get",{"#ids":{"resultOf":"q","name":"Email/query","path":"/ids"}},"g` + string(rune('0'+i)) + `"]`
	}
	body += "]}"
	d := Dispatcher{Handle: func(_ context.Context, c Call) (Object, *Error) {
		if c.Name == "Email/query" {
			return Object{"ids": c.Args["ids"]}, nil
		}
		return Object{"list": []any{}}, nil
	}}
	b.ReportAllocs()
	b.SetBytes(int64(len(body)))
	for b.Loop() {
		if _, p := d.Process(context.Background(), strings.NewReader(body), "s"); p != nil {
			b.Fatal(p)
		}
	}
}

// A referenced null stays null, whatever Go value the handler used for it.
func TestReferenceKeepsNull(t *testing.T) {
	d := Dispatcher{Handle: func(_ context.Context, c Call) (Object, *Error) {
		if c.Name == "A/get" {
			return Object{"x": []any(nil), "y": Object(nil), "z": nil, "e": []any{}, "o": Object{},
				"list": []any{Object{"v": []any(nil)}, Object{"v": []any{"a"}}}}, nil
		}
		return nil, nil
	}}
	req := `{"using":["urn:ietf:params:jmap:core"],"methodCalls":[["A/get",{},"a"],
 ["Core/echo",{"#x":{"resultOf":"a","name":"A/get","path":"/x"},"#y":{"resultOf":"a","name":"A/get","path":"/y"},
  "#z":{"resultOf":"a","name":"A/get","path":"/z"},"#e":{"resultOf":"a","name":"A/get","path":"/e"},
  "#o":{"resultOf":"a","name":"A/get","path":"/o"},"#all":{"resultOf":"a","name":"A/get","path":"/list/*/v"}},"b"],
 ["Core/echo",{"#x":{"resultOf":"a","name":"A/get","path":"/x/*"}},"c"],
 ["Core/echo",{"#y":{"resultOf":"a","name":"A/get","path":"/y/k"}},"d"]]}`
	out, p := d.Process(t.Context(), strings.NewReader(req), "s")
	if p != nil || len(out.Responses) != 4 {
		t.Fatal(out, p)
	}
	b, _ := json.Marshal(out.Responses[1][1])
	if got, want := string(b), `{"all":[null,"a"],"e":[],"o":{},"x":null,"y":null,"z":null}`; got != want {
		t.Fatalf("%s, want %s", got, want)
	}
	// Nothing can be reached through a null.
	if out.Responses[2][0] != "error" || out.Responses[3][0] != "error" {
		t.Fatal(out.Responses)
	}
}

func TestReferenceBudgetBoundary(t *testing.T) {
	for _, tc := range []struct {
		value any
		size  int64
	}{
		{true, 4}, {false, 5}, {nil, 4},
		{json.Number(""), 1}, {json.Number("-3.50"), 5},
		{[]any(nil), 4}, {Object(nil), 4}, {[]any{}, 2}, {Object{}, 2},
		{[]any{"id"}, 6}, {[]string{"id"}, 6},
		{Object{"v": "x"}, 9}, {Object{"a": true, "b": false}, 20},
		{[]any{true, []any{"id"}}, 13},
		// String bytes are counted before escaping, in keys and values.
		{Object{"\n": "\""}, 9}, {"é", 4},
	} {
		responses := [][3]any{{"A/get", Object{"v": tc.value}, "a"}}
		for _, limit := range []int64{tc.size, tc.size - 1} {
			args := Object{"#x": Object{"resultOf": "a", "name": "A/get", "path": "/v"}}
			e := references{}.resolve(responses, args, limit)
			if limit == tc.size && e != nil {
				t.Errorf("%#v: limit %d rejected: %v", tc.value, limit, e)
			}
			if limit < tc.size && (e == nil || e.Type != "invalidResultReference") {
				t.Errorf("%#v: limit %d returned %v, want invalidResultReference", tc.value, limit, e)
			}
		}
	}
}

// The budget counts the values put in place of references. It depends on
// neither the Go types of a response nor the order the references are taken.
func TestReferenceBudgetIsStable(t *testing.T) {
	for _, list := range []any{[]any{"id"}, []string{"id"}} {
		d := Dispatcher{MaxResultBytes: 64, Handle: func(_ context.Context, c Call) (Object, *Error) {
			switch c.Name {
			case "A/one":
				return Object{"v": "12345678"}, nil
			case "A/two":
				return Object{"v": list, "extra": strings.Repeat("x", 80)}, nil
			}
			return nil, nil
		}}
		req := `{"using":["urn:ietf:params:jmap:core"],"methodCalls":[["A/one",{},"1"],["A/two",{},"2"],
 ["Core/echo",{"#first":{"resultOf":"1","name":"A/one","path":"/v"},"#second":{"resultOf":"2","name":"A/two","path":"/v"}},"e"]]}`
		for i := 0; i < 200; i++ {
			out, p := d.Process(t.Context(), strings.NewReader(req), "s")
			if p != nil || len(out.Responses) != 3 || out.Responses[2][0] != "Core/echo" {
				t.Fatalf("%T, run %d: %v %v", list, i, out, p)
			}
		}
	}
}
