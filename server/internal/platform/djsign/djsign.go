package djsign

import (
	"bytes"
	"compress/zlib"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"slices"
	"strings"
	"time"
)

const base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

var errBad = errors.New("签名对不上")

func SignObject(key, salt string, obj any) (string, error) {
	data, err := json.Marshal(obj)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(data)
	return body + ":" + signature(salt, body, key), nil
}

func UnsignObject(key, salt, signed string, dest any) error {
	body, err := unsign(key, salt, signed)
	if err != nil {
		return err
	}
	return decodeObject(body, dest)
}

func Dumps(key, salt string, obj any) (string, error) {
	data, err := json.Marshal(obj)
	if err != nil {
		return "", err
	}
	stamped := base64.RawURLEncoding.EncodeToString(data) + ":" + b62Encode(time.Now().Unix())
	return stamped + ":" + signature(salt, stamped, key), nil
}

func Loads(key, salt, signed string, dest any) error {
	stamped, err := unsign(key, salt, signed)
	if err != nil {
		return err
	}
	idx := strings.LastIndex(stamped, ":")
	if idx < 0 || !b62Valid(stamped[idx+1:]) {
		return errBad
	}
	return decodeObject(stamped[:idx], dest)
}

func decodeObject(body string, dest any) error {
	comp := strings.HasPrefix(body, ".")
	if comp {
		body = body[1:]
	}
	data, err := base64.RawURLEncoding.DecodeString(body)
	if err != nil {
		return errBad
	}
	if comp {
		r, err := zlib.NewReader(bytes.NewReader(data))
		if err != nil {
			return errBad
		}
		data, err = io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			return errBad
		}
	}
	if json.Unmarshal(data, dest) != nil {
		return errBad
	}
	return nil
}

func unsign(key, salt, signed string) (string, error) {
	idx := strings.LastIndex(signed, ":")
	if idx < 0 || subtle.ConstantTimeCompare([]byte(signed[idx+1:]), []byte(signature(salt, signed[:idx], key))) != 1 {
		return "", errBad
	}
	return signed[:idx], nil
}

func signature(salt, value, key string) string {
	sum := sha256.Sum256([]byte(salt + "signer" + key))
	mac := hmac.New(sha256.New, sum[:])
	_, _ = mac.Write([]byte(value))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func b62Encode(n int64) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for ; n > 0; n /= 62 {
		b = append(b, base62Alphabet[n%62])
	}
	slices.Reverse(b)
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

func b62Valid(s string) bool {
	if s == "" || s == "-" {
		return false
	}
	if s[0] == '-' {
		s = s[1:]
	}
	for _, r := range s {
		if !strings.ContainsRune(base62Alphabet, r) {
			return false
		}
	}
	return true
}
