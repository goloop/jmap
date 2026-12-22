package jmap

import (
	"bytes"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"strings"
	"testing"
)

// RFC 8291 section 5 and Appendix A. These public test inputs must never
// be used to send notifications.
var exampleKeys = PushKeys{
	P256DH: "BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4",
	Auth:   "BTBZMqHH6r4Tts7J_aSIgg",
}

func TestPushExample(t *testing.T) {
	fromBase64 := func(s string) []byte {
		t.Helper()
		b, e := base64.RawURLEncoding.DecodeString(s)
		if e != nil {
			t.Fatal(e)
		}
		return b
	}
	sender, e := ecdh.P256().NewPrivateKey(fromBase64("yfWPiYE-n46HLnH0KqZOF1fJJU3MYrct3AELtAQ-oRw"))
	if e != nil {
		t.Fatal(e)
	}
	salt := [16]byte(fromBase64("DGv6ra1nlYgDCS1FRnbzlw"))
	got, e := exampleKeys.encrypt(fromBase64("V2hlbiBJIGdyb3cgdXAsIEkgd2FudCB0byBiZSBhIHdhdGVybWVsb24"), sender, salt)
	want := fromBase64("DGv6ra1nlYgDCS1FRnbzlwAAEABBBP4z9KsN6nGRTbVYI_c7VJSPQTBtkgcy27ml" +
		"mlMoZIIgDll6e3vCYLocInmYWAmS6TlzAC8wEqKK6PBru3jl7A_yl95bQpu6cVPT" +
		"pK4Mqgkf1CXztLVBSt2Ks3oZwbuwXPXLWyouBWLVWGNWQexSgSxsj_Qulcy4a-fN")
	if e != nil || !bytes.Equal(got, want) {
		t.Fatal("RFC 8291 example", e)
	}
}
func TestPushRequest(t *testing.T) {
	const endpoint = "https://push.example.test/123"
	msg := Object{"@type": "PushVerification", "verificationCode": "verifier"}
	read := func(k *PushKeys) []byte {
		t.Helper()
		req, err := NewPushRequest(t.Context(), endpoint, k, msg, 60)
		if err != nil {
			t.Fatal(err)
		}
		defer req.Body.Close()
		if req.Method != "POST" || req.Header.Get("Content-Type") != "application/json" || req.Header.Get("TTL") != "60" || (req.Header.Get("Content-Encoding") == "aes128gcm") != (k != nil) {
			t.Fatal("headers")
		}
		b, err := io.ReadAll(req.Body)
		if err != nil || int64(len(b)) != req.ContentLength {
			t.Fatal(err)
		}
		return b
	}
	if exampleKeys.Validate() != nil {
		t.Fatal("valid keys")
	}
	padded := PushKeys{exampleKeys.P256DH + "=", exampleKeys.Auth + "=="}
	a, b, plain := read(&exampleKeys), read(&padded), read(nil)
	if bytes.Equal(a[:16], b[:16]) || bytes.Equal(a[21:86], b[21:86]) || len(a) != len(plain)+103 ||
		bytes.Contains(a, []byte("verifier")) || !bytes.Contains(plain, []byte("verifier")) {
		t.Fatal("encryption or framing")
	}
	if text := fmt.Sprintf("%v %#v", padded, padded); strings.Contains(text, exampleKeys.Auth) {
		t.Fatal("secret in log")
	}
	for _, endpoint := range []string{"", "http://host.test", "https:///a", "https://test:password@host.test", "https://host.test/#abc", "https://%gh"} {
		if _, e := NewPushRequest(t.Context(), endpoint, nil, msg, 0); !errors.Is(e, ErrPush) {
			t.Error("invalid URL accepted")
		}
	}
	bad := []PushKeys{{}, {exampleKeys.P256DH, "bad"}, {strings.Repeat("A", 87), exampleKeys.Auth}, {exampleKeys.P256DH, strings.Repeat("A", 21) + "!"}, {exampleKeys.P256DH, strings.Repeat("A", 21) + "\n"}}
	for _, k := range bad {
		if k.Validate() == nil {
			t.Fatal("bad key")
		}
		if _, e := NewPushRequest(t.Context(), endpoint, &k, msg, 0); !errors.Is(e, ErrPush) {
			t.Fatal("bad key accepted")
		}
	}
	if _, e := NewPushRequest(t.Context(), endpoint, &exampleKeys, msg, -1); !errors.Is(e, ErrPush) {
		t.Fatal("TTL")
	}
	if _, e := NewPushRequest(t.Context(), endpoint, nil, Object{}, 0); !errors.Is(e, ErrPush) {
		t.Fatal("payload")
	}
	msg = Object{"@type": "StateChange", "changed": strings.Repeat("x", 4000)}
	if _, e := NewPushRequest(t.Context(), endpoint, &exampleKeys, msg, 0); !errors.Is(e, ErrPush) {
		t.Fatal("body limit")
	}
	msg["changed"] = strings.Repeat("x", 4097)
	if _, e := NewPushRequest(t.Context(), endpoint, nil, msg, 0); !errors.Is(e, ErrPush) {
		t.Fatal("JSON limit")
	}
}
