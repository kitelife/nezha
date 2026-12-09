// Package applog keeps a short in-memory history of the application's
// runtime logs so the window can show what happened recently.
package applog

import (
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	// Retention is how far back Recent looks when the page asks for logs.
	Retention = time.Hour
	// maxEntries caps memory use when the app logs heavily within the hour.
	maxEntries = 4000
)

// LogEntry is one log line with the time it was written.
type LogEntry struct {
	Time    string `json:"time"`
	Message string `json:"message"`
}

type record struct {
	at      time.Time
	message string
}

type store struct {
	mu      sync.Mutex
	records []record
}

var memory = &store{records: make([]record, 0, 256)}

// Install redirects the standard logger into memory while still printing to
// stderr. Timestamps are added by the viewer, so the logger does not prefix
// them twice.
func Install() {
	log.SetFlags(0)
	log.SetOutput(io.MultiWriter(os.Stderr, memory))
}

// Recent returns the entries written during the last Retention, oldest first.
func Recent() []LogEntry {
	return memory.recent(time.Now().Add(-Retention))
}

func (s *store) recent(cutoff time.Time) []LogEntry {
	s.mu.Lock()
	defer s.mu.Unlock()

	entries := make([]LogEntry, 0, len(s.records))
	for _, r := range s.records {
		if r.at.Before(cutoff) {
			continue
		}
		entries = append(entries, LogEntry{Time: r.at.Format("2006-01-02 15:04:05.000"), Message: r.message})
	}
	return entries
}

// Write implements io.Writer for log.SetOutput.
func (s *store) Write(p []byte) (int, error) {
	message := strings.TrimRight(string(p), "\r\n")
	if strings.TrimSpace(message) == "" {
		return len(p), nil
	}
	now := time.Now()
	s.mu.Lock()
	s.records = append(s.records, record{at: now, message: message})
	s.trimLocked(now)
	s.mu.Unlock()
	return len(p), nil
}

func (s *store) trimLocked(now time.Time) {
	cutoff := now.Add(-Retention)
	drop := 0
	for drop < len(s.records) && s.records[drop].at.Before(cutoff) {
		drop++
	}
	if over := len(s.records) - drop - maxEntries; over > 0 {
		drop += over
	}
	if drop > 0 {
		s.records = append(s.records[:0], s.records[drop:]...)
	}
}
