package importer

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
)

func TestIsPublic(t *testing.T) {
	tests := map[string]bool{
		"8.8.8.8":         true,
		"2606:4700::1111": true,
		"127.0.0.1":       false,
		"10.1.2.3":        false,
		"192.168.0.10":    false,
		"172.16.5.4":      false,
		"169.254.169.254": false, // cloud metadata endpoint
		"100.64.0.1":      false,
		"0.0.0.0":         false,
		"::1":             false,
		"fe80::1":         false,
		"fd00::1":         false,
		"::ffff:10.0.0.1": false, // IPv4-mapped private address
	}
	for addr, want := range tests {
		if got := IsPublic(netip.MustParseAddr(addr)); got != want {
			t.Errorf("IsPublic(%s) = %v, want %v", addr, got, want)
		}
	}
}

func TestFetchBlocksPrivateAddresses(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<p>secret admin page</p>"))
	}))
	defer srv.Close()

	_, err := NewFetcher().FetchText(context.Background(), srv.URL) // 127.0.0.1
	if !errors.Is(err, ErrBlockedAddress) {
		t.Fatalf("err = %v, want ErrBlockedAddress", err)
	}
}

func TestFetchRejectsBadURLs(t *testing.T) {
	f := NewFetcher()
	for _, u := range []string{"", "example.com", "file:///etc/passwd", "ftp://example.com", "gopher://x", "https://user:pw@example.com"} {
		if _, err := f.FetchText(context.Background(), u); !errors.Is(err, ErrBadURL) {
			t.Errorf("FetchText(%q) = %v, want ErrBadURL", u, err)
		}
	}
}

func TestFetchText(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/portfolio", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(`<html><head><title>Me</title><style>p{}</style></head><body>
			<h1>Ada &amp; Co</h1><script>alert(1)</script><p>6 years of <b>Laravel</b></p>
			<!-- ignore me --><ul><li>Go</li><li>Docker</li></ul></body></html>`))
	})
	mux.HandleFunc("/image", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte{0x89, 'P', 'N', 'G'})
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte(strings.Repeat("a", MaxPageBytes+10)))
	})
	mux.HandleFunc("/redirect", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/redirect", http.StatusFound)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	f := NewFetcher(AllowPrivateAddresses())

	text, err := f.FetchText(context.Background(), srv.URL+"/portfolio")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Ada & Co", "6 years of Laravel", "Go\nDocker"} {
		if !strings.Contains(text, want) {
			t.Errorf("text %q missing %q", text, want)
		}
	}
	for _, unwanted := range []string{"alert", "ignore me", "p{}", "<"} {
		if strings.Contains(text, unwanted) {
			t.Errorf("text %q should not contain %q", text, unwanted)
		}
	}

	tests := []struct {
		path    string
		wantErr error
		wantMsg string
	}{
		{"/image", ErrNotText, ""},
		{"/big", ErrTooLarge, ""},
		{"/redirect", nil, "too many redirects"},
		{"/missing", nil, "HTTP 404"},
	}
	for _, tt := range tests {
		_, err := f.FetchText(context.Background(), srv.URL+tt.path)
		if err == nil || (tt.wantErr != nil && !errors.Is(err, tt.wantErr)) || !strings.Contains(err.Error(), tt.wantMsg) {
			t.Errorf("%s: err = %v, want %v / %q", tt.path, err, tt.wantErr, tt.wantMsg)
		}
	}
}

func TestCheckPDF(t *testing.T) {
	if err := CheckPDF([]byte("%PDF-1.7\n...")); err != nil {
		t.Errorf("valid PDF: %v", err)
	}
	if err := CheckPDF([]byte("<html>")); !errors.Is(err, ErrNotPDF) {
		t.Errorf("html: %v", err)
	}
	if err := CheckPDF(make([]byte, MaxPDFBytes+1)); !errors.Is(err, ErrTooLarge) {
		t.Errorf("huge: %v", err)
	}
}
