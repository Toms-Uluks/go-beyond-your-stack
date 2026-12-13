// Package importer gets text out of things developers point Pathfinder at:
// a portfolio page by URL, or an uploaded PDF (checked here, read by the agent).
//
// Fetching a URL on a user's behalf is a server-side request forgery risk, so
// the fetcher only speaks HTTP(S), refuses private and loopback addresses at
// connect time (which also covers redirects and DNS tricks), caps the size and
// time, and only accepts HTML or plain text.
package importer

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"syscall"
	"time"
)

// Limits.
const (
	MaxPageBytes = 2 << 20  // bytes read from a page
	MaxTextChars = 30_000   // characters of page text kept for the agent
	MaxPDFBytes  = 10 << 20 // uploaded PDF size
	maxRedirects = 3
)

// Errors.
var (
	ErrBadURL         = errors.New("give a full http:// or https:// address")
	ErrBlockedAddress = errors.New("that address points inside a private network")
	ErrNotText        = errors.New("the page is not HTML or plain text")
	ErrTooLarge       = errors.New("the page is too large")
	ErrNotPDF         = errors.New("the file is not a PDF")
	ErrEmptyPage      = errors.New("no readable text on the page")
)

// Fetcher downloads pages safely.
type Fetcher struct {
	client *http.Client
}

// FetcherOption configures a Fetcher.
type FetcherOption func(*fetcherConfig)

type fetcherConfig struct {
	allowPrivate bool
	timeout      time.Duration
}

// AllowPrivateAddresses disables the private-network check. Only for tests.
func AllowPrivateAddresses() FetcherOption {
	return func(c *fetcherConfig) { c.allowPrivate = true }
}

// WithTimeout sets the overall time limit for one fetch (default 10s).
func WithTimeout(d time.Duration) FetcherOption {
	return func(c *fetcherConfig) { c.timeout = d }
}

// NewFetcher returns a Fetcher with SSRF protections on.
func NewFetcher(opts ...FetcherOption) *Fetcher {
	cfg := fetcherConfig{timeout: 10 * time.Second}
	for _, o := range opts {
		o(&cfg)
	}
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if !cfg.allowPrivate {
		dialer.Control = refusePrivate
	}
	transport := &http.Transport{
		Proxy:                 nil, // a proxy would hide the real destination from the check
		DialContext:           dialer.DialContext,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 5 * time.Second,
		MaxIdleConns:          4,
	}
	return &Fetcher{client: &http.Client{
		Transport: transport,
		Timeout:   cfg.timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRedirects {
				return errors.New("too many redirects")
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return ErrBadURL
			}
			return nil
		},
	}}
}

// refusePrivate runs after DNS resolution, on the address actually dialled.
func refusePrivate(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return err
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		return err
	}
	if !IsPublic(ip) {
		return fmt.Errorf("%s: %w", ip, ErrBlockedAddress)
	}
	return nil
}

var cgnat = netip.MustParsePrefix("100.64.0.0/10")

// IsPublic reports whether ip is a routable public address.
func IsPublic(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsValid() &&
		!ip.IsLoopback() && !ip.IsPrivate() && !ip.IsUnspecified() &&
		!ip.IsLinkLocalUnicast() && !ip.IsLinkLocalMulticast() &&
		!ip.IsInterfaceLocalMulticast() && !ip.IsMulticast() &&
		!cgnat.Contains(ip)
}

// FetchText downloads a page and returns its readable text.
func (f *Fetcher) FetchText(ctx context.Context, rawURL string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", ErrBadURL
	}
	if u.User != nil {
		return "", fmt.Errorf("no credentials in the address: %w", ErrBadURL)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", ErrBadURL
	}
	req.Header.Set("User-Agent", "Pathfinder/1.0 (+skill import)")
	req.Header.Set("Accept", "text/html, text/plain;q=0.9")

	resp, err := f.client.Do(req)
	if err != nil {
		if errors.Is(err, ErrBlockedAddress) {
			return "", ErrBlockedAddress
		}
		return "", fmt.Errorf("fetch %s: %w", u.Host, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("fetch %s: HTTP %d", u.Host, resp.StatusCode)
	}
	mediaType, _, _ := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if mediaType != "text/html" && mediaType != "text/plain" && mediaType != "application/xhtml+xml" {
		return "", fmt.Errorf("%q: %w", mediaType, ErrNotText)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxPageBytes+1))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", u.Host, err)
	}
	if len(body) > MaxPageBytes {
		return "", ErrTooLarge
	}
	text := string(body)
	if mediaType != "text/plain" {
		text = HTMLToText(text)
	}
	text = truncateRunes(strings.TrimSpace(text), MaxTextChars)
	if text == "" {
		return "", ErrEmptyPage
	}
	return text, nil
}

var (
	invisible = regexp.MustCompile(`(?is)<(script|style|noscript|template|svg|head)\b.*?</(script|style|noscript|template|svg|head)\s*>`)
	comments  = regexp.MustCompile(`(?s)<!--.*?-->`)
	blockTags = regexp.MustCompile(`(?i)</?(p|div|br|li|ul|ol|h[1-6]|section|article|tr|td|header|footer|main)\b[^>]*>`)
	anyTag    = regexp.MustCompile(`(?s)<[^>]*>`)
	spaces    = regexp.MustCompile(`[ \t\f\r]+`)
	blankRuns = regexp.MustCompile(`\n\s*\n+`)
)

// HTMLToText strips markup and keeps readable text with rough line breaks.
// It is deliberately simple: the agent needs words, not layout.
func HTMLToText(s string) string {
	s = invisible.ReplaceAllString(s, " ")
	s = comments.ReplaceAllString(s, " ")
	s = blockTags.ReplaceAllString(s, "\n")
	s = anyTag.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	s = spaces.ReplaceAllString(s, " ")
	s = blankRuns.ReplaceAllString(s, "\n")
	lines := strings.Split(s, "\n")
	for i, l := range lines {
		lines[i] = strings.TrimSpace(l)
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func truncateRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// CheckPDF validates an uploaded PDF before it is sent to the agent.
func CheckPDF(data []byte) error {
	if len(data) > MaxPDFBytes {
		return fmt.Errorf("PDF over %d MB: %w", MaxPDFBytes>>20, ErrTooLarge)
	}
	// The PDF header must appear in the first 1024 bytes.
	if !strings.Contains(string(data[:min(len(data), 1024)]), "%PDF-") {
		return ErrNotPDF
	}
	return nil
}
