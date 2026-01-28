package msgstore

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDeleteMessagesBefore(t *testing.T) {
	root := t.TempDir()
	entityDir := filepath.Join(root, "testuser", "testnet", "testchan")
	if err := os.MkdirAll(entityDir, 0o750); err != nil {
		t.Fatal(err)
	}

	// File before the cutoff date, SHOULD be deleted
	beforeFile := filepath.Join(entityDir, "2020-01-01.log")

	// File with exact cutoff date, should NOT be deleted
	cutoffFile := filepath.Join(entityDir, "2026-01-15.log")

	// Another file, after the cutoff date, should NOT be deleted
	afterFile := filepath.Join(entityDir, "2026-01-16.log")

	// File far in the future, should NOT be deleted
	futureFile := filepath.Join(entityDir, "2030-12-31.log")

	// Non-log file, should NOT be deleted
	nonLogFile := filepath.Join(entityDir, "2020-01-01.txt")

	for _, f := range []string{beforeFile, cutoffFile, afterFile, futureFile, nonLogFile} {
		if err := os.WriteFile(f, []byte("test"), 0o640); err != nil {
			t.Fatal(err)
		}
	}

	before := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
	if err := DeleteMessagesBefore(root, before); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(beforeFile); !os.IsNotExist(err) {
		t.Error("expected old file to be deleted")
	}

	if _, err := os.Stat(cutoffFile); err != nil {
		t.Error("expected cutoff date file to still exist")
	}

	if _, err := os.Stat(afterFile); err != nil {
		t.Error("expected recent file to still exist")
	}

	if _, err := os.Stat(futureFile); err != nil {
		t.Error("expected future file to still exist")
	}

	if _, err := os.Stat(nonLogFile); err != nil {
		t.Error("expected non-log file to still exist")
	}
}

func TestCleanupEmptyDirs(t *testing.T) {
	root := t.TempDir()

	// Create nested empty directories
	emptyNested := filepath.Join(root, "user1", "network1", "empty")
	if err := os.MkdirAll(emptyNested, 0o750); err != nil {
		t.Fatal(err)
	}

	// Create nested directory with a file
	nonEmptyDir := filepath.Join(root, "user2", "network2", "channel")
	if err := os.MkdirAll(nonEmptyDir, 0o750); err != nil {
		t.Fatal(err)
	}
	keepFile := filepath.Join(nonEmptyDir, "2025-01-01.log")
	if err := os.WriteFile(keepFile, []byte("test"), 0o640); err != nil {
		t.Fatal(err)
	}

	if err := CleanupEmptyDirs(root); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(emptyNested); !os.IsNotExist(err) {
		t.Error("expected empty nested directory to be removed")
	}

	if _, err := os.Stat(filepath.Join(root, "user1")); !os.IsNotExist(err) {
		t.Error("expected empty parent directory to be removed")
	}

	if _, err := os.Stat(nonEmptyDir); err != nil {
		t.Error("expected non-empty directory to still exist")
	}

	if _, err := os.Stat(keepFile); err != nil {
		t.Error("expected file in non-empty directory to still exist")
	}

	if _, err := os.Stat(root); err != nil {
		t.Error("expected root directory to still exist")
	}
}
