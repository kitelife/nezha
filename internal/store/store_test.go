package store

import (
	"path/filepath"
	"testing"
)

func TestStoreLifecycle(t *testing.T) {
	path := filepath.Join(t.TempDir(), "db", "fileshare.db")
	database, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer database.Close()

	firstID, err := database.Insert("a.txt", 3, "https://example.com/a.txt", "2026-01-01T00:00:00Z")
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}
	secondID, err := database.Insert("b.txt", 5, "https://example.com/b.txt", "2026-01-02T00:00:00Z")
	if err != nil {
		t.Fatalf("Insert: %v", err)
	}

	records, err := database.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(records) != 2 {
		t.Fatalf("List returned %d records, want 2", len(records))
	}
	if records[0].ID != secondID || records[0].Name != "b.txt" {
		t.Errorf("newest record = %+v, want b.txt", records[0])
	}

	url, err := database.URL(firstID)
	if err != nil {
		t.Fatalf("URL: %v", err)
	}
	if url != "https://example.com/a.txt" {
		t.Errorf("URL = %q", url)
	}

	if err := database.Delete(firstID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	records, err = database.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(records) != 1 || records[0].ID != secondID {
		t.Errorf("List after Delete = %+v", records)
	}

	if _, err := database.URL(firstID); err == nil {
		t.Error("URL found a deleted record")
	}
}
