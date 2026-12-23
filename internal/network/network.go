// Package network makes the HTTP client the app downloads with: which proxy it uses and when it gives up on a silent server.
package network

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Mode is where the proxy comes from.
type Mode string

const (
	// System follows the proxy of the operating system, also when it changes while the app runs. The empty Mode means the same.
	System Mode = "system"
	// Manual uses the address in Config.
	Manual Mode = "manual"
	// None connects directly.
	None Mode = "none"
)

// Config is the player's proxy choice.
type Config struct {
	Mode  Mode   `json:"mode,omitempty"`
	Proxy string `json:"proxy,omitempty"` // Only for Manual.
}

var (
	// ErrProxyAddress means a manual proxy is not an http, https or socks5 address with a port.
	ErrProxyAddress = errors.New("not a proxy address")
	// ErrProxy means the proxy could not be reached or refused the connection.
	ErrProxy = errors.New("the proxy does not work")
	// ErrTimeout means the other side did not answer, or stopped sending, for too long.
	ErrTimeout = errors.New("the server stopped answering")
)

// limits are the waits after which a request is given up.
type limits struct {
	connect, tls, header time.Duration
	answer               time.Duration // From the start of a request to its headers. It also covers a SOCKS handshake, which net/http does not limit.
	stall                time.Duration // For one read of a body.
	recheck              time.Duration // How long the system's proxy settings are reused.
}

var defaults = limits{connect: 15 * time.Second, tls: 15 * time.Second, header: 30 * time.Second, answer: time.Minute, stall: 30 * time.Second, recheck: 5 * time.Second}

// New returns a client for cfg. It has no overall time limit, so a slow but steady download can finish. With an invalid cfg every request fails, rather than going out without the proxy the player asked for.
func New(cfg Config) *http.Client { return newClient(cfg, defaults, readSystem) }

func newClient(cfg Config, l limits, read func() (system, error)) *http.Client {
	var pick func() *http.Transport
	fixed := func(proxy func(*http.Request) (*url.URL, error)) {
		t := newTransport(proxy, l)
		pick = func() *http.Transport { return t }
	}
	switch cfg.Mode {
	case System, "":
		f := &follower{limits: l, read: read}
		pick = f.transport
	case None:
		fixed(nil)
	case Manual:
		u, err := parseManual(cfg.Proxy)
		fixed(func(*http.Request) (*url.URL, error) { return u, err })
	default:
		fixed(func(*http.Request) (*url.URL, error) { return nil, fmt.Errorf("unknown proxy mode %q", cfg.Mode) })
	}
	return &http.Client{Transport: &patient{limits: l, pick: pick}}
}

func newTransport(proxy func(*http.Request) (*url.URL, error), l limits) *http.Transport {
	return &http.Transport{
		Proxy:                 proxy,
		DialContext:           (&net.Dialer{Timeout: l.connect}).DialContext,
		TLSHandshakeTimeout:   l.tls,
		ResponseHeaderTimeout: l.header,
		IdleConnTimeout:       90 * time.Second,
		MaxIdleConnsPerHost:   4,
		ForceAttemptHTTP2:     true,
		// A connection that died while the computer slept is dropped, so that a retry does not run into it again.
		HTTP2: &http.HTTP2Config{SendPingTimeout: 15 * time.Second, PingTimeout: 10 * time.Second},
		OnProxyConnectResponse: func(_ context.Context, _ *url.URL, _ *http.Request, res *http.Response) error {
			if res.StatusCode != http.StatusOK {
				return fmt.Errorf("%w: %s", ErrProxy, res.Status)
			}
			return nil
		},
	}
}

// follower hands out a transport for the current system proxy. A change gets a new transport because net/http shares HTTP/2 connections by host whatever proxy they were made through.
type follower struct {
	limits limits
	read   func() (system, error)

	mu      sync.Mutex
	checked time.Time
	system  system
	current *http.Transport
}

func (f *follower) transport() *http.Transport {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.current != nil && time.Since(f.checked) < f.limits.recheck {
		return f.current
	}
	now, err := f.read()
	f.checked = time.Now()
	if err != nil {
		// Settings that cannot be read say nothing new, so the last known ones stay, at first a direct connection.
		now = f.system
	}
	if f.current == nil || !reflect.DeepEqual(now, f.system) {
		if f.current != nil {
			f.current.CloseIdleConnections()
		}
		f.system = now
		f.current = newTransport(func(r *http.Request) (*url.URL, error) { return now.proxyFor(r.URL), nil }, f.limits)
	}
	return f.current
}

// patient waits for a server as long as it keeps sending.
type patient struct {
	limits limits
	pick   func() *http.Transport
}

func (p *patient) CloseIdleConnections() { p.pick().CloseIdleConnections() }

func (p *patient) RoundTrip(req *http.Request) (*http.Response, error) {
	transport := p.pick()
	ctx, cancel := context.WithCancelCause(req.Context())
	timer := time.AfterFunc(p.limits.answer, func() { cancel(ErrTimeout) })
	res, err := transport.RoundTrip(req.WithContext(ctx))
	timer.Stop()
	if err != nil {
		err = explain(ctx, err)
		cancel(nil)
		return nil, err
	}
	res.Body = &body{ReadCloser: res.Body, ctx: ctx, cancel: cancel, stall: p.limits.stall}
	return res, nil
}

type body struct {
	io.ReadCloser
	ctx    context.Context
	cancel context.CancelCauseFunc
	stall  time.Duration
}

// Read limits only the wait for the server, so a caller may take its time between two reads.
func (b *body) Read(p []byte) (int, error) {
	timer := time.AfterFunc(b.stall, func() { b.cancel(ErrTimeout) })
	n, err := b.ReadCloser.Read(p)
	timer.Stop()
	if err != nil && err != io.EOF {
		err = explain(b.ctx, err)
	}
	return n, err
}

func (b *body) Close() error {
	defer b.cancel(nil)
	return b.ReadCloser.Close()
}

// explain adds ErrTimeout or ErrProxy to a failure they describe. A request the caller gave up on is neither.
func explain(ctx context.Context, err error) error {
	late := context.Cause(ctx) == ErrTimeout
	if ctx.Err() != nil && !late {
		return err
	}
	if e, ok := errors.AsType[net.Error](err); ok && e.Timeout() {
		late = true
	}
	if late && !errors.Is(err, ErrTimeout) {
		err = fmt.Errorf("%w: %w", ErrTimeout, err)
	}
	if e, ok := errors.AsType[*net.OpError](err); ok && (e.Op == "proxyconnect" || strings.HasPrefix(e.Op, "socks")) && !errors.Is(err, ErrProxy) {
		err = fmt.Errorf("%w: %w", ErrProxy, err)
	}
	return err
}

// Validate checks a manual proxy address such as http://127.0.0.1:7890 or socks5://127.0.0.1:1080. An address without a scheme is an http proxy. The error never repeats the address, which may hold a password.
func Validate(address string) error {
	_, err := parseManual(address)
	return err
}

func parseManual(address string) (*url.URL, error) {
	u, err := parseProxy(address)
	if err != nil {
		return nil, err
	}
	// A forgotten port would silently become 80, where local proxies do not listen.
	if u.Port() == "" {
		return nil, fmt.Errorf("%w: the port is missing", ErrProxyAddress)
	}
	return u, nil
}

func parseProxy(address string) (*url.URL, error) {
	address = strings.TrimSpace(address)
	if !strings.Contains(address, "://") {
		address = "http://" + address
	}
	u, err := url.Parse(address)
	if err != nil {
		return nil, fmt.Errorf("%w: it cannot be read", ErrProxyAddress)
	}
	if u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "socks5" {
		return nil, fmt.Errorf("%w: only http, https and socks5 are supported", ErrProxyAddress)
	}
	if u.Hostname() == "" || strings.ContainsAny(u.Hostname(), " \t") {
		return nil, fmt.Errorf("%w: the host is missing", ErrProxyAddress)
	}
	if port := u.Port(); port != "" {
		if n, err := strconv.Atoi(port); err != nil || n < 1 || n > 65535 {
			return nil, fmt.Errorf("%w: the port is out of range", ErrProxyAddress)
		}
	}
	if strings.Trim(u.Path, "/") != "" || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("%w: it has more than a host and a port", ErrProxyAddress)
	}
	u.Path = ""
	return u, nil
}

// Result is the outcome of one address in Test.
type Result struct {
	URL    string
	Status int // Zero if there was no answer.
	Took   time.Duration
	Err    error // Nil if the address can be reached. ErrProxy and ErrTimeout tell the common reasons apart.
}

// Test asks every address at once and returns the results in the same order. Any answer counts as reachable, even a refusal such as a rate limit, except a server fault or a proxy that wants a login.
func Test(ctx context.Context, client *http.Client, urls []string) []Result {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	results := make([]Result, len(urls))
	var wg sync.WaitGroup
	for i, address := range urls {
		wg.Go(func() {
			start := time.Now()
			status, err := ask(ctx, client, address)
			if errors.Is(err, context.DeadlineExceeded) {
				err = fmt.Errorf("%w: %w", ErrTimeout, err)
			}
			results[i] = Result{URL: address, Status: status, Took: time.Since(start), Err: err}
		})
	}
	wg.Wait()
	return results
}

func ask(ctx context.Context, client *http.Client, address string) (int, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return 0, err
	}
	req.Header.Set("User-Agent", "packsmith")
	res, err := client.Do(req)
	if err != nil {
		return 0, err
	}
	res.Body.Close()
	switch {
	case res.StatusCode == http.StatusProxyAuthRequired:
		return res.StatusCode, fmt.Errorf("%w: %s", ErrProxy, res.Status)
	case res.StatusCode >= 500:
		return res.StatusCode, fmt.Errorf("GET %s: %s", address, res.Status)
	}
	return res.StatusCode, nil
}
