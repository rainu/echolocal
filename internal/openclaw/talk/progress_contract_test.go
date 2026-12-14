package talk

import "testing"

// Native tool progress is not an implemented protocol. Unknown detail must
// neither clear the real delegation nor enter captions/provider audio.
func TestNativeUnnegotiatedProgressKeepsGenericWorking(t *testing.T) {
	s, d, ctx := nativeHarness(t)
	s.nativeEnabled.Store(true)
	input := s.controlLink(ctx).Received
	input([]byte(`{"type":"session.delegation.created","delegation":{"id":"current","target":"client"}}`))
	eventually(t, func() bool { return s.native.delegations.Load() == 1 })
	for _, event := range []string{
		`{"type":"tool.progress","delegation_id":"current","category":"search","title":"private-marker","args":{"token":"private-marker"}}`,
		`{"type":"tool.result","delegation_id":"current","result":"private-marker"}`,
		`{"type":"tool.progress","delegation_id":"old","run_id":"unrelated","phase":"end","category":"private-marker"}`,
	} {
		input([]byte(event))
	}
	input([]byte(`{"type":"turn.done","turn":{"role":"assistant","id":"barrier","transcript":"synthetic barrier"}}`))
	eventually(t, func() bool { return s.native.responses.Load() == 1 && len(s.native.transcripts) == 1 })
	if got := s.AgentActivity(); !got.Available || !got.Working || s.native.results.Load() != 0 {
		t.Fatal("unnegotiated progress changed outstanding work")
	}
	if d.stops.Load() != 0 || len(s.native.transcripts) != 1 {
		t.Fatal("unnegotiated progress affected playback or captions")
	}
	item := <-s.native.transcripts
	if item.text != "synthetic barrier" {
		t.Fatal("raw progress leaked to captions")
	}
	input([]byte(`{"type":"session.commentary.appended","delegation_id":"current"}`))
	eventually(t, func() bool { return s.native.results.Load() == 1 })
	eventually(t, func() bool { return !s.AgentActivity().Working })
}
