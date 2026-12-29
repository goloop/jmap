// Package jmap decodes and dispatches bounded JMAP requests. It handles
// method batches and result references. Authentication, account rights,
// storage, and the implementation of each method remain with the caller.
package jmap

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	Core       = "urn:ietf:params:jmap:core"
	Mail       = "urn:ietf:params:jmap:mail"
	Submission = "urn:ietf:params:jmap:submission"
	Quota      = "urn:ietf:params:jmap:quota"
	Blob       = "urn:ietf:params:jmap:blob"
	Vacation   = "urn:ietf:params:jmap:vacationresponse"
)

type Object = map[string]any

// Call represents one invocation after resolving result references.
type Call struct {
	Name string
	Args Object
	ID   string
	// Created maps creation IDs to object IDs. The map is local to a batch.
	Created  map[string]string
	Using    []string
	implicit *[][3]any
}

// Respond adds an implicit method response after this call's own response.
// Use it only inside Handle. A failed call discards its implicit responses.
// At most eight are accepted per call.
func (c Call) Respond(method string, value Object) bool {
	if c.implicit == nil || len(*c.implicit) >= 8 || method == "" || value == nil {
		return false
	}
	*c.implicit = append(*c.implicit, [3]any{method, value, c.ID})
	return true
}

// Resolve converts a creation reference into an object ID. Unknown
// references and invalid IDs return the empty string.
func (c Call) Resolve(id string) string {
	if strings.HasPrefix(id, "#") {
		id = c.Created[id[1:]]
	}
	if !ValidID(id) {
		return ""
	}
	return id
}

// ValidID checks the ASCII Id type used by JMAP.
func ValidID(s string) bool {
	if len(s) == 0 || len(s) > 255 {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// Error is a method-level error. Use short codes from the method contract.
type Error struct {
	Type        string   `json:"type"`
	Description string   `json:"description,omitempty"`
	Properties  []string `json:"properties,omitempty"`
}

// Problem is a request-level problem suitable for application/problem+json.
type Problem struct {
	Type   string `json:"type"`
	Status int    `json:"status"`
	Limit  string `json:"limit,omitempty"`
}

func problem(code string) *Problem {
	return &Problem{Type: "urn:ietf:params:jmap:error:" + code, Status: 400}
}
func limit(name string) *Problem { p := problem("limit"); p.Limit = name; return p }

// Handler returns a JSON object or a method error. Returning both nil signals
// an unsupported method. Do not write credentials into error descriptions.
type Handler func(context.Context, Call) (Object, *Error)

// Dispatcher processes all calls sequentially after validating the envelope.
type Dispatcher struct {
	Capabilities []string
	MaxBytes     int64
	MaxCalls     int
	// MaxResultBytes limits reference expansion across a single call: the
	// values put in place of its references, not the responses they are
	// taken from.
	MaxResultBytes int64
	Handle         Handler
}

type Response struct {
	Responses [][3]any           `json:"methodResponses"`
	State     string             `json:"sessionState"`
	Created   *map[string]string `json:"createdIds,omitempty"`
}

type request struct {
	Using   []string
	Methods [][]json.RawMessage
	Created map[string]string
}

// envelope reads the top-level object in one pass. Property names are
// matched exactly, and a repeated name is rejected as required by I-JSON:
// two parsers must never see two different lists of calls.
func envelope(b []byte) (request, *Problem) {
	var req request
	dec := json.NewDecoder(bytes.NewReader(b))
	first, err := dec.Token()
	if err != nil {
		return req, problem("notJSON")
	}
	if first != json.Delim('{') {
		if json.Valid(b) {
			return req, problem("notRequest")
		}
		return req, problem("notJSON")
	}
	var using, methods, created, mismatch bool
	var others map[string]struct{}
	for dec.More() {
		key, err := dec.Token()
		name, isName := key.(string)
		var raw json.RawMessage
		if err != nil || !isName || dec.Decode(&raw) != nil {
			return req, problem("notJSON")
		}
		var seen *bool
		var into any
		switch name {
		case "using":
			seen, into = &using, &req.Using
		case "methodCalls":
			seen, into = &methods, &req.Methods
		case "createdIds":
			seen, into = &created, &req.Created
		default:
			// A name this package has no use for must still be unique.
			if _, again := others[name]; again {
				return req, problem("notJSON")
			}
			if others == nil {
				others = map[string]struct{}{}
			}
			others[name] = struct{}{}
			continue
		}
		if *seen {
			return req, problem("notJSON")
		}
		*seen = true
		mismatch = mismatch || json.Unmarshal(raw, into) != nil
	}
	if _, err = dec.Token(); err != nil {
		return req, problem("notJSON")
	}
	if _, err = dec.Token(); err != io.EOF {
		return req, problem("notJSON")
	}
	if mismatch || req.Using == nil || req.Methods == nil {
		return req, problem("notRequest")
	}
	return req, nil
}

// Process reads a single JSON envelope. Request errors precede all method
// dispatch. The state value is the session configuration state. A request
// need not name the core capability. Core/echo is answered only when it
// does. Check Call.Using in Handle for every other method.
func (d Dispatcher) Process(ctx context.Context, r io.Reader, state string) (Response, *Problem) {
	if d.MaxBytes <= 0 || d.MaxBytes > 1<<30 {
		d.MaxBytes = 1 << 20
	}
	if d.MaxCalls <= 0 {
		d.MaxCalls = 16
	}
	if d.MaxResultBytes <= 0 {
		d.MaxResultBytes = d.MaxBytes
	}
	b, err := io.ReadAll(io.LimitReader(r, d.MaxBytes+1))
	if int64(len(b)) > d.MaxBytes {
		p := limit("maxSizeRequest")
		p.Status = 413
		return Response{}, p
	}
	if err != nil || !utf8.Valid(b) {
		return Response{}, problem("notJSON")
	}
	req, issue := envelope(b)
	if issue != nil {
		return Response{}, issue
	}
	if len(req.Methods) > d.MaxCalls {
		return Response{}, limit("maxCallsInRequest")
	}
	for _, v := range req.Using {
		if v != Core && !slices.Contains(d.Capabilities, v) {
			return Response{}, problem("unknownCapability")
		}
	}
	core := slices.Contains(req.Using, Core)
	out := Response{State: state, Responses: make([][3]any, 0, len(req.Methods))}
	created := maps.Clone(req.Created)
	if created == nil {
		created = map[string]string{}
	} else {
		for k, v := range created {
			if !ValidID(k) || !ValidID(v) {
				return Response{}, problem("notRequest")
			}
		}
		out.Created = &created
	}
	calls := make([]Call, len(req.Methods))
	for i, v := range req.Methods {
		call := &calls[i]
		if len(v) != 3 || v[0][0] != '"' || v[2][0] != '"' || json.Unmarshal(v[0], &call.Name) != nil || json.Unmarshal(v[2], &call.ID) != nil || v[1][0] != '{' {
			return Response{}, problem("notRequest")
		}
		decoder := json.NewDecoder(bytes.NewReader(v[1]))
		decoder.UseNumber()
		if decoder.Decode(&call.Args) != nil {
			return Response{}, problem("notRequest")
		}
		call.Created = created
		call.Using = req.Using
	}
	refs := references{}
	for _, call := range calls {
		var args Object
		var implicit [][3]any
		call.implicit = &implicit
		issue := refs.resolve(out.Responses, call.Args, d.MaxResultBytes)
		if issue == nil {
			switch {
			case ctx.Err() != nil:
				issue = &Error{Type: "serverUnavailable"}
			case call.Name == "Core/echo":
				// Without the core capability the method does not exist
				// for this request and the handler is not asked.
				if core {
					args = call.Args
				}
			case d.Handle != nil:
				args, issue = d.Handle(ctx, call)
			}
			if args == nil && issue == nil {
				issue = &Error{Type: "unknownMethod"}
			}
		}
		if issue != nil {
			out.Responses = append(out.Responses, [3]any{"error", issue, call.ID})
			continue
		}
		out.Responses = append(out.Responses, [3]any{call.Name, args, call.ID})
		out.Responses = append(out.Responses, implicit...)
	}
	return out, nil
}
