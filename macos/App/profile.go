package main

import (
	"fmt"
	"sync"

	"github.com/dsxack/gitfs/internal/profiling"
)

type ProfileService struct {
	mu     sync.Mutex
	server *profiling.Server
}

func (s *ProfileService) ProfileURL() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.server == nil {
		return ""
	}
	return s.server.URL()
}

func (s *ProfileService) SetEnabled(enabled bool) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if enabled {
		if s.server == nil {
			server, err := profiling.Start()
			if err != nil {
				return "", fmt.Errorf("start pprof: %w", err)
			}
			s.server = server
		}
		return s.server.URL(), nil
	}
	if s.server != nil {
		err := s.server.Close()
		s.server = nil
		return "", err
	}
	return "", nil
}
