package network

import (
	"net"
	"net/netip"
	"net/url"
	"path"
	"strings"
)

// system is the proxy setup of the operating system.
type system struct {
	http, https *url.URL
	direct      []string // Hosts reached without the proxy: names, * patterns, address ranges, or <local> for names without a dot.
	pac         bool     // The system uses an automatic configuration script, which the app cannot run.
}

// SystemProxy returns the proxy the system uses for GitHub, empty for none and without its password. pac reports an automatic configuration script, which is not supported: the app then uses addr, or connects directly if that is empty.
func SystemProxy() (addr string, pac bool, err error) {
	s, err := readSystem()
	if err != nil {
		return "", false, err
	}
	if u := s.proxyFor(&url.URL{Scheme: "https", Host: "github.com"}); u != nil {
		addr = u.Redacted()
	}
	return addr, s.pac, nil
}

func (s system) proxyFor(u *url.URL) *url.URL {
	if s.bypasses(strings.ToLower(u.Hostname())) {
		return nil
	}
	if u.Scheme == "https" {
		return s.https
	}
	return s.http
}

func (s system) bypasses(host string) bool {
	ip, err := netip.ParseAddr(host)
	isIP := err == nil
	if host == "localhost" || isIP && ip.IsLoopback() {
		return true
	}
	for _, d := range s.direct {
		if d == "<local>" && !isIP && !strings.Contains(host, ".") {
			return true
		}
		if ok, _ := path.Match(strings.ToLower(d), host); ok {
			return true
		}
		if r, err := netip.ParsePrefix(d); err == nil && isIP && r.Contains(ip) {
			return true
		}
	}
	return false
}

// systemURL reads an address from the system, where a broken one counts as none.
func systemURL(address string) *url.URL {
	if address == "" {
		return nil
	}
	u, _ := parseProxy(address)
	return u
}

// parseScutil reads what scutil --proxy prints on macOS.
func parseScutil(out string) system {
	values, list := map[string]string{}, ""
	var s system
	depth := 0
	for line := range strings.Lines(out) {
		line = strings.TrimSpace(line)
		if line == "}" {
			depth--
			continue
		}
		key, value, _ := strings.Cut(line, " : ")
		if strings.HasSuffix(line, "{") {
			depth++
			list = key
			continue
		}
		switch {
		case depth == 1:
			values[key] = value
		case depth == 2 && list == "ExceptionsList":
			s.direct = append(s.direct, value)
		}
	}
	if values["ExcludeSimpleHostnames"] == "1" {
		s.direct = append(s.direct, "<local>")
	}
	address := func(kind, scheme string) *url.URL {
		if values[kind+"Enable"] != "1" || values[kind+"Proxy"] == "" {
			return nil
		}
		host := values[kind+"Proxy"]
		if port := values[kind+"Port"]; port != "" {
			host = net.JoinHostPort(host, port)
		}
		return systemURL(scheme + "://" + host)
	}
	s.http, s.https = address("HTTP", "http"), address("HTTPS", "http")
	if socks := address("SOCKS", "socks5"); socks != nil {
		if s.http == nil {
			s.http = socks
		}
		if s.https == nil {
			s.https = socks
		}
	}
	s.pac = values["ProxyAutoConfigEnable"] == "1" || values["ProxyAutoDiscoveryEnable"] == "1"
	return s
}

// parseRegistry reads the values of the Internet Settings key on Windows. server is one address for everything, or a list such as http=a:80;https=b:81;socks=c:82.
func parseRegistry(enabled bool, server, override, script string) system {
	s := system{pac: script != ""}
	if !enabled {
		return s
	}
	split := func(list string) []string {
		return strings.FieldsFunc(list, func(r rune) bool { return r == ';' || r == ' ' })
	}
	var socks *url.URL
	for _, entry := range split(server) {
		kind, address, listed := strings.Cut(entry, "=")
		switch {
		case !listed:
			u := systemURL(entry)
			s.http, s.https = u, u
		case strings.EqualFold(kind, "http"):
			s.http = systemURL(address)
		case strings.EqualFold(kind, "https"):
			s.https = systemURL(address)
		case strings.EqualFold(kind, "socks"):
			_, bare, ok := strings.Cut(address, "://")
			if !ok {
				bare = address
			}
			socks = systemURL("socks5://" + bare)
		}
	}
	if s.http == nil {
		s.http = socks
	}
	if s.https == nil {
		s.https = socks
	}
	s.direct = split(override)
	return s
}

// parseEnv reads the variables other systems use, where a name in NO_PROXY also covers its subdomains.
func parseEnv(getenv func(string) string) system {
	first := func(names ...string) string {
		for _, name := range names {
			for _, n := range []string{name, strings.ToLower(name)} {
				if v := getenv(n); v != "" {
					return strings.Replace(v, "socks5h://", "socks5://", 1)
				}
			}
		}
		return ""
	}
	s := system{http: systemURL(first("HTTP_PROXY", "ALL_PROXY")), https: systemURL(first("HTTPS_PROXY", "ALL_PROXY"))}
	for entry := range strings.SplitSeq(first("NO_PROXY"), ",") {
		if entry = strings.TrimPrefix(strings.TrimSpace(entry), "."); entry != "" {
			s.direct = append(s.direct, entry, "*."+entry)
		}
	}
	return s
}
