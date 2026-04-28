package handlers

import (
	"database/sql"
	"testing"
	"time"
)

func TestResolveLinkStatusPaused(t *testing.T) {
	now := time.Date(2026, 4, 2, 10, 0, 0, 0, time.Local)
	expiration := now.Add(24 * time.Hour)

	active, statusCode, statusLabel, submissionCount, remaining := resolveLinkStatus(
		now,
		expiration,
		0,
		2,
		false,
		true,
	)

	if active {
		t.Fatalf("expected paused link to be inactive")
	}
	if statusCode != linkStatusPaused {
		t.Fatalf("expected status %q, got %q", linkStatusPaused, statusCode)
	}
	if statusLabel != "已暂停" {
		t.Fatalf("expected paused label, got %q", statusLabel)
	}
	if submissionCount != 0 || remaining != 2 {
		t.Fatalf("expected submission count 0 and remaining 2, got %d and %d", submissionCount, remaining)
	}
}

func TestResolveLinkStatusUsedUpTakesPriorityOverPaused(t *testing.T) {
	now := time.Date(2026, 4, 2, 10, 0, 0, 0, time.Local)
	expiration := now.Add(24 * time.Hour)

	active, statusCode, _, submissionCount, remaining := resolveLinkStatus(
		now,
		expiration,
		1,
		1,
		false,
		true,
	)

	if active {
		t.Fatalf("expected used-up link to be inactive")
	}
	if statusCode != linkStatusUsedUp {
		t.Fatalf("expected status %q, got %q", linkStatusUsedUp, statusCode)
	}
	if submissionCount != 1 || remaining != 0 {
		t.Fatalf("expected submission count 1 and remaining 0, got %d and %d", submissionCount, remaining)
	}
}

func TestParseLinkExpirationInputSupportsDateTimeLocal(t *testing.T) {
	expiration, err := parseLinkExpirationInput("2026-04-03T18:30")
	if err != nil {
		t.Fatalf("expected datetime-local input to parse, got error: %v", err)
	}

	if expiration.Year() != 2026 || expiration.Month() != 4 || expiration.Day() != 3 {
		t.Fatalf("unexpected parsed date: %v", expiration)
	}
	if expiration.Hour() != 18 || expiration.Minute() != 30 {
		t.Fatalf("unexpected parsed time: %v", expiration)
	}
}

func TestSerializeLinkRecordMarksDeletedLink(t *testing.T) {
	now := time.Date(2026, 4, 2, 10, 0, 0, 0, time.Local)
	deletedAt := now.Add(-2 * time.Hour)
	record := linkRecord{
		ID:              7,
		UserID:          12,
		Hash:            "deadbeefcafebabe",
		Expiration:      now.Add(24 * time.Hour),
		IsPaused:        false,
		IsDeleted:       true,
		MaxSubmissions:  3,
		SubmissionCount: 1,
		DeletedAt:       sql.NullTime{Time: deletedAt, Valid: true},
		PageTemplate:    pageTemplateLottery,
		User: linkUserSummary{
			ID:       12,
			Username: "tester",
		},
	}

	payload := serializeLinkRecord(
		"http://localhost:5002",
		"http://localhost:5002",
		"/admin",
		now,
		record,
		nil,
		false,
	)

	if payload["status_code"] != linkStatusDeleted {
		t.Fatalf("expected deleted status code, got %#v", payload["status_code"])
	}
	if payload["status"] != "已删除" {
		t.Fatalf("expected deleted status label, got %#v", payload["status"])
	}
	if payload["is_deleted"] != true {
		t.Fatalf("expected is_deleted=true, got %#v", payload["is_deleted"])
	}
	if payload["can_delete"] != false {
		t.Fatalf("expected deleted link cannot be deleted again, got %#v", payload["can_delete"])
	}
	if payload["deleted_at"] == "" {
		t.Fatalf("expected deleted_at to be serialized")
	}
}

func TestSerializeLinkRecordAllowsDeletingSubmittedLink(t *testing.T) {
	now := time.Date(2026, 4, 2, 10, 0, 0, 0, time.Local)
	record := linkRecord{
		ID:              9,
		UserID:          3,
		Hash:            "6029dd35e5c4de52",
		Expiration:      now.Add(24 * time.Hour),
		IsPaused:        false,
		IsDeleted:       false,
		MaxSubmissions:  5,
		SubmissionCount: 2,
		PageTemplate:    pageTemplateManual,
		User: linkUserSummary{
			ID:       3,
			Username: "operator",
		},
	}

	payload := serializeLinkRecord(
		"http://localhost:5002",
		"http://localhost:5002",
		"/admin",
		now,
		record,
		nil,
		false,
	)

	if payload["can_delete"] != true {
		t.Fatalf("expected submitted link to remain deletable, got %#v", payload["can_delete"])
	}
	if payload["status_code"] != linkStatusAvailable {
		t.Fatalf("expected available status, got %#v", payload["status_code"])
	}
}

func TestResolveActivityAvailabilityScheduled(t *testing.T) {
	now := time.Date(2026, 4, 2, 10, 0, 0, 0, time.Local)
	activity := activityRecord{
		ID:      3,
		Title:   "春季福利活动",
		Status:  activityStatusPublished,
		StartAt: sql.NullTime{Time: now.Add(2 * time.Hour), Valid: true},
	}

	active, code, label := resolveActivityAvailability(now, activity)
	if active {
		t.Fatalf("expected scheduled activity to be inactive")
	}
	if code != activityAvailabilitySchedule {
		t.Fatalf("expected schedule code, got %q", code)
	}
	if label != "活动未开始" {
		t.Fatalf("unexpected schedule label: %q", label)
	}
}

func TestSerializeLinkRecordUsesActivityAvailability(t *testing.T) {
	now := time.Date(2026, 4, 2, 10, 0, 0, 0, time.Local)
	record := linkRecord{
		ID:              11,
		ActivityID:      5,
		UserID:          8,
		Hash:            "a193ee2a0395a8d4",
		Expiration:      now.Add(24 * time.Hour),
		IsPaused:        false,
		IsDeleted:       false,
		MaxSubmissions:  2,
		SubmissionCount: 0,
		PageTemplate:    pageTemplateLottery,
		Activity: activityRecord{
			ID:                    5,
			ActivityKey:           "spring-activity",
			Title:                 "春季福利活动",
			Status:                activityStatusOffline,
			PageTemplate:          pageTemplateLottery,
			DefaultExpireDays:     7,
			DefaultMaxSubmissions: 1,
		},
		User: linkUserSummary{
			ID:       8,
			Username: "tester",
		},
	}

	payload := serializeLinkRecord(
		"http://localhost:5002",
		"http://localhost:5002",
		"/admin",
		now,
		record,
		nil,
		false,
	)

	if payload["status_code"] != activityAvailabilityOffline {
		t.Fatalf("expected activity availability status code, got %#v", payload["status_code"])
	}
	if payload["status"] != "活动已下线" {
		t.Fatalf("expected offline activity label, got %#v", payload["status"])
	}
	activityPayload, ok := payload["activity"].(map[string]interface{})
	if !ok {
		t.Fatalf("expected activity payload to be present")
	}
	if activityPayload["title"] != "春季福利活动" {
		t.Fatalf("expected activity title to be serialized, got %#v", activityPayload["title"])
	}
}
