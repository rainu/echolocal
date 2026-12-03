package networkmedia

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ygelfand/echolocal/internal/filesmedia"

	"github.com/ygelfand/echolocal/internal/filepicker"
)

func TestFilesPathsAndSingleFileTransport(t *testing.T) {
	for _, name := range []string{"/elsewhere/file.mp4", FilesRoot, FilesRoot + "/../escape", FilesRoot + "/a//b", FilesRoot + "/a\\b", FilesRoot + "/a:b", FilesRoot + "/a%2fb", FilesRoot + "/a/"} {
		if _, err := FilesURL(name); err == nil {
			t.Fatal("unsafe path", name)
		}
	}
	raw, err := FilesURL(FilesRoot + "/folder/a b#?.mp4")
	if err == nil {
		t.Fatal("SMB-incompatible filename accepted", raw)
	}
	raw, err = FilesURL(FilesRoot + "/folder/a b#.mp4")
	if err != nil || raw != "https://smb.media.invalid/folder/a%20b%23.mp4" {
		t.Fatal("encoded path", raw, err)
	}
	s := fixture(t)
	password := "synthetic-only"
	if err = s.Save(
		Update{
			Settings: Settings{
				Enabled:  true,
				Host:     "localhost",
				Port:     445,
				Share:    "fixture",
				Username: "fixture",
			},
			Password: &password,
		},
	); err != nil {
		t.Fatal(err)
	}
	tr, err := NewFileTransport(context.Background(), s, raw)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	for _, other := range []string{"http://example.invalid/ref", "https://smb.media.invalid/other.mp4", "file:///data/local/file"} {
		if !strings.HasPrefix(other, "https://smb.media.invalid/") {
			if _, err = NewFileTransport(context.Background(), s, other); err == nil {
				t.Fatal("unsafe playback target accepted")
			}
		}
		req, _ := http.NewRequest("GET", other, nil)
		if _, err = tr.RoundTrip(req); err == nil {
			t.Fatal("external reference accepted")
		}
	}
	cfg := s.View().Settings
	cfg.Share = "changed"
	if s.Save(Update{Settings: cfg}) != nil {
		t.Fatal("save")
	}
	select {
	case <-tr.Done():
	case <-time.After(time.Second):
		t.Fatal("save did not invalidate open source")
	}
	if tr.source.Store.View().Share != "fixture" {
		t.Fatal("source switched credentials/share")
	}
	if !unsafeMode(os.ModeSymlink) || !unsafeMode(os.ModeIrregular) || unsafeMode(0) ||
		unsafeMode(os.ModeDir) {
		t.Fatal("special file policy")
	}
}

func TestFilesListCancellationAndSanitizedTimeout(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, e := listener.Accept()
		if e == nil {
			accepted <- c
		}
	}()
	s := fixture(t)
	password := "must-not-leak"
	cfg := Settings{
		Enabled:  true,
		Host:     "127.0.0.1",
		Port:     listener.Addr().(*net.TCPAddr).Port,
		Share:    "private-share",
		Username: "private-user",
	}
	if s.Save(Update{Settings: cfg, Password: &password}) != nil {
		t.Fatal("save")
	}
	src := NewFilesSource(s, t.TempDir())
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err = src.List(ctx, FilesRoot)
	if err == nil || time.Since(start) > 2*time.Second {
		t.Fatal("slow server did not time out")
	}
	select {
	case c := <-accepted:
		c.Close()
	default:
	}
	for _, secret := range []string{password, cfg.Host, cfg.Share, cfg.Username} {
		if strings.Contains(err.Error(), secret) {
			t.Fatal("diagnostic disclosed source")
		}
	}
	if !strings.Contains(strings.ToLower(err.Error()), "timeout") {
		t.Fatal("missing useful timeout code", err)
	}
}

func TestLiveSMBFilesBrowserAndPreviews(t *testing.T) {
	configPath := os.Getenv("ECHOLOCAL_FILES_SMB_TEST_CONFIG")
	if configPath == "" {
		t.Skip("requires isolated SMB Files fixture")
	}
	s := New(configPath)
	src := NewFilesSource(s, filepath.Join(t.TempDir(), "previews"))
	b := filepicker.New(filepicker.Options{Source: src, Metadata: true, ShowHidden: true})
	if err := b.Navigate(FilesRoot); err != nil {
		t.Fatal("fixture listing failed", err)
	}
	found := false
	for _, e := range b.Entries {
		if e.Name == "sample.mp4" {
			found = true
		}
	}
	if !found {
		t.Fatal("fixture video not listed")
	}
	if err := b.Navigate(FilesRoot + "/folder"); err != nil || b.ParentPath() != FilesRoot {
		t.Fatal("nested navigation", err)
	}
	if _, err := src.List(context.Background(), FilesRoot+"/missing"); err == nil {
		t.Fatal("missing directory accepted")
	}
	if _, err := src.Preview(context.Background(), FilesRoot+"/sample.mp4", 16); err == nil {
		t.Fatal("oversized preview accepted")
	}
	f, err := src.Preview(context.Background(), FilesRoot+"/sample.mp4", 64<<20)
	if err != nil {
		t.Fatal("bounded preview", err)
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Size() < 1000 {
		t.Fatal("preview not readable")
	}
	if names, _ := os.ReadDir(src.TempDir); len(names) != 0 {
		t.Fatal("preview persisted")
	}
	if _, err = f.Seek(4, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	data := make([]byte, 4)
	if _, err = io.ReadFull(f, data); err != nil {
		t.Fatal(err)
	}
	if string(data) != "ftyp" {
		t.Fatal("preview bytes")
	}
}

func TestLiveSMBFilesFailuresAndReconnect(t *testing.T) {
	configPath := os.Getenv("ECHOLOCAL_FILES_SMB_TEST_CONFIG")
	if configPath == "" {
		t.Skip("requires isolated SMB Files fixture")
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal("fixture config")
	}
	var cfg saved
	if json.Unmarshal(raw, &cfg) != nil {
		t.Fatal("fixture config")
	}
	s := fixture(t)
	save := func(c saved) {
		t.Helper()
		if s.Save(Update{Settings: c.Settings, Password: &c.Password}) != nil {
			t.Fatal("fixture save")
		}
	}
	save(cfg)
	src := NewFilesSource(s, t.TempDir())
	bad := cfg
	bad.Password = "invalid-synthetic-password"
	save(bad)
	if _, err := src.List(
		context.Background(),
		FilesRoot,
	); err == nil ||
		!strings.Contains(err.Error(), "LOGON") {
		t.Fatal("bad authentication not explained", err)
	}
	bad = cfg
	bad.Share = "missing-synthetic-share"
	save(bad)
	if _, err := src.List(context.Background(), FilesRoot); err == nil {
		t.Fatal("missing share accepted")
	}
	save(cfg)
	entries, err := src.List(context.Background(), FilesRoot+"/large")
	if err != nil || len(entries) != 1000 {
		t.Fatal("large folder listing incomplete", len(entries), err)
	}
	if _, err := src.List(context.Background(), FilesRoot+"/escape"); err == nil {
		t.Fatal("symlink escaped share")
	}
	b := filepicker.New(filepicker.Options{Source: src, Metadata: true})
	if err = b.Navigate(FilesRoot); err != nil {
		t.Fatal("reconnect", err)
	}
	// SMB servers may not advertise Unix symlinks as reparse points in
	// listings. Regardless of their visible name, neither browse nor open may
	// follow them outside the server-enforced share boundary.
	if _, err := src.Preview(context.Background(), FilesRoot+"/escape/passwd", 16<<20); err == nil {
		t.Fatal("symlink file escaped share")
	}
	f, err := src.Preview(context.Background(), FilesRoot+"/picture.png", 16<<20)
	if err != nil {
		t.Fatal("image preview", err)
	}
	img, err := filesmedia.Image(f, 192, 192)
	f.Close()
	if err != nil || img.Bounds().Dx() > 192 {
		t.Fatal("image decoder", err)
	}
	rawURL, _ := FilesURL(FilesRoot + "/sample.mp3")
	tr, err := NewFileTransport(context.Background(), s, rawURL)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.Close()
	req, _ := http.NewRequest("GET", rawURL, nil)
	req.Header.Set("Range", "bytes=0-31")
	resp, err := tr.RoundTrip(req)
	if err != nil {
		t.Fatal("audio streaming", err)
	}
	data, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 206 || len(data) != 32 {
		t.Fatal("audio range failed", err)
	}
	// Closing an owner/selection lifetime also aborts already-open data reads.
	tr2, _ := NewFileTransport(context.Background(), s, rawURL)
	req, _ = http.NewRequest("GET", rawURL, nil)
	resp, err = tr2.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	if err = tr2.Close(); err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(io.Discard, resp.Body)
	resp.Body.Close()
	if err == nil {
		t.Fatal("closed source kept streaming")
	}
	// A new connection recovers without rebuilding browser or source objects.
	if _, err = src.List(context.Background(), FilesRoot); err != nil {
		t.Fatal("reconnect after cancellation", err)
	}
}

func TestFilesDiagnosticsAreSourceNeutral(t *testing.T) {
	for lang, messages := range errorMessages {
		for _, key := range []string{"stage_open", "stage_read", "missing", "folder", "timeout", "closed", "truncated", "session", "empty", "range", "link"} {
			if messages[key] == "" || strings.Contains(strings.ToLower(messages[key]), "video") {
				t.Fatal("file-source diagnostic must not assume video playback", lang, key)
			}
		}
	}
}
