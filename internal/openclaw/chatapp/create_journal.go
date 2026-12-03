package chatapp

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
)

const maxCreationJournalBytes = 128 * 1024

// CreationJournal restores only our own pending request, never connection
// credentials. A corrupt/unwritable journal blocks new mutations fail-closed.
func (a *App) CreationJournal(path string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.creationPath = path
	a.creationJournalFailed = false
	f, err := os.Open(path)
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var request createRequest
	if err == nil {
		defer f.Close()
		data, e := io.ReadAll(io.LimitReader(f, maxCreationJournalBytes+1))
		if e != nil || len(data) > maxCreationJournalBytes {
			err = errors.New("invalid_journal")
		} else {
			err = json.Unmarshal(data, &request)
		}
	}
	if err == nil &&
		(request.ID == "" || request.AgentID == "" || request.Key != "agent:"+request.AgentID+":dashboard:"+request.ID) {
		err = errors.New("invalid_journal")
	}
	if err != nil {
		a.creationJournalFailed = true
		a.state.Creation = Creation{Open: true, Notice: "create_state_failed"}
		return
	}
	a.creation = &request
	a.state.Creation = Creation{
		Open:      true,
		Submitted: true,
		AgentID:   request.AgentID,
		Model:     request.Model,
		Effort:    request.Effort,
		Message:   request.Message,
		Notice:    "create_uncertain",
	}
}
func (a *App) saveCreation() error {
	if a.creationPath == "" {
		return nil
	}
	data, err := json.Marshal(a.creation)
	if err != nil {
		return err
	}
	if len(data) > maxCreationJournalBytes {
		return errors.New("invalid_journal")
	}
	path := a.creationPath
	f, err := os.OpenFile(path+".tmp", os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	if err = f.Chmod(0600); err == nil {
		_, err = f.Write(data)
	}
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if err = os.Rename(path+".tmp", path); err != nil {
		return err
	}
	return syncCreationDir(path)
}
func syncCreationDir(path string) error {
	f, err := os.Open(filepath.Dir(path))
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
func (a *App) clearCreation() error {
	if a.creationPath == "" {
		return nil
	}
	err := os.Remove(a.creationPath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return syncCreationDir(a.creationPath)
}
