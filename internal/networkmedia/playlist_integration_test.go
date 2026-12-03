package networkmedia

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/ygelfand/libcountertop/pkg/media/cast"
	"github.com/ygelfand/libcountertop/pkg/media/localvideo"
	"github.com/ygelfand/libcountertop/pkg/media/urlplayer"
)

// This opt-in test must use an isolated read-only fixture share containing
// first.mp4 and second.mp4, never a personal share. No fixture credentials or
// network locations are embedded in the repository or reported by the test.
func TestVideoPlaylistSMBFixture(t *testing.T) {
	configPath := os.Getenv("ECHOLOCAL_PLAYLIST_SMB_TEST_CONFIG")
	if configPath == "" {
		t.Skip("set ECHOLOCAL_PLAYLIST_SMB_TEST_CONFIG to an isolated fixture")
	}
	s := New(configPath)
	tr := NewTransport(s, nil)
	reader := &playlistReader{client: &http.Client{Transport: tr}}
	q := localvideo.NewPlaylist(Wrap(reader, s, tr))
	if err := q.LoadLinks([]string{"smb://media/first.mp4", "smb://media/second.mp4"}); err != nil {
		t.Fatal("first SMB item failed")
	}
	if len(reader.data) != 1 {
		t.Fatal("first item not read")
	}
	reader.state.Ended = true
	q.Tick()
	if len(reader.data) != 2 || bytes.Equal(reader.data[0], reader.data[1]) {
		t.Fatal("ordered distinct SMB sequence failed")
	}
	for _, data := range reader.data {
		if len(data) < 1000 || string(data[4:8]) != "ftyp" {
			t.Fatal("fixture is not MP4")
		}
	}
	reader.state.Ended = true
	q.Tick()
	q.Tick()
	if len(reader.data) != 2 || q.Snapshot().State != "idle" {
		t.Fatal("SMB sequence repeated or did not finish")
	}
	if err := q.LoadLinks([]string{"smb://media/missing.mp4", "smb://media/second.mp4"}); err == nil {
		t.Fatal("missing SMB video accepted")
	}
	q.Tick()
	if len(reader.data) != 2 || q.Snapshot().State != "error" {
		t.Fatal("failed SMB item advanced")
	}
	if err := q.LoadLinks([]string{"smb://media/first.mp4"}); err != nil || len(reader.data) != 3 {
		t.Fatal("SMB failure wedged later playback")
	}
}

type playlistReader struct {
	client *http.Client
	data   [][]byte
	state  urlplayer.Snapshot
}

func (p *playlistReader) Load(m cast.Media, _ time.Duration, _ bool) error {
	response, err := p.client.Get(m.URL())
	if err != nil {
		return err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return err
	}
	p.data = append(p.data, data)
	p.state = urlplayer.Snapshot{State: "playing"}
	return nil
}
func (p *playlistReader) Play() error                  { return nil }
func (p *playlistReader) Pause() error                 { return nil }
func (p *playlistReader) Stop() error                  { p.state = urlplayer.Snapshot{State: "idle"}; return nil }
func (p *playlistReader) Seek(time.Duration) error     { return nil }
func (p *playlistReader) Snapshot() urlplayer.Snapshot { return p.state }
