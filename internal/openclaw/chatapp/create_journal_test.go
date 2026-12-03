package chatapp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCreationJournalSurvivesProcessRestart(t *testing.T) {
	f := &createRPC{fail: true}
	a := createFixture(f)
	path := filepath.Join(t.TempDir(), "pending.json")
	a.CreationJournal(path)
	readyCreate(t, a)
	a.CreationDraft("hello")
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("journal missing or public", err)
	}
	f.mu.Lock()
	original := f.requests[0]
	f.fail = false
	f.mu.Unlock()
	b := createFixture(f)
	b.CreationJournal(path)
	if !b.Snapshot().Creation.Submitted || b.Snapshot().Creation.Message != "hello" {
		t.Fatal("pending identity lost")
	}
	b.CreateSession()
	wait(t, func() bool { return !b.Snapshot().Creation.Busy })
	f.mu.Lock()
	retry := f.requests[1]
	f.mu.Unlock()
	if retry["key"] != original["key"] || retry["idempotencyKey"] != original["idempotencyKey"] ||
		retry["message"] != original["message"] {
		t.Fatal("restart changed request")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("confirmed request retained", err)
	}
}
func TestCreationJournalFailsClosed(t *testing.T) {
	for _, corrupt := range []bool{false, true} {
		path := filepath.Join(t.TempDir(), "pending.json")
		if corrupt {
			if err := os.WriteFile(path, []byte("broken"), 0600); err != nil {
				t.Fatal(err)
			}
		} else {
			path = filepath.Join(path, "missing", "pending.json")
		}
		f := &createRPC{}
		a := createFixture(f)
		a.CreationJournal(path)
		if !corrupt {
			readyCreate(t, a)
		}
		a.CreateSession()
		if a.Snapshot().Creation.Notice != "create_state_failed" {
			t.Fatal("storage failure hidden")
		}
		f.mu.Lock()
		n := len(f.requests)
		f.mu.Unlock()
		if n != 0 {
			t.Fatal("unsafe mutation after storage failure")
		}
	}
}

func TestCreationJournalEscapedMessageFitsRestartBudget(t *testing.T) {
	f := &createRPC{fail: true}
	a := createFixture(f)
	path := filepath.Join(t.TempDir(), "pending.json")
	a.CreationJournal(path)
	readyCreate(t, a)
	message := strings.Repeat("\x00", 16000)
	a.CreationDraft(message)
	a.CreateSession()
	wait(t, func() bool { return !a.Snapshot().Creation.Busy })
	b := createFixture(f)
	b.CreationJournal(path)
	if !b.Snapshot().Creation.Submitted || b.Snapshot().Creation.Message != message {
		t.Fatal("valid escaped draft rejected on restart")
	}
}
