package jmap

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

func (r Response) resolve(args Object, maxBytes int64) *Error {
	invalid := &Error{Type: "invalidResultReference"}
	// Iterating over a snapshot prevents a resolved value from introducing a
	// second reference. Decode each response only once per method.
	var keys []string
	for k := range args {
		if strings.HasPrefix(k, "#") {
			keys = append(keys, k)
		}
	}
	if len(keys) > 128 {
		return invalid
	}
	cache := map[int]any{}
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
		for i, response := range r.Responses {
			if response[2] != id {
				continue
			}
			if response[0] != name {
				return invalid
			}
			data, ok := cache[i]
			if !ok {
				b, e := json.Marshal(response[1])
				if e != nil || int64(len(b)) > maxBytes {
					return invalid
				}
				dec := json.NewDecoder(bytes.NewReader(b))
				dec.UseNumber()
				if e = dec.Decode(&data); e != nil {
					return invalid
				}
				cache[i] = data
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
			v, err := json.Marshal(value)
			if err != nil || int64(len(v)) > maxBytes {
				return invalid
			}
			maxBytes -= int64(len(v))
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
		if p == "*" {
			values := []any{}
			for _, item := range o {
				x, ok := pointer(item, parts[1:])
				if !ok {
					return nil, false
				}
				if list, ok := x.([]any); ok {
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
