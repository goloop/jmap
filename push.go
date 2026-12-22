package jmap

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ErrPush rejects an invalid subscription, payload or message lifetime.
// Errors never contain the push endpoint, key material or verification code.
var ErrPush = errors.New("jmap: invalid push notification")

// PushKeys are the immutable, base64url-encoded RFC 8291 recipient material.
// Auth is a secret. Neither property may be returned by PushSubscription/get.
type PushKeys struct {
	P256DH string `json:"p256dh"`
	Auth   string `json:"auth"`
}

func (PushKeys) String() string   { return "[push keys]" }
func (PushKeys) GoString() string { return "[push keys]" }

func pushKey(v string, size int) ([]byte, error) {
	enc := base64.RawURLEncoding.Strict()
	if strings.HasSuffix(v, "=") {
		enc = base64.URLEncoding.Strict()
	}
	if len(v) != enc.EncodedLen(size) || strings.ContainsAny(v, "\r\n") {
		return nil, ErrPush
	}
	b, e := enc.DecodeString(v)
	if e != nil || len(b) != size {
		return nil, ErrPush
	}
	return b, nil
}

func (k PushKeys) parse() (*ecdh.PublicKey, []byte, error) {
	b, err := pushKey(k.P256DH, 65)
	if err != nil {
		return nil, nil, err
	}
	ua, err := ecdh.P256().NewPublicKey(b)
	if err != nil {
		return nil, nil, ErrPush
	}
	secret, err := pushKey(k.Auth, 16)
	return ua, secret, err
}

// Validate checks the P-256 public key and the authentication secret length.
func (k PushKeys) Validate() error {
	_, secret, err := k.parse()
	clear(secret)
	return err
}

// NewPushRequest prepares a JMAP PushVerification or StateChange POST.
// A nil keys argument sends plain JSON over HTTPS. A non-nil one requires
// encryption and never falls back to plain JSON. The lifetime is in seconds.
// The caller must restrict network destinations and disallow redirects,
// perform verification, enforce rate limits and manage credentials.
func NewPushRequest(ctx context.Context, endpoint string, keys *PushKeys, data Object, ttl int) (*http.Request, error) {
	kind, _ := data["@type"].(string)
	if ctx == nil || ttl < 0 || ttl > 2147483647 || kind != "PushVerification" && kind != "StateChange" {
		return nil, ErrPush
	}
	uri, err := url.Parse(endpoint)
	if err != nil || !strings.HasPrefix(endpoint, "https://") || uri.Hostname() == "" || uri.User != nil || strings.Contains(endpoint, "#") {
		return nil, ErrPush
	}
	payload, err := json.Marshal(data)
	if err != nil || len(payload) > 4096 {
		return nil, ErrPush
	}
	if keys != nil {
		defer clear(payload)
		if len(payload) > 3993 {
			return nil, ErrPush
		}
		sender, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			return nil, err
		}
		var salt [16]byte
		if _, err = rand.Read(salt[:]); err != nil {
			return nil, err
		}
		payload, err = keys.encrypt(payload, sender, salt)
		if err != nil {
			return nil, err
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, ErrPush
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("TTL", strconv.Itoa(ttl))
	if keys != nil {
		req.Header.Set("Content-Encoding", "aes128gcm")
	}
	return req, nil
}

// encrypt produces one final record with a fresh application server key
// and salt. See RFC 8291 sections 3 and 4, RFC 8188 section 2.
func (k PushKeys) encrypt(data []byte, sender *ecdh.PrivateKey, salt [16]byte) ([]byte, error) {
	ua, auth, err := k.parse()
	if err != nil {
		return nil, err
	}
	defer clear(auth)
	shared, err := sender.ECDH(ua)
	if err != nil {
		return nil, ErrPush
	}
	defer clear(shared)
	pub := sender.PublicKey().Bytes()
	info := "WebPush: info\x00" + string(ua.Bytes()) + string(pub)
	ikm, err := hkdf.Key(sha256.New, shared, auth, info, 32)
	if err != nil {
		return nil, err
	}
	defer clear(ikm)
	key, err := hkdf.Key(sha256.New, ikm, salt[:], "Content-Encoding: aes128gcm\x00", 16)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	nonce, err := hkdf.Key(sha256.New, ikm, salt[:], "Content-Encoding: nonce\x00", 12)
	if err != nil {
		return nil, err
	}
	defer clear(nonce)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}
	record := make([]byte, len(data)+1)
	defer clear(record)
	copy(record, data)
	record[len(data)] = 2
	header := binary.BigEndian.AppendUint32(salt[:], 4096)
	header = append(header, byte(len(pub)))
	header = append(header, pub...)
	return aead.Seal(header, nonce, record, nil), nil
}
