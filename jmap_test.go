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
