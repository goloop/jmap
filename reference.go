package jmap

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

// references remembers the generic JSON form of each earlier response
// for one request, so that a batch reading one result many times decodes
// it once.
type references map[int]any

// generic reports whether v already consists only of the types a JSON
// decoder produces, and may therefore be walked without a round trip.
func generic(v any) bool {
	switch x := v.(type) {
	case nil, string, bool, json.Number:
		return true
	case Object:
		for _, item := range x {
			if !generic(item) {
				return false
			}
		}
		return true
	case []any:
		for _, item := range x {
			if !generic(item) {
				return false
			}
		}
		return true
	}
	return false
}

// clone copies generic JSON data, so that a later call cannot alter an
// earlier response through its own arguments. It subtracts the encoded
// size, without string escapes, from the remaining budget. A nil object or
// list encodes as null and is copied as null, not as an empty container.
func clone(v any, budget *int64) any {
	switch x := v.(type) {
	case string:
		*budget -= int64(len(x)) + 2
	case json.Number:
		// The zero value of json.Number encodes as 0.
		*budget -= int64(max(1, len(x)))
	case Object:
		if x == nil {
			*budget -= 4
			return nil
		}
		*budget -= 2 + int64(max(0, len(x)-1)) // braces and commas
		if *budget < 0 {
			return nil
		}
		out := make(Object, len(x))
		for k, item := range x {
			*budget -= int64(len(k)) + 3 // key, quotes and colon
			if *budget < 0 {
				return nil
			}
			out[k] = clone(item, budget)
		}
		return out
	case []any:
		if x == nil {
			*budget -= 4
			return nil
		}
		*budget -= 2 + int64(max(0, len(x)-1)) // brackets and commas
		if *budget < 0 {
			return nil
		}
		out := make([]any, len(x))
		for i, item := range x {
			out[i] = clone(item, budget)
			if *budget < 0 {
				return nil
			}
		}
		return out
	case nil:
		*budget -= 4
	case bool:
		if x {
			*budget -= 4
		} else {
			*budget -= 5
		}
	}
	return v
}

// data returns the generic form of an earlier response. The response is
// the handler's own and is encoded in full for the reply anyway, so its
// size is not charged to the expansion budget: only the referenced value is.
func (r references) data(i int, response any) (any, bool) {
	if data, ok := r[i]; ok {
		return data, true
	}
	data := response
	if !generic(response) {
		b, e := json.Marshal(response)
		if e != nil {
			return nil, false
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		if dec.Decode(&data) != nil {
			return nil, false
		}
	}
	r[i] = data
	return data, true
}

func (r references) resolve(responses [][3]any, args Object, maxBytes int64) *Error {
	invalid := &Error{Type: "invalidResultReference"}
	// Iterating over a snapshot prevents a resolved value from introducing a
	// second reference.
	var keys []string
	for k := range args {
		if strings.HasPrefix(k, "#") {
			keys = append(keys, k)
		}
	}
	if len(keys) > 128 {
		return invalid
	}
	for _, k := range keys {
		if _, conflict := args[k[1:]]; conflict {
			return &Error{Type: "invalidArguments"}
		}
		ref, ok := args[k].(Object)
		if !ok {
			return invalid
		}
		id, okID := ref["resultOf"].(string)
		name, okName := ref["name"].(string)
		path, okPath := ref["path"].(string)
		if !okID || !okName || !okPath || len(path) > 2048 || strings.Count(path, "/") > 64 {
			return invalid
		}
		found := false
		for i, response := range responses {
			if response[2] != id {
				continue
			}
			if response[0] != name {
				return invalid
			}
			data, ok := r.data(i, response[1])
			if !ok {
				return invalid
			}
			var parts []string
			if path != "" {
				if path[0] != '/' {
					return invalid
				}
				parts = strings.Split(path[1:], "/")
			}
			value, ok := pointer(data, parts)
			if !ok {
				return invalid
			}
			value = clone(value, &maxBytes)
			if maxBytes < 0 {
				return invalid
			}
			args[k[1:]] = value
			delete(args, k)
			found = true
			break
		}
		if !found {
			return invalid
		}
	}
	return nil
}

func pointer(v any, parts []string) (any, bool) {
	if len(parts) == 0 {
		return v, true
	}
	p := parts[0]
	switch o := v.(type) {
	case Object:
		if o == nil {
			return nil, false
		}
		for i := 0; i < len(p); i++ {
			if p[i] == '~' {
				i++
				if i == len(p) || p[i] != '0' && p[i] != '1' {
					return nil, false
				}
			}
		}
		k := strings.ReplaceAll(strings.ReplaceAll(p, "~1", "/"), "~0", "~")
		x, ok := o[k]
		if !ok {
			return nil, false
		}
		return pointer(x, parts[1:])
	case []any:
		if o == nil {
			return nil, false
		}
		if p == "*" {
			values := []any{}
			for _, item := range o {
				x, ok := pointer(item, parts[1:])
				if !ok {
					return nil, false
				}
				if list, ok := x.([]any); ok && list != nil {
					values = append(values, list...)
				} else {
					values = append(values, x)
				}
			}
			return values, true
		}
		i, e := strconv.Atoi(p)
		if e != nil || i < 0 || i >= len(o) || strconv.Itoa(i) != p {
			return nil, false
		}
		return pointer(o[i], parts[1:])
	}
	return nil, false
}
