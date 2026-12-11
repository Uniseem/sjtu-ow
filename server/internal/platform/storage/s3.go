package storage

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"
)

const responseLimit = 1024 * 1024

var (
	bucketPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,62}$`)
	regionPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
)

type (
	Config struct {
		Endpoint, Region, Bucket, AccessKeyID, SecretAccessKey, Prefix string
	}
	Client struct {
		config   Config
		endpoint *url.URL
		http     *http.Client
		now      func() time.Time
	}
	RemoteError struct {
		Status int
		Code   string
	}
	Object struct {
		Key          string    `xml:"Key"`
		LastModified time.Time `xml:"LastModified"`
		Size         int64     `xml:"Size"`
	}
	ObjectPage struct {
		Items []Object
		Next  string
	}
)

func (e *RemoteError) Error() string {
	if e.Code != "" {
		return fmt.Sprintf("对象存储返回 %d（%s）。", e.Status, e.Code)
	}
	return fmt.Sprintf("对象存储返回 %d。", e.Status)
}

func New(cfg Config, tr http.RoundTripper) (*Client, error) {
	ep, err := url.Parse(strings.TrimSpace(cfg.Endpoint))
	if err != nil || ep.Scheme != "https" || ep.Hostname() == "" || ep.User != nil || ep.RawQuery != "" || ep.Fragment != "" {
		return nil, errors.New("对象存储地址必须是有效的 HTTPS 地址。")
	}
	if ep.Path != "" && ep.Path != "/" {
		return nil, errors.New("对象存储地址不能带路径，请把目录填在路径前缀中。")
	}
	if !bucketPattern.MatchString(cfg.Bucket) {
		return nil, errors.New("存储桶名称无效。")
	}
	if cfg.Region == "" {
		cfg.Region = "auto"
	}
	if !regionPattern.MatchString(cfg.Region) {
		return nil, errors.New("对象存储区域无效。")
	}
	if cfg.AccessKeyID == "" || cfg.SecretAccessKey == "" {
		return nil, errors.New("请先保存对象存储的访问密钥。")
	}
	if strings.ContainsAny(cfg.AccessKeyID+cfg.SecretAccessKey, "\r\n") {
		return nil, errors.New("访问密钥包含无效字符。")
	}
	if cfg.Prefix, err = NormalizePrefix(cfg.Prefix); err != nil {
		return nil, err
	}
	if tr == nil {
		tr = &http.Transport{Proxy: http.ProxyFromEnvironment, MaxIdleConns: 2, IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 10 * time.Second, ResponseHeaderTimeout: 30 * time.Second}
	}
	return &Client{
		config: cfg, endpoint: ep, now: time.Now,
		http: &http.Client{Transport: tr, Timeout: 2 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }},
	}, nil
}

func NormalizePrefix(prefix string) (string, error) {
	prefix = strings.TrimSpace(strings.TrimPrefix(prefix, "/"))
	if len(prefix) > 128 || strings.ContainsAny(prefix, "\\\r\n\x00") {
		return "", errors.New("路径前缀无效。")
	}
	for _, p := range strings.Split(prefix, "/") {
		if p == "." || p == ".." {
			return "", errors.New("路径前缀不能包含上级目录。")
		}
	}
	if prefix != "" && !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix, nil
}

func hash(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
func mac(key []byte, v string) []byte {
	h := hmac.New(sha256.New, key)
	_, _ = h.Write([]byte(v))
	return h.Sum(nil)
}

func uriEncode(v string, slash bool) string {
	const d = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || strings.ContainsRune("-_.~", rune(c)) || slash && c == '/' {
			b.WriteByte(c)
		} else {
			b.WriteByte('%')
			b.WriteByte(d[c>>4])
			b.WriteByte(d[c&15])
		}
	}
	return b.String()
}

func (c *Client) sign(req *http.Request, payload string) {
	now := c.now().UTC()
	day, stamp := now.Format("20060102"), now.Format("20060102T150405Z")
	req.Header.Set("x-amz-date", stamp)
	req.Header.Set("x-amz-content-sha256", payload)
	headers := "host:" + req.URL.Host + "\nx-amz-content-sha256:" + payload + "\nx-amz-date:" + stamp + "\n"
	signed := "host;x-amz-content-sha256;x-amz-date"
	canonical := strings.Join([]string{req.Method, req.URL.EscapedPath(), req.URL.RawQuery, headers, signed, payload}, "\n")
	scope := day + "/" + c.config.Region + "/s3/aws4_request"
	key := mac(mac(mac(mac([]byte("AWS4"+c.config.SecretAccessKey), day), c.config.Region), "s3"), "aws4_request")
	sig := hex.EncodeToString(mac(key, "AWS4-HMAC-SHA256\n"+stamp+"\n"+scope+"\n"+hash([]byte(canonical))))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+c.config.AccessKeyID+"/"+scope+", SignedHeaders="+signed+", Signature="+sig)
}

func (c *Client) request(ctx context.Context, method, key string, query url.Values, body io.Reader, size int64, payloadHash string) (*http.Response, error) {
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
		return nil, &RemoteError{Status: resp.StatusCode, Code: b.Code}
	}
	return resp, nil
}

func (c *Client) Put(ctx context.Context, key string, data []byte) error {
	resp, err := c.request(ctx, http.MethodPut, key, nil, bytes.NewReader(data), int64(len(data)), hash(data))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, responseLimit))
	return nil
}

func (c *Client) PutFile(ctx context.Context, key string, file io.ReadSeeker, size int64) error {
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
	resp, err := c.request(ctx, http.MethodPut, key, nil, file, size, hex.EncodeToString(dg.Sum(nil)))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, responseLimit))
	return nil
}

func (c *Client) Get(ctx context.Context, key string, limit int64) ([]byte, error) {
	resp, err := c.request(ctx, http.MethodGet, key, nil, nil, 0, hash(nil))
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if limit < 1 {
		limit = responseLimit
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("对象存储响应过大。")
	}
	return data, nil
}

func (c *Client) Delete(ctx context.Context, key string) error {
	resp, err := c.request(ctx, http.MethodDelete, key, nil, nil, 0, hash(nil))
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, responseLimit))
	return nil
}

func (c *Client) List(ctx context.Context, prefix, token string) (ObjectPage, error) {
	q := url.Values{"list-type": {"2"}, "prefix": {prefix}, "max-keys": {"1000"}}
	if token != "" {
		q.Set("continuation-token", token)
	}
	resp, err := c.request(ctx, http.MethodGet, "", q, nil, 0, hash(nil))
	if err != nil {
		return ObjectPage{}, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4*responseLimit+1))
	if err != nil {
		return ObjectPage{}, err
	}
	if len(raw) > 4*responseLimit {
		return ObjectPage{}, errors.New("对象列表响应过大。")
	}
	var res struct {
		Items     []Object `xml:"Contents"`
		Next      string   `xml:"NextContinuationToken"`
		Truncated bool     `xml:"IsTruncated"`
	}
	if xml.Unmarshal(raw, &res) != nil {
		return ObjectPage{}, errors.New("对象存储列表格式无效。")
	}
	if res.Truncated && res.Next == "" {
		return ObjectPage{}, errors.New("对象存储分页标识缺失。")
	}
	return ObjectPage{Items: res.Items, Next: res.Next}, nil
}

func (c *Client) Probe(ctx context.Context) error {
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
