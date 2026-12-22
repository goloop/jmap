package jmap

import (
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// BlobRange selects octets in a blob (RFC 9404). The zero value selects
// all data. A supplied zero length is different from an absent length.
type BlobRange struct {
	offset, length int64
	limited        bool
}

func octetNumber(raw any) (int64, bool) {
	var n int64
	switch v := raw.(type) {
	case nil:
		return 0, true
	case int64:
		n = v
	case int:
		n = int64(v)
	case json.Number:
		var err error
		n, err = v.Int64()
		if err != nil {
			return 0, false
		}
	case float64:
		n = int64(v)
		if float64(n) != v {
			return 0, false
		}
	default:
		return 0, false
	}
	return n, n >= 0 && n <= 1<<53-1
}

// ParseBlobRange checks the offset and length properties of a Blob/get
// request or an upload source. Unknown properties are ignored.
func ParseBlobRange(v Object) (BlobRange, *Error) {
	offset, ok := octetNumber(v["offset"])
	length, valid := octetNumber(v["length"])
	if !ok || !valid {
		return BlobRange{}, &Error{Type: "invalidArguments"}
	}
	return BlobRange{offset, length, v["length"] != nil}, nil
}

// Bounds returns a half-open range inside a source of the given size.
// Blob/get reports truncation. Blob/upload must reject a truncated range.
func (r BlobRange) Bounds(size int64) (start, end int64, truncated bool) {
	if size < 0 {
		return 0, 0, true
	}
	if r.offset > size {
		return size, size, true
	}
	if !r.limited {
		return r.offset, size, false
	}
	return r.offset, min(size, r.offset+r.length), r.length > size-r.offset
}

// BlobSource represents exactly one valid Blob/upload data source. A
// nonempty BlobID, possibly a creation reference, requires an authorized
// lookup by the caller. Otherwise Data is the decoded inline content.
type BlobSource struct {
	BlobID string
	Range  BlobRange
	Data   []byte
}

// ParseBlobSources decodes the data array of one Blob/upload creation.
// Use with a size-limited Dispatcher. The caller must also bound the total
// assembled size and authorize every referenced object in this account.
func ParseBlobSources(data any, limit int) ([]BlobSource, *Error) {
	if limit == 0 {
		limit = 64
	}
	items, ok := data.([]any)
	invalid := &Error{Type: "invalidProperties", Properties: []string{"data"}}
	if !ok || items == nil || len(items) > limit {
		return nil, invalid
	}
	sources := make([]BlobSource, len(items))
	for i, item := range items {
		v, ok := item.(Object)
		if !ok {
			return nil, invalid
		}
		for k := range v {
			switch k {
			case "data:asText", "data:asBase64", "blobId", "offset", "length":
			default:
				return nil, invalid
			}
		}
		text, encoded, ref := v["data:asText"], v["data:asBase64"], v["blobId"]
		switch {
		case ref != nil:
			id, _ := ref.(string)
			r, e := ParseBlobRange(v)
			if e != nil || text != nil || encoded != nil || !ValidID(strings.TrimPrefix(id, "#")) {
				return nil, invalid
			}
			sources[i] = BlobSource{BlobID: id, Range: r}
		case v["offset"] != nil || v["length"] != nil:
			return nil, invalid
		case text != nil && encoded == nil:
			value, ok := text.(string)
			if !ok || !utf8.ValidString(value) {
				return nil, invalid
			}
			sources[i].Data = []byte(value)
		case encoded != nil && text == nil:
			value, ok := encoded.(string)
			if !ok || strings.ContainsAny(value, "\r\n") {
				return nil, invalid
			}
			b, err := base64.StdEncoding.Strict().DecodeString(value)
			if err != nil {
				return nil, invalid
			}
			sources[i].Data = b
		default:
			return nil, invalid
		}
	}
	return sources, nil
}

// BlobGet describes a validated Blob/get projection. Use ParseBlobGet
// before opening content. The caller controls account and ID validation.
type BlobGet struct {
	Range                                     BlobRange
	auto, text, encoded, size, sha256, sha512 bool
}

// BlobDigests lists the supported digest algorithms, in preference order.
func BlobDigests() []string { return []string{"sha-256", "sha-512"} }

// ParseBlobGet validates properties and range. A missing or null
// properties list requests data and size.
func ParseBlobGet(args Object) (BlobGet, *Error) {
	r, e := ParseBlobRange(args)
	if e != nil {
		return BlobGet{}, e
	}
	g := BlobGet{Range: r}
	props, ok := args["properties"].([]any)
	if args["properties"] == nil {
		g.auto, g.size = true, true
		return g, nil
	}
	if !ok {
		return BlobGet{}, &Error{Type: "invalidArguments"}
	}
	for _, v := range props {
		switch v {
		case "id":
		case "data":
			g.auto = true
		case "data:asText":
			g.text = true
		case "data:asBase64":
			g.encoded = true
		case "digest:sha-256":
			g.sha256 = true
		case "digest:sha-512":
			g.sha512 = true
		case "size":
			g.size = true
		default:
			return BlobGet{}, &Error{Type: "invalidArguments"}
		}
	}
	return g, nil
}

// NeedsData reports whether the selected octets must be read.
func (g BlobGet) NeedsData() bool { return g.auto || g.text || g.encoded || g.sha256 || g.sha512 }

// Result builds one Blob/get row. Pass the size of the complete blob
// and only the bytes selected by Range.Bounds. A metadata-only request
// does not require data. A short read is never reported as a valid range.
func (g BlobGet) Result(id string, size int64, selected []byte) (Object, *Error) {
	start, end, truncated := g.Range.Bounds(size)
	if size < 0 || g.NeedsData() && int64(len(selected)) != end-start {
		return nil, &Error{Type: "serverFail"}
	}
	row := Object{"id": id}
	if g.size {
		row["size"] = size
	}
	if truncated {
		row["isTruncated"] = true
	}
	asBase64 := g.encoded
	if g.auto || g.text {
		if utf8.Valid(selected) {
			row["data:asText"] = string(selected)
		} else {
			row["isEncodingProblem"] = true
			row["data:asText"] = nil
			asBase64 = asBase64 || g.auto
		}
	}
	if asBase64 {
		row["data:asBase64"] = base64.StdEncoding.EncodeToString(selected)
	}
	if g.sha256 {
		sum := sha256.Sum256(selected)
		row["digest:sha-256"] = base64.StdEncoding.EncodeToString(sum[:])
	}
	if g.sha512 {
		sum := sha512.Sum512(selected)
		row["digest:sha-512"] = base64.StdEncoding.EncodeToString(sum[:])
	}
	return row, nil
}
