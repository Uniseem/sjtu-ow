package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	SiteURL             string
	SigningKey          string
	FieldEncryptionKey  string
	BackupEncryptionKey string
	DataDir             string
	MediaDir            string
	AssetsDir           string
	TrustedProxies      []*net.IPNet
	EmailAllowlist      []string
	TestEnvironment     bool
	Prod                bool
	APIInternalURL      string
}

func FromEnv() (*Config, error) { return Load(os.Getenv) }

func Load(getenv func(string) string) (*Config, error) {
	c := &Config{}
	var missing []string
	need := func(name string) string {
		v := strings.TrimSpace(getenv(name))
		if v == "" {
			missing = append(missing, name)
		}
		return v
	}
	siteURL := need("SITE_URL")
	c.SigningKey, c.FieldEncryptionKey = need("SIGNING_KEY"), need("FIELD_ENCRYPTION_KEY")
	if len(missing) > 0 {
		return nil, fmt.Errorf("缺必填环境变量：%s", strings.Join(missing, "、"))
	}
	u, err := url.Parse(siteURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("SITE_URL 得是 http(s):// 开头的完整地址，现在是 %q", siteURL)
	}
	c.SiteURL = siteURL
	c.Prod = strings.EqualFold(strings.TrimSpace(getenv("SJTUOW_ENV")), "prod")
	if c.Prod {
		for _, kv := range [][2]string{{"SIGNING_KEY", c.SigningKey}, {"FIELD_ENCRYPTION_KEY", c.FieldEncryptionKey}} {
			if len(kv[1]) < 32 {
				return nil, fmt.Errorf("生产环境（SJTUOW_ENV=prod）的 %s 太短（%d 字符），至少 32", kv[0], len(kv[1]))
			}
		}
	}
	def := func(k, d string) string {
		if v := strings.TrimSpace(getenv(k)); v != "" {
			return v
		}
		return d
	}
	list := func(k string) (out []string) {
		for _, it := range strings.Split(strings.TrimSpace(getenv(k)), ",") {
			if it = strings.TrimSpace(it); it != "" {
				out = append(out, it)
			}
		}
		return out
	}
	c.BackupEncryptionKey = strings.TrimSpace(getenv("BACKUP_ENCRYPTION_KEY"))
	c.DataDir, c.MediaDir, c.AssetsDir = def("DATA_DIR", "data"), def("MEDIA_DIR", "media"), def("ASSETS_DIR", "assets")
	c.APIInternalURL = strings.TrimSpace(getenv("API_INTERNAL_URL"))
	for _, cidr := range list("TRUSTED_PROXIES") {
		_, n, err := net.ParseCIDR(cidr)
		if err != nil {
			return nil, fmt.Errorf("TRUSTED_PROXIES 里的 %q 不是合法网段", cidr)
		}
		c.TrustedProxies = append(c.TrustedProxies, n)
	}
	c.EmailAllowlist = list("EMAIL_ALLOWLIST")
	switch strings.ToLower(strings.TrimSpace(getenv("TEST_ENVIRONMENT"))) {
	case "1", "true", "yes", "on":
		c.TestEnvironment = true
	}
	return c, nil
}
