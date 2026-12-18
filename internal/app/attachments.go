package app

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strconv"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/workspace/tool"

	"github.com/egoist/mygo"
)

// maxAttachments bounds how many pictures one message carries.
const maxAttachments = 10

// pendingAttachmentsKey is the app state key holding pictures waiting to be sent.
const pendingAttachmentsKey = "pendingAttachments"

// loadAttachments reads pictures waiting to send from the previous launch.
func (a *App) loadAttachments() {
	if a.store == nil {
		return
	}
	value, ok, err := a.store.LoadState(pendingAttachmentsKey)
	if err != nil || !ok || value == "" {
		return
	}
	var stored map[string][]agent.Attachment
	if json.Unmarshal([]byte(value), &stored) != nil {
		return
	}
	for key, list := range stored {
		id, err := strconv.ParseUint(key, 10, 64)
		if err != nil || len(list) == 0 || a.conversation(id) == nil {
			continue
		}
		if a.attachments == nil {
			a.attachments = map[uint64][]agent.Attachment{}
		}
		a.attachments[id] = list
	}
}

// saveAttachments persists pending pictures for the next launch.
func (a *App) saveAttachments() {
	if a.dataDir == "" {
		return
	}
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	stored := map[string][]agent.Attachment{}
	for id, list := range a.attachments {
		if len(list) > 0 {
			stored[strconv.FormatUint(id, 10)] = list
		}
	}
	data, err := json.Marshal(stored)
	if err != nil {
		return
	}
	if err := a.store.SaveState(pendingAttachmentsKey, string(data)); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
	}
}

// attachmentList returns a conversation's pending attachments.
func (a *App) attachmentList(conv *agent.Conversation) []agent.Attachment {
	if a.attachments == nil {
		a.attachments = map[uint64][]agent.Attachment{}
	}
	return a.attachments[conv.ID]
}

// attachmentNames names a conversation's pending attachments for the composer.
func (a *App) attachmentNames(conv *agent.Conversation) []string {
	list := a.attachmentList(conv)
	names := make([]string, len(list))
	for i, att := range list {
		names[i] = att.Name
	}
	return names
}

// modelAcceptsImages reports whether conv's model is known to take image input.
func (a *App) modelAcceptsImages(conv *agent.Conversation) bool {
	ref := a.modelRef(conv)
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return true
	}
	info, found := a.catalog.LookupInfo(cfg.ID, ref.Model)
	if !found || len(info.Inputs) == 0 {
		return true
	}
	return slices.Contains(info.Inputs, "image")
}

// addAttachmentData queues one picture for conv's next send when the model accepts images.
func (a *App) addAttachmentData(conv *agent.Conversation, name, dataURI, mime string) bool {
	if !a.modelAcceptsImages(conv) {
		a.chatErr = a.text.ErrImageUnsupported()
		a.touchScopes(scopeSidebar)
		return false
	}
	list := a.attachmentList(conv)
	if len(list) >= maxAttachments {
		return false
	}
	a.attachments[conv.ID] = append(list, agent.Attachment{Name: name, Mime: mime, Data: dataURI})
	a.saveAttachments()
	a.touchScopes(scopeChat | scopeSidebar)
	return true
}

// addAttachmentPaths queues image files for conv's next send, reporting the first failure.
func (a *App) addAttachmentPaths(conv *agent.Conversation, paths []string) {
	for _, path := range paths {
		if !tool.IsImagePath(path) {
			continue
		}
		dataURI, mime, err := tool.EncodeImageFile(path)
		if err != nil {
			a.chatErr = a.text.ErrImageFile() + err.Error()
			a.touchScopes(scopeSidebar)
			return
		}
		if !a.addAttachmentData(conv, filepath.Base(path), dataURI, mime) {
			return
		}
	}
}

// removeAttachment drops one pending attachment.
func (a *App) removeAttachment(conv *agent.Conversation, index int) {
	list := a.attachmentList(conv)
	if index < 0 || index >= len(list) {
		return
	}
	a.attachments[conv.ID] = append(list[:index], list[index+1:]...)
	a.saveAttachments()
	a.touchScopes(scopeChat | scopeSidebar)
}

// takeAttachments removes and returns a conversation's pending attachments for a send.
func (a *App) takeAttachments(id uint64) []agent.Attachment {
	list := a.attachmentList(&agent.Conversation{ID: id})
	a.attachments[id] = nil
	a.saveAttachments()
	return list
}

// restoreAttachments puts attachments back after a refused send.
func (a *App) restoreAttachments(id uint64, list []agent.Attachment) {
	if a.attachments == nil {
		a.attachments = map[uint64][]agent.Attachment{}
	}
	a.attachments[id] = append(list, a.attachments[id]...)
	a.saveAttachments()
}

// pickAttachments asks for picture files with the system's picker.
func (a *App) pickAttachments(conv *agent.Conversation) {
	if a.Win == nil {
		return
	}
	win := a.Win
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:   win,
			Title:    a.text.Attach(),
			Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: "Images", Extensions: []string{"png", "jpg", "jpeg", "gif", "webp"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		a.postEvent(attachmentsPickedEvent{conv: conv, paths: paths})
	}()
}

// pasteAttachment queues a picture from the clipboard: an image, or copied image files.
func (a *App) pasteAttachment(conv *agent.Conversation) bool {
	if a.Win == nil {
		return false
	}
	if data := mygo.Clipboard.ReadImage(); len(data) > 0 {
		dataURI, mime, err := tool.EncodeImage(data)
		if err == nil && a.addAttachmentData(conv, "paste.png", dataURI, mime) {
			return true
		}
	}
	paths, err := mygo.Clipboard.ReadFiles()
	if err != nil || len(paths) == 0 {
		return false
	}
	before := len(a.attachmentList(conv))
	a.addAttachmentPaths(conv, paths)
	return len(a.attachmentList(conv)) > before
}
