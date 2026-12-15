package app

import (
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/storage/store"
)

// Attachments ride on the next send and clear; a text-only model refuses them.
func TestAttachmentsRideNextSend(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	if !a.addAttachmentData(conv, "cat.png", "data:image/jpeg;base64,AAAA", "image/jpeg") {
		t.Fatal("attach refused")
	}
	if names := a.attachmentNames(conv); len(names) != 1 || names[0] != "cat.png" {
		t.Fatalf("names %v", names)
	}
	a.send(conv, "describe")
	user := conv.Messages[0]
	hasImage := false
	for _, part := range user.Parts {
		if part.Type == agent.PartImage {
			hasImage = true
		}
	}
	if !hasImage {
		t.Fatalf("user parts %+v", user.Parts)
	}
	if len(a.attachmentList(conv)) != 0 {
		t.Error("attachments not consumed")
	}
	a.removeAttachment(conv, 0)
}

func TestAttachmentGatedByModel(t *testing.T) {
	a := newTestApp(t)
	catalog, err := provider.ParseCatalog([]byte(`{"test":{"models":{"test":{"capabilities":{"input":["text"]}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	a.catalog = catalog
	conv := a.current()
	if a.addAttachmentData(conv, "cat.png", "data:image/jpeg;base64,AAAA", "image/jpeg") {
		t.Fatal("text-only model accepted an image")
	}
	if a.chatErr == "" {
		t.Error("no refusal shown")
	}
}

// Pending attachments come back after a restart until they are sent or removed.
func TestPendingAttachmentsPersist(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	conv := a.current()
	a.saveChats()
	if !a.addAttachmentData(conv, "cat.png", "data:image/jpeg;base64,AAAA", "image/jpeg") {
		t.Fatal("attach refused")
	}
	a.Close()

	b := New()
	b.dataDir = a.dataDir
	defer b.Close()
	s, err := store.Open(a.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	b.store = s
	b.loadChats()
	b.loadAttachments()
	if len(b.chats) != 1 {
		t.Fatalf("chats %+v", b.chats)
	}
	names := b.attachmentNames(b.chats[0])
	if len(names) != 1 || names[0] != "cat.png" {
		t.Errorf("restored attachments %v", names)
	}
}
