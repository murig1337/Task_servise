package postgres

import (
	"errors"
	"testing"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type testScanner struct {
	id                   int64
	title                string
	description          string
	status               string
	dueDate              time.Time
	createdAt            time.Time
	updatedAt            time.Time
	parentTaskID         *int64
	isRecurring          bool
	recurrenceType       *string
	recurrenceInterval   *int
	recurrenceDayOfMonth *int
	specificDatesJSON    []byte
	recurrenceEvenOdd    *string
	recurrenceEndDate    *time.Time
}

func (s *testScanner) Scan(dest ...any) error {
	if len(dest) != 15 {
		return errors.New("unexpected number of columns")
	}
	*(dest[0].(*int64)) = s.id
	*(dest[1].(*string)) = s.title
	*(dest[2].(*string)) = s.description
	*(dest[3].(*string)) = s.status
	*(dest[4].(*time.Time)) = s.dueDate
	*(dest[5].(*time.Time)) = s.createdAt
	*(dest[6].(*time.Time)) = s.updatedAt
	*(dest[7].(**int64)) = s.parentTaskID
	*(dest[8].(*bool)) = s.isRecurring
	*(dest[9].(**string)) = s.recurrenceType
	*(dest[10].(**int)) = s.recurrenceInterval
	*(dest[11].(**int)) = s.recurrenceDayOfMonth
	*(dest[12].(*[]byte)) = s.specificDatesJSON
	*(dest[13].(**string)) = s.recurrenceEvenOdd
	*(dest[14].(**time.Time)) = s.recurrenceEndDate
	return nil
}

func TestScanTask_UnmarshalSpecificDates(t *testing.T) {
	dueDate := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	createdAt := time.Now().UTC()
	updatedAt := createdAt
	endDate := time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC)
	parentID := int64(5)
	recurrenceType := "daily"
	interval := 1
	dayOfMonth := 0
	recurrenceEvenOdd := "even"

	scanner := &testScanner{
		id:                   1,
		title:                "Test task",
		description:          "Desc",
		status:               string(taskdomain.StatusNew),
		dueDate:              dueDate,
		createdAt:            createdAt,
		updatedAt:            updatedAt,
		parentTaskID:         &parentID,
		isRecurring:          true,
		recurrenceType:       &recurrenceType,
		recurrenceInterval:   &interval,
		recurrenceDayOfMonth: &dayOfMonth,
		specificDatesJSON:    []byte(`["2026-05-01","2026-05-15"]`),
		recurrenceEvenOdd:    &recurrenceEvenOdd,
		recurrenceEndDate:    &endDate,
	}

	task, err := scanTask(scanner)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(task.RecurrenceSpecificDates) != 2 {
		t.Fatalf("expected 2 specific dates, got %d", len(task.RecurrenceSpecificDates))
	}
}

func TestScanTask_NilSpecificDates(t *testing.T) {
	dueDate := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	createdAt := time.Now().UTC()
	updatedAt := createdAt
	endDate := time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC)
	parentID := int64(5)
	status := string(taskdomain.StatusInProgress)
	recurrenceType := "daily"
	interval := 2
	dayOfMonth := 0
	recurrenceEvenOdd := "even"

	scanner := &testScanner{
		id:                   2,
		title:                "Task 2",
		description:          "Desc 2",
		status:               status,
		dueDate:              dueDate,
		createdAt:            createdAt,
		updatedAt:            updatedAt,
		parentTaskID:         &parentID,
		isRecurring:          true,
		recurrenceType:       &recurrenceType,
		recurrenceInterval:   &interval,
		recurrenceDayOfMonth: &dayOfMonth,
		specificDatesJSON:    nil,
		recurrenceEvenOdd:    &recurrenceEvenOdd,
		recurrenceEndDate:    &endDate,
	}

	task, err := scanTask(scanner)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if task.RecurrenceSpecificDates != nil {
		t.Fatal("expected nil recurrence_specific_dates when JSON is nil")
	}
}

func TestScanTask_StatusMapping(t *testing.T) {
	dueDate := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	createdAt := time.Now().UTC()
	updatedAt := createdAt
	endDate := time.Date(2026, 5, 31, 0, 0, 0, 0, time.UTC)
	parentID := int64(7)
	status := "in_progress"
	recurrenceType := "monthly"
	interval := 0
	dayOfMonth := 10
	recurrenceEvenOdd := "odd"

	scanner := &testScanner{
		id:                   3,
		title:                "Task 3",
		description:          "Desc 3",
		status:               status,
		dueDate:              dueDate,
		createdAt:            createdAt,
		updatedAt:            updatedAt,
		parentTaskID:         &parentID,
		isRecurring:          true,
		recurrenceType:       &recurrenceType,
		recurrenceInterval:   &interval,
		recurrenceDayOfMonth: &dayOfMonth,
		specificDatesJSON:    nil,
		recurrenceEvenOdd:    &recurrenceEvenOdd,
		recurrenceEndDate:    &endDate,
	}

	task, err := scanTask(scanner)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if task.Status != taskdomain.StatusInProgress {
		t.Fatalf("expected in_progress status, got %v", task.Status)
	}
}
