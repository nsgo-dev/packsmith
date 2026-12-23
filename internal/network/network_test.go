package network

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// quick keeps the waits short enough for tests.
var quick = limits{connect: time.Second, tls: time.Second, header: 5 * time.Second, answer: 5 * time.Second, stall: 5 * time.Second}

func noSystem() (system, error) { return system{}, nil }

func text(t *testing.T, c *http.Client, address string) (string, error) {
	t.Helper()
	res, err := c.Get(address)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(res.Body)
	return string(b), err
}

func answering(t *testing.T, answer string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprintf(w, "%s %s", answer, r.URL.Host) }))
	t.Cleanup(srv.Close)
	return srv
}

func parsed(t *testing.T, address string) *url.URL {
	t.Helper()
	u, err := url.Parse(address)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestValidate(t *testing.T) {
	for _, ok := range []string{"http://127.0.0.1:7890", "https://proxy.example:443/", "socks5://user:pw@[::1]:1080", "127.0.0.1:7890", " localhost:8080 "} {
		if err := Validate(ok); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, bad := range []string{"", "http://", "http://:80", "127.0.0.1", "http://127.0.0.1", "ftp://h:21", "socks4://h:1", "h:0", "h:70000", "http://h:80/proxy.pac", "http://h:80?x", "http://us er:secret@h:x"} {
		err := Validate(bad)
		if !errors.Is(err, ErrProxyAddress) {
			t.Errorf("%q: got %v, want ErrProxyAddress", bad, err)
		} else if strings.Contains(err.Error(), "secret") {
			t.Errorf("the error shows the password: %v", err)
		}
	}
}

func TestModes(t *testing.T) {
	proxy, site := answering(t, "proxy"), answering(t, "site")
	system := func() (system, error) { return system{http: parsed(t, proxy.URL)}, nil }
	for _, c := range []struct {
		cfg  Config
		want string
	}{
		{Config{Mode: Manual, Proxy: proxy.URL}, "proxy addons.invalid"},
		{Config{Mode: System}, "proxy addons.invalid"},
		{Config{}, "proxy addons.invalid"},
	} {
		if got, err := text(t, newClient(c.cfg, quick, system), "http://addons.invalid/"); got != c.want {
			t.Errorf("%+v: got %q, %v", c.cfg, got, err)
		}
	}
	if got, err := text(t, newClient(Config{Mode: None}, quick, system), site.URL); got != "site " {
		t.Errorf("none: got %q, %v", got, err)
	}
	if _, err := text(t, New(Config{Mode: Manual, Proxy: "nonsense"}), site.URL); !errors.Is(err, ErrProxyAddress) {
		t.Errorf("an invalid proxy: got %v, want ErrProxyAddress", err)
	}
	if _, err := text(t, New(Config{Mode: "typo"}), site.URL); err == nil {
		t.Error("an unknown mode connected anyway")
	}
}

func TestSocks(t *testing.T) {
	site := answering(t, "site")
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	target := make(chan string, 1)
	go func() {
		c, err := l.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		head := make([]byte, 2)
		io.ReadFull(c, head)
		io.ReadFull(c, make([]byte, head[1]))
		c.Write([]byte{5, 0})
		request := make([]byte, 5)
		io.ReadFull(c, request)
		host := make([]byte, int(request[4])+2)
		io.ReadFull(c, host)
		target <- string(host[:len(host)-2])
		c.Write([]byte{5, 0, 0, 1, 0, 0, 0, 0, 0, 0})
		s, err := net.Dial("tcp", site.Listener.Addr().String())
		if err != nil {
			return
		}
		defer s.Close()
		go io.Copy(s, c)
		io.Copy(c, s)
	}()
	c := newClient(Config{Mode: Manual, Proxy: "socks5://" + l.Addr().String()}, quick, noSystem)
	got, err := text(t, c, "http://addons.invalid/")
	if got != "site " {
		t.Fatalf("got %q, %v", got, err)
	}
	if name := <-target; name != "addons.invalid" {
		t.Errorf("the proxy was asked for %q, want the name itself", name)
	}
	c.CloseIdleConnections()
}

func TestFollowsChangedSystemProxy(t *testing.T) {
	one, two := answering(t, "one"), answering(t, "two")
	var step atomic.Int32
	c := newClient(Config{Mode: System}, quick, func() (system, error) {
		switch step.Load() {
		case 0:
			return system{http: parsed(t, one.URL)}, nil
		case 1:
			return system{http: parsed(t, two.URL)}, nil
		}
		return system{}, errors.New("no answer")
	})
	for i, want := range []string{"one", "two", "two"} {
		step.Store(int32(i))
		if got, err := text(t, c, "http://addons.invalid/"); got != want+" addons.invalid" {
			t.Errorf("step %d: got %q, %v", i, got, err)
		}
	}
}

func TestSystemProxyIsNotReadForEveryRequest(t *testing.T) {
	site := answering(t, "site")
	l, reads := quick, 0
	l.recheck = time.Hour
	c := newClient(Config{}, l, func() (system, error) { reads++; return system{}, nil })
	for range 3 {
		if _, err := text(t, c, site.URL); err != nil {
			t.Fatal(err)
		}
	}
	if reads != 1 {
		t.Errorf("read the settings %d times", reads)
	}
}

func TestStalledBody(t *testing.T) {
	stop := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)
		if r.URL.Path == "/slow" {
			for range 8 {
				fmt.Fprint(w, "x")
				rc.Flush()
				time.Sleep(50 * time.Millisecond)
			}
			return
		}
		if r.URL.Path == "/half" {
			fmt.Fprint(w, "half")
			rc.Flush()
		}
		<-stop
	}))
	defer srv.Close()
	defer close(stop)
	l := quick
	l.stall, l.answer = 200*time.Millisecond, 300*time.Millisecond
	c := newClient(Config{Mode: None}, l, noSystem)
	if got, err := text(t, c, srv.URL+"/half"); got != "half" || !errors.Is(err, ErrTimeout) {
		t.Errorf("stalled body: got %q, %v, want ErrTimeout", got, err)
	}
	if _, err := text(t, c, srv.URL+"/silent"); !errors.Is(err, ErrTimeout) {
		t.Errorf("no headers: got %v, want ErrTimeout", err)
	}
	// Longer in total than either limit.
	if got, err := text(t, c, srv.URL+"/slow"); got != "xxxxxxxx" || err != nil {
		t.Errorf("slow but steady: got %q, %v", got, err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, srv.URL+"/silent", nil)
	if _, err := c.Do(req); !errors.Is(err, context.DeadlineExceeded) || errors.Is(err, ErrTimeout) {
		t.Errorf("the caller's own limit: got %v", err)
	}
}

func TestSilentSocksProxyTimesOut(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	short := quick
	short.answer = 200 * time.Millisecond
	c := newClient(Config{Mode: Manual, Proxy: "socks5://" + l.Addr().String()}, short, noSystem)
	if _, err := text(t, c, "http://addons.invalid/"); !errors.Is(err, ErrTimeout) {
		t.Errorf("got %v, want ErrTimeout", err)
	}
}

func TestTest(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/limited" {
			w.WriteHeader(http.StatusForbidden)
		}
		if r.URL.Path == "/broken" {
			w.WriteHeader(http.StatusBadGateway)
		}
	}))
	defer srv.Close()
	got := Test(context.Background(), newClient(Config{Mode: None}, quick, noSystem), []string{srv.URL + "/ok", srv.URL + "/limited", srv.URL + "/broken"})
	for i, want := range []struct {
		status int
		ok     bool
	}{{200, true}, {403, true}, {502, false}} {
		if got[i].Status != want.status || (got[i].Err == nil) != want.ok || got[i].Took <= 0 {
			t.Errorf("got %+v, want %+v", got[i], want)
		}
	}

	gone := httptest.NewServer(nil)
	gone.Close()
	refusing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusProxyAuthRequired) }))
	defer refusing.Close()
	for _, proxy := range []string{gone.URL, "socks5://" + gone.Listener.Addr().String(), refusing.URL} {
		c := newClient(Config{Mode: Manual, Proxy: proxy}, quick, noSystem)
		for _, r := range Test(context.Background(), c, []string{"https://addons.invalid/", "http://addons.invalid/"}) {
			if !errors.Is(r.Err, ErrProxy) {
				t.Errorf("%s through %s: got %v, want ErrProxy", r.URL, proxy, r.Err)
			}
		}
	}
}
