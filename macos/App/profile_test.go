package main

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestProfilingToggle(t *testing.T) {
	service := &ProfileService{}
	defer service.SetEnabled(false)
	if service.ProfileURL() != "" {
		t.Fatal("profiling is on at launch")
	}
	first, err := service.SetEnabled(true)
	if err != nil || !strings.HasPrefix(first, "http://127.0.0.1:") || service.ProfileURL() != first {
		t.Fatalf("profiling server did not start: %v", err)
	}
	second, err := service.SetEnabled(true)
	if err != nil || first != second {
		t.Fatal("enabling an active profiler changed its URL")
	}
	client := &http.Client{Timeout: 3 * time.Second, Transport: &http.Transport{}}
	res, err := client.Get(first + "heap")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("heap profile status %d", res.StatusCode)
	}
	if url, err := service.SetEnabled(false); err != nil || url != "" || service.ProfileURL() != "" {
		t.Fatalf("profiling server did not stop: %v", err)
	}
	if res, err := client.Get(first); err == nil {
		res.Body.Close()
		t.Fatal("profiling still responds after disabling")
	}
}
