package api

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"

	"cashcache/internal/auth"
	"cashcache/internal/crypto"
	"cashcache/internal/domain"
	"cashcache/internal/store"
)

const (
	maxVaultDocBytes = 10 << 20 // 10 MiB
	vaultPurpose     = "document-vault"
)

var allowedVaultMIMEs = map[string]bool{
	"application/pdf":  true,
	"image/png":        true,
	"image/jpeg":       true,
	"image/webp":       true,
	"text/plain":       true,
	"text/csv":         true,
	"application/json": true,
}

func (s *Server) vaultDir() string {
	base := s.dataDir
	if base == "" {
		base = "./data"
	}
	return filepath.Join(base, "vault")
}

func detectSafeDocMIME(filename string, raw []byte) string {
	detected := http.DetectContentType(raw)
	if base := strings.Split(detected, ";")[0]; allowedVaultMIMEs[base] {
		return base
	}
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".pdf":
		return "application/pdf"
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".csv":
		return "text/csv"
	case ".txt":
		return "text/plain"
	case ".json":
		return "application/json"
	}
	return ""
}

func (s *Server) userVaultCipher(r *http.Request, userID string) (*crypto.Cipher, error) {
	if s.cipher == nil {
		return nil, fmt.Errorf("encryption cipher unavailable")
	}
	u, err := s.store.GetUserByID(r.Context(), userID)
	if err != nil || u.EncryptedDEK == nil || *u.EncryptedDEK == "" {
		return nil, fmt.Errorf("user DEK unavailable")
	}
	dek, err := crypto.UnwrapUserDEK(s.cipher, userID, *u.EncryptedDEK)
	if err != nil {
		return nil, err
	}
	defer clear(dek)
	return crypto.DerivePurposeCipher(dek, vaultPurpose)
}

func (s *Server) handleListDocuments(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	entityType := strings.TrimSpace(r.URL.Query().Get("entity_type"))
	entityID := strings.TrimSpace(r.URL.Query().Get("entity_id"))
	docs, err := s.store.ListDocuments(r.Context(), user.ID, entityType, entityID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to list documents")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": docs})
}

func (s *Server) handleUploadDocument(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	if err := r.ParseMultipartForm(maxVaultDocBytes); err != nil {
		writeError(w, http.StatusBadRequest, "multipart upload required (max 10 MB)")
		return
	}
	entityType := strings.ToLower(strings.TrimSpace(r.FormValue("entity_type")))
	switch entityType {
	case "transaction", "account", "mortgage", "general":
	case "":
		entityType = "general"
	default:
		writeError(w, http.StatusBadRequest, "invalid entity_type")
		return
	}
	entityID := strings.TrimSpace(r.FormValue("entity_id"))
	if entityID == "" {
		entityID = "general"
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file field is required")
		return
	}
	defer file.Close()

	raw, err := io.ReadAll(io.LimitReader(file, maxVaultDocBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read upload")
		return
	}
	if len(raw) == 0 || len(raw) > maxVaultDocBytes {
		writeError(w, http.StatusBadRequest, "file must be between 1 byte and 10 MB")
		return
	}
	filename := filepath.Base(strings.TrimSpace(header.Filename))
	if filename == "" || filename == "." || filename == ".." {
		filename = "document"
	}
	mime := detectSafeDocMIME(filename, raw)
	if mime == "" {
		writeError(w, http.StatusBadRequest, "unsupported file type (allowed: PDF, PNG, JPG, WEBP, CSV, TXT, JSON)")
		return
	}

	vaultCipher, err := s.userVaultCipher(r, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "vault encryption unavailable")
		return
	}
	docID := domain.NewID()
	aad := []byte(vaultPurpose + ":" + user.ID + ":" + docID)
	encBase64, err := vaultCipher.EncryptBytesWithAAD(raw, aad)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encrypt document")
		return
	}

	sum := sha256.Sum256(raw)
	dir := s.vaultDir()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create vault directory")
		return
	}
	storageKey := docID + ".enc"
	if err := os.WriteFile(filepath.Join(dir, storageKey), []byte(encBase64), 0o600); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to persist encrypted document")
		return
	}

	doc := &domain.DocumentMeta{
		ID:          docID,
		OwnerUserID: user.ID,
		EntityType:  entityType,
		EntityID:    entityID,
		Filename:    filename,
		MimeType:    mime,
		SizeBytes:   int64(len(raw)),
		SHA256Hex:   hex.EncodeToString(sum[:]),
		StorageKey:  storageKey,
		Notes:       strings.TrimSpace(r.FormValue("notes")),
	}
	if err := s.store.CreateDocument(r.Context(), doc); err != nil {
		_ = os.Remove(filepath.Join(dir, storageKey))
		writeError(w, http.StatusInternalServerError, "failed to save document metadata")
		return
	}
	writeJSON(w, http.StatusCreated, doc)
}

func (s *Server) handleDownloadDocument(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	doc, err := s.store.GetDocument(r.Context(), id)
	if err != nil || doc.OwnerUserID != user.ID {
		writeError(w, http.StatusNotFound, "document not found")
		return
	}
	encBytes, err := os.ReadFile(filepath.Join(s.vaultDir(), filepath.Base(doc.StorageKey)))
	if err != nil {
		writeError(w, http.StatusNotFound, "document blob unavailable")
		return
	}
	vaultCipher, err := s.userVaultCipher(r, user.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "vault decryption unavailable")
		return
	}
	aad := []byte(vaultPurpose + ":" + user.ID + ":" + doc.ID)
	plain, err := vaultCipher.DecryptBytesWithAAD(string(encBytes), aad)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to decrypt document")
		return
	}
	setDownloadHeaders(w, doc.MimeType, doc.Filename)
	_, _ = w.Write(plain)
}

func (s *Server) handleDeleteDocument(w http.ResponseWriter, r *http.Request) {
	user, ok := auth.UserFromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}
	id := chi.URLParam(r, "id")
	doc, err := s.store.GetDocument(r.Context(), id)
	if err != nil || doc.OwnerUserID != user.ID {
		writeError(w, http.StatusNotFound, "document not found")
		return
	}
	if err := s.store.DeleteDocument(r.Context(), id); err != nil {
		if err == store.ErrNotFound {
			writeError(w, http.StatusNotFound, "document not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "failed to delete document")
		return
	}
	_ = os.Remove(filepath.Join(s.vaultDir(), filepath.Base(doc.StorageKey)))
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true})
}
