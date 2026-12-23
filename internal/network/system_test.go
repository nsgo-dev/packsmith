package network

import (
	"net/url"
	"testing"
)

func (s system) describe() (http, https string) {
	if s.http != nil {
		http = s.http.String()
	}
	if s.https != nil {
		https = s.https.String()
	}
	return http, https
}

func TestParseScutil(t *testing.T) {
	for name, c := range map[string]struct {
		out, http, https string
		pac              bool
	}{
		"nothing":  {out: "<dictionary> {\n  ExceptionsList : <array> {\n    0 : *.local\n    1 : 169.254/16\n  }\n  FTPPassive : 1\n}\n"},
		"empty":    {out: ""},
		"both":     {out: "<dictionary> {\n  HTTPEnable : 1\n  HTTPPort : 7890\n  HTTPProxy : 127.0.0.1\n  HTTPSEnable : 1\n  HTTPSPort : 7891\n  HTTPSProxy : proxy.example\n}\n", http: "http://127.0.0.1:7890", https: "http://proxy.example:7891"},
		"disabled": {out: "<dictionary> {\n  HTTPSEnable : 0\n  HTTPSPort : 7891\n  HTTPSProxy : 127.0.0.1\n}\n"},
		"socks":    {out: "<dictionary> {\n  HTTPEnable : 1\n  HTTPPort : 80\n  HTTPProxy : ::1\n  SOCKSEnable : 1\n  SOCKSPort : 1080\n  SOCKSProxy : 127.0.0.1\n}\n", http: "http://[::1]:80", https: "socks5://127.0.0.1:1080"},
		"script":   {out: "<dictionary> {\n  ProxyAutoConfigEnable : 1\n  ProxyAutoConfigURLString : http://127.0.0.1:1/p.pac\n}\n", pac: true},
		"discover": {out: "<dictionary> {\n  ProxyAutoDiscoveryEnable : 1\n}\n", pac: true},
		"scoped":   {out: "<dictionary> {\n  HTTPSEnable : 0\n  __SCOPED__ : <dictionary> {\n    en0 : <dictionary> {\n      HTTPSEnable : 1\n      HTTPSPort : 1\n      HTTPSProxy : other\n    }\n  }\n  FTPPassive : 1\n}\n"},
	} {
		s := parseScutil(c.out)
		if http, https := s.describe(); http != c.http || https != c.https || s.pac != c.pac {
			t.Errorf("%s: got %q %q %v", name, http, https, s.pac)
		}
	}
}

func TestParseRegistry(t *testing.T) {
	for name, c := range map[string]struct {
		enabled                     bool
		server, script, http, https string
		pac                         bool
	}{
		"unset":    {enabled: false},
		"off":      {server: "127.0.0.1:7890"},
		"one":      {enabled: true, server: "127.0.0.1:7890", http: "http://127.0.0.1:7890", https: "http://127.0.0.1:7890"},
		"scheme":   {enabled: true, server: "http://127.0.0.1:7890", http: "http://127.0.0.1:7890", https: "http://127.0.0.1:7890"},
		"list":     {enabled: true, server: "http=a:80;https=b:81;ftp=c:82;socks=d:83", http: "http://a:80", https: "http://b:81"},
		"socks":    {enabled: true, server: "socks=127.0.0.1:1080", http: "socks5://127.0.0.1:1080", https: "socks5://127.0.0.1:1080"},
		"mixed":    {enabled: true, server: "http=a:80;socks=socks://d:83", http: "http://a:80", https: "socks5://d:83"},
		"damaged":  {enabled: true, server: "http=%%%;;="},
		"script":   {script: "http://127.0.0.1/p.pac", pac: true},
		"no value": {enabled: true},
	} {
		s := parseRegistry(c.enabled, c.server, "", c.script)
		if http, https := s.describe(); http != c.http || https != c.https || s.pac != c.pac {
			t.Errorf("%s: got %q %q %v", name, http, https, s.pac)
		}
	}
}

func TestParseEnv(t *testing.T) {
	env := map[string]string{"https_proxy": "socks5h://p:1", "ALL_PROXY": "q:2", "NO_PROXY": "example.com, .corp.example,10.0.0.0/8"}
	s := parseEnv(func(k string) string { return env[k] })
	if http, https := s.describe(); http != "http://q:2" || https != "socks5://p:1" {
		t.Errorf("got %q %q", http, https)
	}
	for host, direct := range map[string]bool{"example.com": true, "a.example.com": true, "notexample.com": false, "x.corp.example": true, "10.1.2.3": true, "github.com": false} {
		if got := s.bypasses(host); got != direct {
			t.Errorf("%s: direct is %v", host, got)
		}
	}
}

func TestBypass(t *testing.T) {
	proxy := &url.URL{Scheme: "http", Host: "p:1"}
	s := parseRegistry(true, "p:1", "*.corp.example;192.168.*;<local>;[broken", "")
	for address, want := range map[string]*url.URL{
		"https://github.com/": proxy, "http://github.com:8080/": proxy, "https://A.Corp.Example/": nil, "https://192.168.1.4/": nil,
		"https://intranet/": nil, "http://localhost:3000/": nil, "http://127.0.0.1:1/": nil, "http://[::1]:1/": nil, "https://[2001:db8::1]/": proxy,
	} {
		u, _ := url.Parse(address)
		got := s.proxyFor(u)
		if (got == nil) != (want == nil) || got != nil && got.Host != want.Host {
			t.Errorf("%s: got %v", address, got)
		}
	}
}

func TestSystemProxyReads(t *testing.T) {
	if _, _, err := SystemProxy(); err != nil {
		t.Error(err)
	}
}
