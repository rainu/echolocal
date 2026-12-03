package openclaw

import (
	"context"
	"encoding/json"
	"testing"
)

func TestAppCannotBorrowNodeOrTalkAuthority(t *testing.T) {
	c := NewNode(t.TempDir()+"/node.json", "test", NodeMetadata{})
	c.rpc = newRPCLink(nil)
	c.granted = []string{"operator.admin"}
	if _, err := c.BindApp(); err == nil {
		t.Fatal("Node became operator")
	}
	c = New(t.TempDir()+"/ui.json", "test")
	c.rpc = newRPCLink(nil)
	c.granted = []string{"operator.sessions.read"}
	b, err := c.BindApp()
	if err != nil {
		t.Fatal(err)
	}
	if err = b.Call(
		context.Background(),
		"chat.send",
		nil,
		nil,
	); err == nil ||
		err.Error() != "app_scope_required" {
		t.Fatal("read grant permitted write")
	}
	if err = b.Call(
		context.Background(),
		"config.set",
		nil,
		nil,
	); err == nil ||
		err.Error() != "rpc_method_not_allowed" {
		t.Fatal("method fence")
	}
	c.rpc = newRPCLink(nil)
	if err = b.Call(
		context.Background(),
		"sessions.list",
		nil,
		nil,
	); err == nil ||
		err.Error() != "app_connection_changed" {
		t.Fatal("reconnect transferred request")
	}
}
func TestAppInvalidationsContainNoPayloadAndCloseWithSocket(t *testing.T) {
	c := New(t.TempDir()+"/ui.json", "test")
	c.rpc = newRPCLink(nil)
	b, _ := c.BindApp()
	updates, done, err := b.Updates()
	if err != nil {
		t.Fatal(err)
	}
	defer done()
	c.rpc.event(
		frame{
			Event:   "session.message",
			Payload: json.RawMessage(`{"text":"synthetic-private-content"}`),
		},
	)
	select {
	case <-updates:
	default:
		t.Fatal("missing invalidation")
	}
	c.rpc.close()
	if _, ok := <-updates; ok {
		t.Fatal("subscription survived disconnect")
	}
}

func TestTalkConversationBindingCannotAdoptNewSocketOrWriteWithReadGrant(t *testing.T) {
	c := New(t.TempDir()+"/ui.json", "test")
	c.saved.Talk = true
	c.rpc = newRPCLink(nil)
	c.granted = []string{"operator.sessions.read"}
	talk := &TalkBinding{client: c, link: c.rpc}
	app, err := talk.BindApp()
	if err != nil || app.link != talk.link {
		t.Fatal("not exact talk socket", err)
	}
	if err = app.Call(
		context.Background(),
		"chat.send",
		nil,
		nil,
	); err == nil ||
		err.Error() != "app_scope_required" {
		t.Fatal("widened read grant", err)
	}
	c.rpc = newRPCLink(nil)
	if _, err = talk.BindApp(); err == nil {
		t.Fatal("adopted replacement socket")
	}
	if err = app.Call(
		context.Background(),
		"chat.history",
		nil,
		nil,
	); err == nil ||
		err.Error() != "app_connection_changed" {
		t.Fatal("old observer crossed reconnect", err)
	}
}

func TestCreationUsesOnlyOperatorWriteGrant(t *testing.T) {
	if appScope("sessions.create") != "write" || appScope("agents.list") != "read" {
		t.Fatal("incorrect scope")
	}
	c := New(t.TempDir()+"/ui.json", "test")
	c.rpc = newRPCLink(nil)
	c.granted = []string{"operator.sessions.read"}
	b, _ := c.BindApp()
	if err := b.Call(
		context.Background(),
		"sessions.create",
		nil,
		nil,
	); err == nil ||
		err.Error() != "app_scope_required" {
		t.Fatal("creation borrowed write authority", err)
	}
}
