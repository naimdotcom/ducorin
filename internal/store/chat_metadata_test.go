package store

import (
	"testing"
	"time"
)

func TestChatMetadataMigrationAndCRUD(t *testing.T) {
	database := openTestStore(t)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

	var version int
	if err := database.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != len(migrations) {
		t.Fatalf("user_version = %d, want %d", version, len(migrations))
	}

	empty, err := database.GetChatMetadata("proj-a", "sess-1")
	if err != nil {
		t.Fatal(err)
	}
	if empty.Title != "" || empty.Pinned || empty.Archived {
		t.Fatalf("expected empty metadata, got %+v", empty)
	}

	pinned := true
	meta, err := database.UpdateChatMetadata("proj-a", "sess-1", ChatMetadataUpdate{Pinned: &pinned}, now)
	if err != nil {
		t.Fatal(err)
	}
	if !meta.Pinned || meta.Archived || meta.Title != "" {
		t.Fatalf("after pin: %+v", meta)
	}

	title := "  Custom Chat Title  "
	meta, err = database.UpdateChatMetadata("proj-a", "sess-1", ChatMetadataUpdate{Title: &title}, now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !meta.Pinned || meta.Title != "Custom Chat Title" {
		t.Fatalf("after rename: %+v", meta)
	}

	archived := true
	meta, err = database.UpdateChatMetadata("proj-a", "sess-2", ChatMetadataUpdate{Archived: &archived}, now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if !meta.Archived {
		t.Fatalf("after archive: %+v", meta)
	}

	byProject, err := database.ProjectChatMetadata("proj-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(byProject) != 2 || byProject["sess-1"].Title != "Custom Chat Title" || !byProject["sess-2"].Archived {
		t.Fatalf("project metadata: %+v", byProject)
	}

	all, err := database.AllChatMetadata()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 2 || !all["proj-a/sess-1"].Pinned {
		t.Fatalf("all metadata: %+v", all)
	}

	unpinned := false
	blank := ""
	meta, err = database.UpdateChatMetadata("proj-a", "sess-1", ChatMetadataUpdate{Pinned: &unpinned, Title: &blank}, now.Add(3*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if meta.Pinned || meta.Title != "" || meta.Archived {
		t.Fatalf("after reset: %+v", meta)
	}
	all, err = database.AllChatMetadata()
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 {
		t.Fatalf("expected deleted default row, got %+v", all)
	}
}
