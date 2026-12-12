package crypto

import (
	"bytes"
	"compress/zlib"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"
)

const (
	base62Alphabet = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
	responseLimit  = 1024 * 1024
)

var (
	errBad        = errors.New("密文和当前的 FIELD_ENCRYPTION_KEY 对不上")
	errBadSig     = errors.New("签名对不上")
	bucketPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	regionPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
)

func splitKey(fieldKey string) ([]byte, []byte, error) {
	if fieldKey == "" {
		return nil, nil, errors.New("FIELD_ENCRYPTION_KEY 是空的")
	}
	sum := sha256.Sum256([]byte(fieldKey))
	return sum[:16], sum[16:], nil
}
func pkcs7Pad(b []byte, block int) []byte {
	n := block - len(b)%block
	out := make([]byte, len(b)+n)
	copy(out, b)
	for i := len(b); i < len(out); i++ {
		out[i] = byte(n)
	}
	return out
}
func pkcs7Unpad(b []byte, block int) ([]byte, error) {
	if len(b) == 0 || len(b)%block != 0 {
		return nil, errBad
	}
	n := int(b[len(b)-1])
	if n == 0 || n > block || n > len(b) {
		return nil, errBad
	}
	for _, c := range b[len(b)-n:] {
		if int(c) != n {
			return nil, errBad
		}
	}
	return b[:len(b)-n], nil
}
func newHeader() ([]byte, error) {
	hdr := make([]byte, 25)
	hdr[0] = 0x80
	binary.BigEndian.PutUint64(hdr[1:9], uint64(time.Now().Unix()))
	_, err := rand.Read(hdr[9:])
	return hdr, err
}
func Encrypt(fieldKey, plaintext string) (string, error) {
	if plaintext == "" {
		return "", nil
	}
	signing, enc, err := splitKey(fieldKey)
	if err != nil {
		return "", err
	}
	block, err := aes.NewCipher(enc)
	if err != nil {
		return "", err
	}
	hdr, err := newHeader()
	if err != nil {
		return "", err
	}
	padded := pkcs7Pad([]byte(plaintext), aes.BlockSize)
	buf := append(hdr, make([]byte, len(padded))...)
	cipher.NewCBCEncrypter(block, buf[9:25]).CryptBlocks(buf[25:], padded)
	return base64.URLEncoding.EncodeToString(append(buf, hmacBytes(signing, buf)...)), nil
}
func Decrypt(fieldKey, token string) (string, error) {
	if token == "" {
		return "", nil
	}
	signing, enc, err := splitKey(fieldKey)
	if err != nil {
		return "", err
	}
	raw, err := base64.URLEncoding.DecodeString(token)
	macStart := len(raw) - sha256.Size
	if err != nil || len(raw) < 25+aes.BlockSize+sha256.Size || raw[0] != 0x80 || (macStart-25)%aes.BlockSize != 0 {
		return "", errBad
	}
	if subtle.ConstantTimeCompare(hmacBytes(signing, raw[:macStart]), raw[macStart:]) != 1 {
		return "", errBad
	}
	block, err := aes.NewCipher(enc)
	if err != nil {
		return "", err
	}
	plain := make([]byte, macStart-25)
	cipher.NewCBCDecrypter(block, raw[9:25]).CryptBlocks(plain, raw[25:macStart])
	plain, err = pkcs7Unpad(plain, aes.BlockSize)
	return string(plain), err
}
func createStage(target, pattern string) (*os.File, func(), error) {
	f, err := os.CreateTemp(filepath.Dir(target), pattern)
	if err != nil {
		return nil, nil, err
	}
	cleanup := func() { _ = f.Close(); _ = os.Remove(f.Name()) }
	if err := f.Chmod(0600); err != nil {
		cleanup()
		return nil, nil, err
	}
	return f, cleanup, nil
}
func commitStage(f *os.File, target string) error {
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Rename(f.Name(), target)
}
func EncryptFile(ctx context.Context, key, source, target string) error {
	if key == "" {
		return errors.New("没有设置 BACKUP_ENCRYPTION_KEY，不能上传未加密的备份。")
	}
	signing, enc, err := splitKey(key)
	if err != nil {
		return err
	}
	in, err := os.Open(source)
	if err != nil {
		return err
	}
	defer in.Close()
	if info, err := in.Stat(); err != nil {
		return err
	} else if !info.Mode().IsRegular() {
		return errors.New("备份源不是普通文件。")
	}
	stage, cleanup, err := createStage(target, ".encrypted-*")
	if err != nil {
		return err
	}
	defer cleanup()
	encoder, mac := base64.NewEncoder(base64.URLEncoding, stage), hmac.New(sha256.New, signing)
	w := io.MultiWriter(encoder, mac)
	hdr, err := newHeader()
	if err != nil {
		return err
	}
	if _, err := w.Write(hdr); err != nil {
		return err
	}
	block, err := aes.NewCipher(enc)
	if err != nil {
		return err
	}
	cbc, buf := cipher.NewCBCEncrypter(block, hdr[9:]), make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := io.ReadFull(in, buf)
		if rerr != nil && rerr != io.EOF && rerr != io.ErrUnexpectedEOF {
			return rerr
		}
		if rerr == nil {
			cbc.CryptBlocks(buf, buf)
			if _, err := w.Write(buf); err != nil {
				return err
			}
			continue
		}
		pad := pkcs7Pad(buf[:n], aes.BlockSize)
		cbc.CryptBlocks(pad, pad)
		if _, err := w.Write(pad); err != nil {
			return err
		}
		break
	}
	if _, err := encoder.Write(mac.Sum(nil)); err != nil {
		return err
	}
	if err := encoder.Close(); err != nil {
		return err
	}
	return commitStage(stage, target)
}
func DecryptFile(ctx context.Context, key, source, target string) error {
	if key == "" {
		return errors.New("没有设置 BACKUP_ENCRYPTION_KEY，无法解密备份。")
	}
	signing, enc, err := splitKey(key)
	if err != nil {
		return err
	}
	tok, err := os.Open(source)
	if err != nil {
		return err
	}
	defer tok.Close()
	raw, cleanRaw, err := createStage(target, ".fernet-ciphertext-*")
	if err != nil {
		return err
	}
	defer cleanRaw()
	rd, buf := base64.NewDecoder(base64.URLEncoding, tok), make([]byte, 64*1024)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := rd.Read(buf)
		if n > 0 {
			if _, err := raw.Write(buf[:n]); err != nil {
				return err
			}
		}
		if rerr == io.EOF {
			break
		} else if rerr != nil {
			return errBad
		}
	}
	size, err := raw.Seek(0, io.SeekCurrent)
	if err != nil {
		return err
	}
	if size < 73 || (size-25-sha256.Size)%aes.BlockSize != 0 {
		return errBad
	}
	if _, err := raw.Seek(0, io.SeekStart); err != nil {
		return err
	}
	mac, sig, hdr := hmac.New(sha256.New, signing), make([]byte, sha256.Size), make([]byte, 25)
	if _, err := io.CopyN(mac, raw, size-sha256.Size); err != nil {
		return errBad
	}
	if _, err := io.ReadFull(raw, sig); err != nil || subtle.ConstantTimeCompare(mac.Sum(nil), sig) != 1 {
		return errBad
	}
	if _, err := raw.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if _, err := io.ReadFull(raw, hdr); err != nil || hdr[0] != 0x80 {
		return errBad
	}
	block, err := aes.NewCipher(enc)
	if err != nil {
		return err
	}
	cbc := cipher.NewCBCDecrypter(block, hdr[9:])
	plain, cleanPlain, err := createStage(target, ".decrypted-*")
	if err != nil {
		return err
	}
	defer cleanPlain()
	for rem := size - 25 - sha256.Size; rem > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		cnt := min(int64(len(buf)), rem)
		chunk := buf[:int(cnt)]
		if _, err := io.ReadFull(raw, chunk); err != nil {
			return errBad
		}
		cbc.CryptBlocks(chunk, chunk)
		if rem -= cnt; rem == 0 {
			if chunk, err = pkcs7Unpad(chunk, aes.BlockSize); err != nil {
				return errBad
			}
		}
		if _, err := plain.Write(chunk); err != nil {
			return err
		}
	}
	return commitStage(plain, target)
}

func SignObject(key, salt string, obj any) (string, error) {
	data, err := json.Marshal(obj)
	if err != nil {
		return "", err
	}
	body := base64.RawURLEncoding.EncodeToString(data)
	return body + ":" + djSig(salt, body, key), nil
}
func UnsignObject(key, salt, signed string, dest any) error {
	body, err := djUnsign(key, salt, signed)
	if err != nil {
		return err
	}
	return djDecode(body, dest)
}
func Dumps(key, salt string, obj any) (string, error) {
	data, err := json.Marshal(obj)
	if err != nil {
		return "", err
	}
	stamped := base64.RawURLEncoding.EncodeToString(data) + ":" + b62Encode(time.Now().Unix())
	return stamped + ":" + djSig(salt, stamped, key), nil
}
func Loads(key, salt, signed string, dest any) error {
	stamped, err := djUnsign(key, salt, signed)
	if err != nil {
		return err
	}
	idx := strings.LastIndex(stamped, ":")
	if idx < 0 || !b62Valid(stamped[idx+1:]) {
		return errBadSig
	}
	return djDecode(stamped[:idx], dest)
}
func djDecode(body string, dest any) error {
	comp := strings.HasPrefix(body, ".")
	data, err := base64.RawURLEncoding.DecodeString(strings.TrimPrefix(body, "."))
	if err == nil && comp {
		if r, rerr := zlib.NewReader(bytes.NewReader(data)); rerr != nil {
			err = rerr
		} else {
			data, err = io.ReadAll(r)
			_ = r.Close()
		}
	}
	if err != nil || json.Unmarshal(data, dest) != nil {
		return errBadSig
	}
	return nil
}
func djUnsign(key, salt, signed string) (string, error) {
	idx := strings.LastIndex(signed, ":")
	if idx < 0 || subtle.ConstantTimeCompare([]byte(signed[idx+1:]), []byte(djSig(salt, signed[:idx], key))) != 1 {
		return "", errBadSig
	}
	return signed[:idx], nil
}
func djSig(salt, value, key string) string {
	sum := sha256.Sum256([]byte(salt + "signer" + key))
	return base64.RawURLEncoding.EncodeToString(hmacBytes(sum[:], []byte(value)))
}
func b62Encode(n int64) string {
	if n == 0 {
		return "0"
	}
	neg, b := n < 0, []byte(nil)
	if neg {
		n = -n
	}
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
	s = strings.TrimPrefix(s, "-")
	for _, r := range s {
		if !strings.ContainsRune(base62Alphabet, r) {
			return false
		}
	}
	return s != ""
}

type (
	StorageConfig struct{ Endpoint, Region, Bucket, AccessKeyID, SecretAccessKey, Prefix string }
	StorageClient struct {
		config   StorageConfig
		endpoint *url.URL
		http     *http.Client
		now      func() time.Time
	}
	StorageError struct {
		Status int
		Code   string
	}
	StorageObject struct {
		Key          string    `xml:"Key"`
		LastModified time.Time `xml:"LastModified"`
		Size         int64     `xml:"Size"`
	}
	StoragePage struct {
		Items []StorageObject
		Next  string
	}
)

func (e *StorageError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("对象存储返回 %d（%s）。", e.Status, e.Code)
	}
	return fmt.Sprintf("对象存储返回 %d。", e.Status)
}
func NewStorage(cfg StorageConfig, tr http.RoundTripper) (*StorageClient, error) {
	ep, err := url.Parse(strings.TrimSpace(cfg.Endpoint))
	if cfg.Region == "" {
		cfg.Region = "auto"
	}
	for _, c := range []struct {
		bad bool
		msg string
	}{{err != nil || ep.Scheme != "https" || ep.Hostname() == "" || ep.User != nil || ep.RawQuery != "" || ep.Fragment != "", "对象存储地址必须是有效的 HTTPS 地址。"}, {ep != nil && ep.Path != "" && ep.Path != "/", "对象存储地址不能带路径，请把目录填在路径前缀中。"}, {!bucketPattern.MatchString(cfg.Bucket), "存储桶名称无效。"}, {!regionPattern.MatchString(cfg.Region), "对象存储区域无效。"}, {cfg.AccessKeyID == "" || cfg.SecretAccessKey == "", "请先保存对象存储的访问密钥。"}, {strings.ContainsAny(cfg.AccessKeyID+cfg.SecretAccessKey, "\r\n"), "访问密钥包含无效字符。"}} {
		if c.bad {
			return nil, errors.New(c.msg)
		}
	}
	if cfg.Prefix, err = NormalizeStoragePrefix(cfg.Prefix); err != nil {
		return nil, err
	}
	if tr == nil {
		tr = &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConns: 2, IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 30 * time.Second}
	}
	return &StorageClient{config: cfg, endpoint: ep, now: time.Now, http: &http.Client{Transport: tr, Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}, nil
}
func NormalizeStoragePrefix(prefix string) (string, error) {
	prefix = strings.TrimSpace(strings.TrimPrefix(prefix, "/"))
	if len(prefix) > 128 || strings.ContainsAny(prefix, "\\\r\n\x00") {
		return "", errors.New("路径前缀无效。")
	}
	if slices.ContainsFunc(strings.Split(prefix, "/"), func(p string) bool { return p == "." || p == ".." }) {
		return "", errors.New("路径前缀不能包含上级目录。")
	}
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix, nil
}
func sha256Hex(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func hmacBytes(key, data []byte) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write(data)
	return h.Sum(nil)
}
func hmacStr(key []byte, v string) []byte { return hmacBytes(key, []byte(v)) }
func uriEncode(v string, slash bool) string {
	const d = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("-_.~", rune(c)) || slash && c == '/' {
			b.WriteByte(c)
		} else {
			b.Write([]byte{'%', d[c>>4], d[c&15]})
		}
	}
	return b.String()
}
func (c *StorageClient) sign(req *http.Request, payload string) {
	now := c.now().UTC()
	day, stamp := now.Format("20060102"), now.Format("20060102T150405Z")
	req.Header.Set("x-amz-date", stamp)
	req.Header.Set("x-amz-content-sha256", payload)
	headers, signed := "host:"+req.URL.Host+"\nx-amz-content-sha256:"+payload+"\nx-amz-date:"+stamp+"\n", "host;x-amz-content-sha256;x-amz-date"
	canonical := strings.Join([]string{req.Method, req.URL.EscapedPath(), req.URL.RawQuery, headers, signed, payload}, "\n")
	scope := day + "/" + c.config.Region + "/s3/aws4_request"
	key := hmacStr(hmacStr(hmacStr(hmacStr([]byte("AWS4"+c.config.SecretAccessKey), day), c.config.Region), "s3"), "aws4_request")
	sig := hex.EncodeToString(hmacStr(key, "AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+sha256Hex([]byte(canonical))))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.config.AccessKeyID+"/"+scope+", SignedHeaders="+signed+", Signature="+sig)
}
func (c *StorageClient) request(ctx context.Context, method, key string, query url.Values, body io.Reader, size int64, payloadHash string) (*http.Response, error) {
	if strings.ContainsRune(key, 0) {
		return nil, errors.New("对象名称无效。")
	}
	addr := *c.endpoint
	addr.Path = "/" + c.config.Bucket
	if key != "" {
		addr.Path += "/" + key
	}
	addr.RawPath = uriEncode(addr.Path, true)
	var pairs []string
	for k, list := range query {
		for _, v := range list {
			pairs = append(pairs, uriEncode(k, false)+"="+uriEncode(v, false))
		}
	}
	sort.Strings(pairs)
	addr.RawQuery = strings.Join(pairs, "&")
	req, err := http.NewRequestWithContext(ctx, method, addr.String(), body)
	if err != nil {
		return nil, errors.New("无法创建对象存储请求。")
	}
	req.ContentLength = size
	c.sign(req, payloadHash)
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("无法连接对象存储，请检查地址和网络。")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		var b struct {
			Code string `xml:"Code"`
		}
		_ = xml.Unmarshal(raw, &b)
		switch b.Code {
		case "AccessDenied", "NoSuchBucket", "NoSuchKey", "InvalidAccessKeyId", "SignatureDoesNotMatch", "RequestTimeTooSkewed", "AuthorizationHeaderMalformed", "ExpiredToken", "InvalidToken", "SlowDown", "InternalError", "ServiceUnavailable", "AccountProblem", "BadDigest", "NoSuchUpload", "InvalidArgument":
		default:
			b.Code = ""
		}
		return nil, &StorageError{Status: resp.StatusCode, Code: b.Code}
	}
	return resp, nil
}
func discardBody(resp *http.Response, err error) error {
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, responseLimit))
	return nil
}
func (c *StorageClient) Put(ctx context.Context, key string, data []byte) error {
	return discardBody(c.request(ctx, http.MethodPut, key, nil, bytes.NewReader(data), int64(len(data)), sha256Hex(data)))
}
func (c *StorageClient) PutFile(ctx context.Context, key string, file io.ReadSeeker, size int64) error {
	if size < 0 {
		return errors.New("备份文件大小无效。")
	}
	dg := sha256.New()
	if n, err := io.Copy(dg, file); err != nil || n != size {
		return errors.New("无法完整读取备份文件。")
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return err
	}
	return discardBody(c.request(ctx, http.MethodPut, key, nil, file, size, hex.EncodeToString(dg.Sum(nil))))
}
func (c *StorageClient) Get(ctx context.Context, key string, limit int64) ([]byte, error) {
	resp, err := c.request(ctx, http.MethodGet, key, nil, nil, 0, sha256Hex(nil))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if limit < 1 {
		limit = responseLimit
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err == nil && int64(len(data)) > limit {
		return nil, errors.New("对象存储响应过大。")
	}
	return data, err
}
func (c *StorageClient) Delete(ctx context.Context, key string) error {
	return discardBody(c.request(ctx, http.MethodDelete, key, nil, nil, 0, sha256Hex(nil)))
}
func (c *StorageClient) List(ctx context.Context, prefix, token string) (StoragePage, error) {
	q := url.Values{"list-type": {"2"}, "prefix": {prefix}, "max-keys": {"1000"}}
	if token != "" {
		q.Set("continuation-token", token)
	}
	resp, err := c.request(ctx, http.MethodGet, "", q, nil, 0, sha256Hex(nil))
	if err != nil {
		return StoragePage{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*responseLimit+1))
	if err != nil || len(raw) > 4*responseLimit {
		if err != nil {
			return StoragePage{}, err
		}
		return StoragePage{}, errors.New("对象列表响应过大。")
	}
	var res struct {
		Items     []StorageObject `xml:"Contents"`
		Next      string          `xml:"NextContinuationToken"`
		Truncated bool            `xml:"IsTruncated"`
	}
	if xml.Unmarshal(raw, &res) != nil || (res.Truncated && res.Next == "") {
		if res.Truncated && res.Next == "" {
			return StoragePage{}, errors.New("对象存储分页标识缺失。")
		}
		return StoragePage{}, errors.New("对象存储列表格式无效。")
	}
	return StoragePage{Items: res.Items, Next: res.Next}, nil
}
func (c *StorageClient) Probe(ctx context.Context) error {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return err
	}
	key, data := c.config.Prefix+".sjtuow-storage-test-"+hex.EncodeToString(nonce), []byte("SJTU-OW object storage test "+hex.EncodeToString(nonce)+"\n")
	if err := c.Put(ctx, key, data); err != nil {
		return err
	}
	read, readErr := c.Get(ctx, key, 1024)
	cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
	defer cancel()
	if delErr := c.Delete(cctx, key); delErr != nil {
		return fmt.Errorf("测试文件已写入，但删除失败：%w", delErr)
	}
	if readErr != nil {
		return readErr
	}
	if !bytes.Equal(read, data) {
		return errors.New("测试文件读取内容与写入内容不一致。")
	}
	return nil
}
