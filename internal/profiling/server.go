// Package profiling serves opt-in process profiles on IPv4 loopback only.
package profiling

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/http/pprof"
	"strings"
	"time"
)

type Server struct {
	http     *http.Server
	listener net.Listener
	url      string
}

func Start() (*Server, error) {
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return nil, err
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	host := listener.Addr().String()
	prefix := "/" + hex.EncodeToString(token[:])
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	profiles := http.StripPrefix(prefix, mux)
	server := &http.Server{
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != host || !strings.HasPrefix(r.URL.Path, prefix+"/debug/pprof/") {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			profiles.ServeHTTP(w, r)
		}),
	}
	go func() { _ = server.Serve(listener) }()
	return &Server{http: server, listener: listener, url: "http://" + host + prefix + "/debug/pprof/"}, nil
}

// URL includes the access token; share profiles, not the live URL.
func (s *Server) URL() string { return s.url }

func (s *Server) Close() error {
	serverErr := s.http.Close()
	listenerErr := s.listener.Close()
	if errors.Is(serverErr, net.ErrClosed) {
		serverErr = nil
	}
	if errors.Is(listenerErr, net.ErrClosed) {
		listenerErr = nil
	}
	return errors.Join(serverErr, listenerErr)
}
