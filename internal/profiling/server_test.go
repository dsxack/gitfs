package profiling

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestProfilingLifecycle(t *testing.T) {
	s, err := Start()
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}}
	u, err := url.Parse(s.URL())
	if err != nil || u.Hostname() != "127.0.0.1" {
		t.Fatalf("expected IPv4 loopback, got %v, %v", u, err)
	}

	check := func(target, host string, want int, content string) {
		t.Helper()
		req, err := http.NewRequest("GET", target, nil)
		if err != nil {
			t.Fatal(err)
		}
		if host != "" {
			req.Host = host
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != want || !strings.Contains(string(body), content) {
			t.Fatalf("status %d (want %d), expected body to contain %q, read error %v", res.StatusCode, want, content, err)
		}
	}
	check(s.URL(), "", http.StatusOK, "goroutine")
	check(s.URL()+"heap?debug=1", "", http.StatusOK, "heap profile:")
	check(s.URL(), "elsewhere.example", http.StatusNotFound, "")
	check("http://"+u.Host+"/debug/pprof/heap", "", http.StatusNotFound, "")

	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if res, err := client.Get(s.URL()); err == nil {
		res.Body.Close()
		t.Fatal("profiling still responds after shutdown")
	}
}
