package store

import (
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
)

const blobRefPrefix = "blob:"

// sqlExecer is the shared Exec surface of a database and a transaction.
type sqlExecer interface {
	Exec(query string, args ...any) (sql.Result, error)
}

// encodeMessage stores inline images as content-addressed blobs and encodes the message.
func encodeMessage(exec sqlExecer, m *agent.Message) (partsJSON, metaJSON string, err error) {
	parts := m.Parts
	if len(parts) == 0 && m.Text != "" {
		parts = []agent.Part{{Type: agent.PartText, Text: m.Text}}
	}
	encoded := append([]agent.Part(nil), parts...)
	for i := range encoded {
		if strings.HasPrefix(encoded[i].Image, "data:") {
			ref, stored, err := storeBlob(exec, encoded[i].Image)
			if err != nil {
				return "", "", err
			}
			if stored {
				encoded[i].Image = ref
			}
		}
		if len(encoded[i].Images) > 0 {
			images := append([]string(nil), encoded[i].Images...)
			changed := false
			for j, image := range images {
				if !strings.HasPrefix(image, "data:") {
					continue
				}
				ref, stored, err := storeBlob(exec, image)
				if err != nil {
					return "", "", err
				}
				if stored {
					images[j] = ref
					changed = true
				}
			}
			if changed {
				encoded[i].Images = images
			}
		}
	}
	encodedParts, err := json.Marshal(encoded)
	if err != nil {
		return "", "", err
	}
	if m.Meta != nil {
		encodedMeta, err := json.Marshal(m.Meta)
		if err != nil {
			return "", "", err
		}
		metaJSON = string(encodedMeta)
	}
	return string(encodedParts), metaJSON, nil
}

// storeBlob saves a data URI's bytes under their sha256 id and returns its reference.
func storeBlob(exec sqlExecer, uri string) (string, bool, error) {
	mime, data, ok := decodeDataURI(uri)
	if !ok {
		return "", false, nil
	}
	sum := sha256.Sum256(data)
	id := hex.EncodeToString(sum[:])
	if _, err := exec.Exec(
		"INSERT OR IGNORE INTO blobs (id, mime, data, created_at) VALUES (?, ?, ?, ?)",
		id, mime, data, time.Now().UnixMilli(),
	); err != nil {
		return "", false, err
	}
	return blobRefPrefix + id, true, nil
}

// decodeDataURI decodes a base64 data URI into its media type and bytes.
func decodeDataURI(uri string) (mime string, data []byte, ok bool) {
	rest, found := strings.CutPrefix(uri, "data:")
	if !found {
		return "", nil, false
	}
	meta, payload, found := strings.Cut(rest, ",")
	if !found || !strings.HasSuffix(meta, ";base64") {
		return "", nil, false
	}
	mime = strings.TrimSuffix(meta, ";base64")
	if mime == "" {
		mime = "application/octet-stream"
	}
	decoded, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		return "", nil, false
	}
	return mime, decoded, true
}

// textParts reads a message's parts and resolves blob references to data URIs.
func (s *Store) textParts(value string, blobs map[string]string) []agent.Part {
	var stored []agent.Part
	if err := json.Unmarshal([]byte(value), &stored); err != nil {
		return nil
	}
	for i := range stored {
		stored[i].Image = s.resolveBlob(stored[i].Image, blobs)
		for j := range stored[i].Images {
			stored[i].Images[j] = s.resolveBlob(stored[i].Images[j], blobs)
		}
	}
	return stored
}

// resolveBlob turns one blob reference back into a data URI, caching the decoded value.
func (s *Store) resolveBlob(value string, blobs map[string]string) string {
	id, ok := strings.CutPrefix(value, blobRefPrefix)
	if !ok {
		return value
	}
	if uri, found := blobs[id]; found {
		return uri
	}
	var mime string
	var data []byte
	if err := s.db.QueryRow("SELECT mime, data FROM blobs WHERE id = ?", id).Scan(&mime, &data); err != nil {
		return ""
	}
	uri := "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	blobs[id] = uri
	return uri
}
