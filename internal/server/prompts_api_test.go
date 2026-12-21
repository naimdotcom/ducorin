package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"ducorin/internal/store"
)

func TestPromptsEndpoints(t *testing.T) {
	database, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { database.Close() })

	mux := http.NewServeMux()
	(&promptsAPI{store: database}).register(mux)

	// Create
	createReq := httptest.NewRequest(http.MethodPost, "/api/prompts", bytes.NewBufferString(`{"title":"Summarize","body":"Summarize the diff"}`))
	createRec := httptest.NewRecorder()
	mux.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusOK {
		t.Fatalf("POST /api/prompts = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	var created store.SavedPrompt
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.ID == 0 || created.Title != "Summarize" {
		t.Fatalf("unexpected created prompt: %+v", created)
	}

	// List
	listReq := httptest.NewRequest(http.MethodGet, "/api/prompts", nil)
	listRec := httptest.NewRecorder()
	mux.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /api/prompts = %d", listRec.Code)
	}
	var list []store.SavedPrompt
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != created.ID {
		t.Fatalf("unexpected list: %+v", list)
	}

	// Update
	updateReq := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/prompts/%d", created.ID), bytes.NewBufferString(`{"title":"Short summary","body":"Summarize in 3 bullets"}`))
	updateRec := httptest.NewRecorder()
	mux.ServeHTTP(updateRec, updateReq)
	if updateRec.Code != http.StatusOK {
		t.Fatalf("PUT /api/prompts = %d, body = %s", updateRec.Code, updateRec.Body.String())
	}

	// Validation & Not Found
	badReq := httptest.NewRequest(http.MethodPost, "/api/prompts", bytes.NewBufferString(`{"title":"","body":"x"}`))
	badRec := httptest.NewRecorder()
	mux.ServeHTTP(badRec, badReq)
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("POST empty title = %d, want 400", badRec.Code)
	}

	missingReq := httptest.NewRequest(http.MethodDelete, "/api/prompts/9999", nil)
	missingRec := httptest.NewRecorder()
	mux.ServeHTTP(missingRec, missingReq)
	if missingRec.Code != http.StatusNotFound {
		t.Fatalf("DELETE missing = %d, want 404", missingRec.Code)
	}

	// Delete
	delReq := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/prompts/%d", created.ID), nil)
	delRec := httptest.NewRecorder()
	mux.ServeHTTP(delRec, delReq)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE /api/prompts = %d, body = %s", delRec.Code, delRec.Body.String())
	}
}
