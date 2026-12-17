package store

import (
	"errors"
	"testing"
	"time"
)

func TestSavedPromptsCRUD(t *testing.T) {
	database := openTestStore(t)
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

	if _, err := database.CreatePrompt("  ", "body", now); !errors.Is(err, ErrEmptyPromptTitle) {
		t.Fatalf("empty title err = %v, want ErrEmptyPromptTitle", err)
	}
	if _, err := database.CreatePrompt("Title", " \n ", now); !errors.Is(err, ErrEmptyPromptBody) {
		t.Fatalf("empty body err = %v, want ErrEmptyPromptBody", err)
	}

	first, err := database.CreatePrompt("  Review PR  ", "Check for edge cases", now)
	if err != nil {
		t.Fatal(err)
	}
	if first.Title != "Review PR" || first.Body != "Check for edge cases" {
		t.Fatalf("created = %+v", first)
	}

	second, err := database.CreatePrompt("Write tests", "Add unit tests for this change", now.Add(time.Minute))
	if err != nil {
		t.Fatal(err)
	}

	list, err := database.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != second.ID || list[1].ID != first.ID {
		t.Fatalf("list = %+v", list)
	}

	updated, err := database.UpdatePrompt(first.ID, "Review carefully", "Check locks and tests", now.Add(2*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if updated.Title != "Review carefully" || updated.Body != "Check locks and tests" {
		t.Fatalf("updated = %+v", updated)
	}

	if _, err := database.UpdatePrompt(9999, "Missing", "Body", now); !errors.Is(err, ErrPromptNotFound) {
		t.Fatalf("update missing err = %v, want ErrPromptNotFound", err)
	}

	if err := database.DeletePrompt(first.ID); err != nil {
		t.Fatal(err)
	}
	if err := database.DeletePrompt(first.ID); !errors.Is(err, ErrPromptNotFound) {
		t.Fatalf("delete missing err = %v, want ErrPromptNotFound", err)
	}

	list, err = database.ListPrompts()
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != second.ID {
		t.Fatalf("list after delete = %+v", list)
	}
}
