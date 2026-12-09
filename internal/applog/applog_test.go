package applog

import (
	"strings"
	"testing"
	"time"
)

func TestWriteKeepsLinesInOrder(t *testing.T) {
	s := &store{}
	if _, err := s.Write([]byte("first\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if _, err := s.Write([]byte("second\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	entries := s.recent(time.Now().Add(-time.Minute))
	if len(entries) != 2 {
		t.Fatalf("got %d entries, want 2: %#v", len(entries), entries)
	}
	if entries[0].Message != "first" || entries[1].Message != "second" {
		t.Errorf("entries out of order: %#v", entries)
	}
	if entries[0].Time == "" {
		t.Error("entry has no time")
	}
}

func TestRecentDropsOldEntries(t *testing.T) {
	s := &store{}
	old := time.Now().Add(-2 * Retention)
	s.records = append(s.records,
		record{at: old, message: "old"},
		record{at: time.Now(), message: "fresh"},
	)
	entries := s.recent(time.Now().Add(-Retention))
	if len(entries) != 1 || entries[0].Message != "fresh" {
		t.Fatalf("got %#v, want only the fresh entry", entries)
	}
}

func TestWriteIgnoresBlankLines(t *testing.T) {
	s := &store{}
	if _, err := s.Write([]byte("  \n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	if entries := s.recent(time.Now().Add(-time.Minute)); len(entries) != 0 {
		t.Fatalf("blank line was stored: %#v", entries)
	}
}

func TestTrimCapsEntries(t *testing.T) {
	s := &store{}
	now := time.Now()
	for i := 0; i < maxEntries+10; i++ {
		s.records = append(s.records, record{at: now, message: "x"})
	}
	s.trimLocked(now)
	if len(s.records) != maxEntries {
		t.Fatalf("kept %d entries, want %d", len(s.records), maxEntries)
	}
}

func TestWriteTrimsCarriageReturn(t *testing.T) {
	s := &store{}
	if _, err := s.Write([]byte("line\r\n")); err != nil {
		t.Fatalf("Write: %v", err)
	}
	entries := s.recent(time.Now().Add(-time.Minute))
	if len(entries) != 1 || strings.ContainsRune(entries[0].Message, '\r') {
		t.Fatalf("carriage return not trimmed: %#v", entries)
	}
}
