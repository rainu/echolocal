package networkmedia

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"

	smb2 "github.com/cloudsoda/go-smb2"
	"github.com/ygelfand/libcountertop/pkg/media/smburl"

	"github.com/ygelfand/echolocal/internal/filepicker"
)

// FilesRoot is an opaque location identifier, never an OS directory or a server.
const FilesRoot = "/@smb"

// FilesSource reuses the saved connection and credential handling. Nothing is
// mounted and no arbitrary server/share selection is accepted by the browser.
type FilesSource struct {
	Store   *Store
	TempDir string
	slots   chan struct{}
}

func NewFilesSource(s *Store, tempDir string) *FilesSource {
	return &FilesSource{Store: s, TempDir: tempDir, slots: make(chan struct{}, 2)}
}
func (s *FilesSource) Location() filepicker.Location {
	return filepicker.Location{Label: Labels()["files_location"], Path: FilesRoot}
}
func (s *FilesSource) Available() bool {
	cfg, err := s.Store.snapshot()
	return err == nil && cfg.Enabled
}
func filesPath(name string, root bool) (string, error) {
	if name == FilesRoot && root {
		return ".", nil
	}
	if !strings.HasPrefix(name, FilesRoot+"/") {
		return "", filepicker.ErrUnavailable
	}
	rel := strings.TrimPrefix(name, FilesRoot+"/")
	if !smburl.Path(rel) || path.Clean(rel) != rel {
		return "", filepicker.ErrUnavailable
	}
	return rel, nil
}

// FilesURL contains only the fixed alias and share-relative path, never a host
// or credentials. The caller must additionally restrict playback to this URL.
func FilesURL(name string) (string, error) {
	rel, err := filesPath(name, false)
	if err != nil {
		return "", err
	}
	return (&url.URL{Scheme: "https", Host: smburl.Host, Path: "/" + rel}).String(), nil
}
func (s *FilesSource) List(parent context.Context, name string) ([]filepicker.Entry, error) {
	rel, err := filesPath(name, true)
	if err != nil {
		return nil, err
	}
	cfg, changes, err := s.Store.filesSnapshot()
	if err != nil {
		return nil, publicError(playbackDiagnostic("config", "config", "INVALID_SOURCE_SETTINGS"))
	}
	if !cfg.Enabled {
		return nil, publicError(playbackDiagnostic("disabled", "config", "SOURCE_DISABLED"))
	}
	life, done := sourceLifetime(parent, changes)
	defer done()
	ctx, cancel := context.WithTimeout(life, 15*time.Second)
	defer cancel()
	select {
	case s.slots <- struct{}{}:
		defer func() { <-s.slots }()
	case <-ctx.Done():
		return nil, publicError(category(ctx.Err(), "connect"))
	}
	deadline, _ := ctx.Deadline()
	failed := func(e error, stage string) error {
		return publicError(category(deadlineError(ctx, deadline, e), stage))
	}
	conn, err := (&net.Dialer{Timeout: 5 * time.Second}).DialContext(
		ctx,
		"tcp",
		net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port)),
	)
	if err != nil {
		return nil, failed(err, "connect")
	}
	_ = conn.SetDeadline(deadline)
	stop := context.AfterFunc(ctx, func() { _ = conn.Close() })
	closeConn := sync.OnceFunc(func() { stop(); _ = conn.Close() })
	defer closeConn()
	d := smb2.Dialer{
		MaxCreditBalance: 16,
		Negotiator:       smb2.Negotiator{RequireMessageSigning: true},
		Initiator: &smb2.NTLMInitiator{
			User:     cfg.Username,
			Password: cfg.Password,
			Domain:   cfg.Domain,
		},
	}
	session, err := d.DialConn(ctx, conn, cfg.Host)
	if err != nil {
		return nil, failed(err, "auth")
	}
	share, err := session.WithContext(ctx).Mount(cfg.Share)
	if err != nil {
		return nil, failed(err, "mount")
	}
	share = share.WithContext(ctx)
	if rel != "." {
		parts := strings.Split(rel, "/")
		for i := range parts {
			fi, e := share.Lstat(strings.Join(parts[:i+1], "/"))
			if e != nil {
				return nil, failed(e, "metadata")
			}
			if !fi.IsDir() || unsafeMode(fi.Mode()) {
				return nil, publicError(
					playbackDiagnostic("link", "metadata", "NOT_A_REGULAR_DIRECTORY"),
				)
			}
		}
	}
	f, err := share.Open(rel)
	if err != nil {
		return nil, failed(err, "open")
	}
	// Do not call File.Stat (oversized QUERY_INFO on low-credit servers).
	var entries []filepicker.Entry
	count := 0
	for {
		if ctx.Err() != nil {
			return nil, failed(ctx.Err(), "metadata")
		}
		items, e := f.Readdir(128)
		count += len(items)
		if count > filepicker.MaxEntries {
			return nil, publicError(Labels()["files_limit"])
		}
		for _, fi := range items {
			if _, e := filesPath(FilesRoot+"/"+fi.Name(), false); e != nil {
				continue
			}
			if unsafeMode(fi.Mode()) || !fi.IsDir() && !fi.Mode().IsRegular() {
				continue
			}
			entries = append(
				entries,
				filepicker.Entry{
					Name:      fi.Name(),
					Directory: fi.IsDir(),
					Size:      fi.Size(),
					Modified:  fi.ModTime(),
				},
			)
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return nil, failed(e, "metadata")
		}
		if len(items) == 0 {
			break
		}
	}
	return entries, nil
}
func unsafeMode(m os.FileMode) bool {
	return m&(os.ModeSymlink|os.ModeIrregular|os.ModeDevice|os.ModeNamedPipe|os.ModeSocket) != 0
}

// Preview materializes only eligible bounded images/video thumbnails. The file
// is unlinked immediately and owned by the caller; navigation cancels download.
// Playback uses range streaming instead and never copies a complete video.
func (s *FilesSource) Preview(ctx context.Context, name string, limit int64) (*os.File, error) {
	raw, err := FilesURL(name)
	if err != nil || limit < 1 || limit > 64<<20 {
		return nil, filepicker.ErrUnavailable
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, filepicker.ErrUnavailable
	}
	transport, err := NewFileTransport(ctx, s.Store, raw)
	if err != nil {
		return nil, err
	}
	defer transport.Close()
	resp, err := transport.RoundTrip(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK || resp.ContentLength < 1 || resp.ContentLength > limit {
		return nil, filepicker.ErrUnavailable
	}
	if err = os.MkdirAll(s.TempDir, 0700); err != nil {
		return nil, filepicker.ErrUnavailable
	}
	f, err := os.CreateTemp(s.TempDir, "preview-*")
	if err != nil {
		return nil, filepicker.ErrUnavailable
	}
	if err = os.Remove(f.Name()); err != nil {
		f.Close()
		return nil, filepicker.ErrUnavailable
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
		}
	}()
	n, err := io.Copy(f, io.LimitReader(resp.Body, limit+1))
	if err != nil || n > limit || n != resp.ContentLength || ctx.Err() != nil {
		return nil, filepicker.ErrUnavailable
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, filepicker.ErrUnavailable
	}
	ok = true
	return f, nil
}

// FileTransport denies decoder requests for other URLs, embedded references,
// redirects and ordinary HTTP fallback. Only the selected share file is readable.
type FileTransport struct {
	source *Transport
	url    string
	ctx    context.Context
	cancel context.CancelFunc
}

func (s *Store) filesSnapshot() (saved, <-chan struct{}, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.current, s.changes, s.loadErr
}

func sourceLifetime(
	parent context.Context,
	changes <-chan struct{},
) (context.Context, context.CancelFunc) {
	ctx, cancel := context.WithCancel(parent)
	go func() {
		select {
		case <-changes:
			cancel()
		case <-ctx.Done():
		}
	}()
	return ctx, cancel
}

// Capture configuration once. Saving or disconnecting cancels every pending
// request; later ranges cannot silently switch credentials or share underneath
// an already-open file.
func NewFileTransport(parent context.Context, s *Store, raw string) (*FileTransport, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != smburl.Host || u.User != nil ||
		u.RawQuery != "" || u.Fragment != "" || !smburl.Path(strings.TrimPrefix(u.Path, "/")) {
		return nil, filepicker.ErrUnavailable
	}
	cfg, changes, err := s.filesSnapshot()
	if err != nil || !cfg.Enabled {
		return nil, filepicker.ErrUnavailable
	}
	ctx, cancel := sourceLifetime(parent, changes)
	frozen := &Store{current: cfg}
	return &FileTransport{
		source: NewTransport(frozen, nil),
		url:    raw,
		ctx:    ctx,
		cancel: cancel,
	}, nil
}
func (t *FileTransport) Close() error { t.cancel(); return nil }

// Done closes when the selection is closed, navigation is cancelled or source
// configuration changes. Players stop even if their decoder already buffered
// the complete file and would otherwise issue no further network requests.
func (t *FileTransport) Done() <-chan struct{} { return t.ctx.Done() }
func (t *FileTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.String() != t.url || r.Method != http.MethodGet {
		return nil, filepicker.ErrUnavailable
	}
	ctx, cancel := context.WithCancel(r.Context())
	stop := context.AfterFunc(t.ctx, cancel)
	if t.ctx.Err() != nil {
		cancel()
	}
	resp, err := t.source.RoundTrip(r.Clone(ctx))
	if err != nil {
		stop()
		cancel()
		return nil, err
	}
	resp.Body = &fileBody{ReadCloser: resp.Body, done: func() { stop(); cancel() }}
	return resp, nil
}

type fileBody struct {
	io.ReadCloser
	done func()
}

func (b *fileBody) Close() error { defer b.done(); return b.ReadCloser.Close() }
