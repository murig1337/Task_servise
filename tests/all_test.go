package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"testing"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
	handlers "example.com/taskservice/internal/transport/http/handlers"
	taskusecase "example.com/taskservice/internal/usecase/task"
	"github.com/gorilla/mux"
)

type fakeRepo struct {
	tasks map[int64]*taskdomain.Task
	next  int64
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{tasks: make(map[int64]*taskdomain.Task), next: 1}
}

func (r *fakeRepo) Create(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	if task.ID == 0 {
		task.ID = r.next
		r.next++
	}
	copy := *task
	r.tasks[task.ID] = &copy
	return &copy, nil
}

func (r *fakeRepo) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	task, ok := r.tasks[id]
	if !ok {
		return nil, taskdomain.ErrNotFound
	}
	copy := *task
	return &copy, nil
}

func (r *fakeRepo) Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	if _, ok := r.tasks[task.ID]; !ok {
		return nil, taskdomain.ErrNotFound
	}
	copy := *task
	r.tasks[task.ID] = &copy
	return &copy, nil
}

func (r *fakeRepo) Delete(ctx context.Context, id int64) error {
	if _, ok := r.tasks[id]; !ok {
		return taskdomain.ErrNotFound
	}
	delete(r.tasks, id)
	return nil
}

func (r *fakeRepo) DeleteChildren(ctx context.Context, parentID int64) error {
	for id, task := range r.tasks {
		if task.ParentTaskID != nil && *task.ParentTaskID == parentID {
			delete(r.tasks, id)
		}
	}
	return nil
}

func (r *fakeRepo) CreateMany(ctx context.Context, tasks []*taskdomain.Task) error {
	for _, task := range tasks {
		if task.ID == 0 {
			task.ID = r.next
			r.next++
		}
		copy := *task
		r.tasks[task.ID] = &copy
	}
	return nil
}

func (r *fakeRepo) List(ctx context.Context) ([]taskdomain.Task, error) {
	result := make([]taskdomain.Task, 0, len(r.tasks))
	for _, task := range r.tasks {
		result = append(result, *task)
	}
	sort.Slice(result, func(i, j int) bool {
		return result[i].ID < result[j].ID
	})
	return result, nil
}

var _ taskusecase.Repository = (*fakeRepo)(nil)

type fakeUsecase struct {
	createFn func(ctx context.Context, input taskusecase.CreateInput) (*taskdomain.Task, error)
	getFn    func(ctx context.Context, id int64) (*taskdomain.Task, error)
	updateFn func(ctx context.Context, id int64, input taskusecase.UpdateInput) (*taskdomain.Task, error)
	listFn   func(ctx context.Context) ([]taskdomain.Task, error)
}

func (f *fakeUsecase) Create(ctx context.Context, input taskusecase.CreateInput) (*taskdomain.Task, error) {
	return f.createFn(ctx, input)
}

func (f *fakeUsecase) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	return f.getFn(ctx, id)
}

func (f *fakeUsecase) Update(ctx context.Context, id int64, input taskusecase.UpdateInput) (*taskdomain.Task, error) {
	return f.updateFn(ctx, id, input)
}

func (f *fakeUsecase) Delete(ctx context.Context, id int64) error {
	return nil
}

func (f *fakeUsecase) List(ctx context.Context) ([]taskdomain.Task, error) {
	return f.listFn(ctx)
}

func boolPtr(value bool) *bool    { return &value }
func strPtr(value string) *string { return &value }
func intPtr(value int) *int       { return &value }

func TestServiceCreateRecurringRequiresDueDate(t *testing.T) {
	repo := newFakeRepo()
	svc := taskusecase.NewService(repo)

	_, err := svc.Create(context.Background(), taskusecase.CreateInput{
		Title:             "Task",
		Description:       "Desc",
		IsRecurring:       boolPtr(true),
		RecurrenceType:    "daily",
		RecurrenceEndDate: "2026-06-30",
	})
	if err == nil {
		t.Fatal("expected error when recurring task misses due_date")
	}
}

func TestServiceCreateNonRecurringRejectsRecurrenceFields(t *testing.T) {
	repo := newFakeRepo()
	svc := taskusecase.NewService(repo)

	_, err := svc.Create(context.Background(), taskusecase.CreateInput{
		Title:                   "Task",
		Description:             "Desc",
		DueDate:                 "2026-05-01",
		IsRecurring:             boolPtr(false),
		RecurrenceType:          "daily",
		RecurrenceInterval:      2,
		RecurrenceEndDate:       "2026-06-01",
		RecurrenceSpecificDates: []string{"2026-05-01"},
	})
	if err == nil {
		t.Fatal("expected error when non-recurring task includes recurrence fields")
	}
}

func TestServiceCreateDailyIncludesStartDateAndCreatesChildren(t *testing.T) {
	repo := newFakeRepo()
	svc := taskusecase.NewService(repo)

	parent, err := svc.Create(context.Background(), taskusecase.CreateInput{
		Title:              "Daily Task",
		Description:        "Daily description",
		DueDate:            "2026-05-01",
		IsRecurring:        boolPtr(true),
		RecurrenceType:     "daily",
		RecurrenceInterval: 3,
		RecurrenceEndDate:  "2026-05-10",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if parent == nil || !parent.IsRecurring {
		t.Fatal("expected created parent task to be recurring")
	}
	if parent.ID == 0 {
		t.Fatal("expected parent task to have positive ID")
	}

	tasks, _ := repo.List(context.Background())
	if len(tasks) != 5 {
		t.Fatalf("expected 5 tasks including parent and children, got %d", len(tasks))
	}
	if len(tasks) > 1 && !tasks[1].DueDate.Equal(time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("expected first child due_date to equal parent start date, got %v", tasks[1].DueDate)
	}
}

func TestServiceCreateSpecificDatesLimit(t *testing.T) {
	repo := newFakeRepo()
	svc := taskusecase.NewService(repo)
	dates := make([]string, 11)
	for i := 0; i < 11; i++ {
		dates[i] = fmt.Sprintf("2026-05-%02d", i+1)
	}

	_, err := svc.Create(context.Background(), taskusecase.CreateInput{
		Title:                   "Task",
		Description:             "Desc",
		DueDate:                 "2026-05-01",
		IsRecurring:             boolPtr(true),
		RecurrenceType:          "specific_dates",
		RecurrenceSpecificDates: dates,
		RecurrenceEndDate:       "2026-05-31",
	})
	if err == nil {
		t.Fatal("expected error when specific_dates has more than 10 entries")
	}
}

func TestServiceCreateEvenOddLimit(t *testing.T) {
	repo := newFakeRepo()
	svc := taskusecase.NewService(repo)
	_, err := svc.Create(context.Background(), taskusecase.CreateInput{
		Title:             "Task",
		Description:       "Desc",
		DueDate:           "2026-05-01",
		IsRecurring:       boolPtr(true),
		RecurrenceType:    "even_odd",
		RecurrenceEvenOdd: "even",
		RecurrenceEndDate: "2026-06-30",
	})
	if err == nil {
		t.Fatal("expected error when even_odd recurrence produces more than 20 child tasks")
	}
}

func TestServiceUpdateParentRegeneratesChildren(t *testing.T) {
	repo := newFakeRepo()
	svc := taskusecase.NewService(repo)

	parent, err := svc.Create(context.Background(), taskusecase.CreateInput{
		Title:              "Daily Task",
		Description:        "Daily description",
		DueDate:            "2026-05-01",
		IsRecurring:        boolPtr(true),
		RecurrenceType:     "daily",
		RecurrenceInterval: 2,
		RecurrenceEndDate:  "2026-05-07",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	updated, err := svc.Update(context.Background(), parent.ID, taskusecase.UpdateInput{
		Title:              "Daily Task Updated",
		Description:        "New desc",
		DueDate:            "2026-05-01",
		IsRecurring:        boolPtr(true),
		RecurrenceType:     "daily",
		RecurrenceInterval: 3,
		RecurrenceEndDate:  "2026-05-10",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if updated.Title != "Daily Task Updated" {
		t.Fatalf("expected updated title, got %s", updated.Title)
	}
	tasks, _ := repo.List(context.Background())
	if len(tasks) != 5 {
		t.Fatalf("expected 5 tasks after update, got %d", len(tasks))
	}
}

func TestServiceUpdateChildRejectsRecurrenceFields(t *testing.T) {
	repo := newFakeRepo()
	svc := taskusecase.NewService(repo)

	_, err := svc.Create(context.Background(), taskusecase.CreateInput{
		Title:              "Daily Task",
		Description:        "Daily description",
		DueDate:            "2026-05-01",
		IsRecurring:        boolPtr(true),
		RecurrenceType:     "daily",
		RecurrenceInterval: 1,
		RecurrenceEndDate:  "2026-05-03",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	childID := int64(2)
	_, err = svc.Update(context.Background(), childID, taskusecase.UpdateInput{
		Title:              "Child edit",
		Description:        "Desc",
		RecurrenceType:     "daily",
		RecurrenceInterval: 2,
		RecurrenceEndDate:  "2026-05-10",
	})
	if err == nil {
		t.Fatal("expected error when editing recurrence fields on child task")
	}
}

func TestServiceCreateMonthlyIncludesStartDate(t *testing.T) {
	repo := newFakeRepo()
	svc := taskusecase.NewService(repo)

	parent, err := svc.Create(context.Background(), taskusecase.CreateInput{
		Title:                "Monthly Task",
		Description:          "Monthly description",
		DueDate:              "2026-05-05",
		IsRecurring:          boolPtr(true),
		RecurrenceType:       "monthly",
		RecurrenceDayOfMonth: 5,
		RecurrenceEndDate:    "2026-07-05",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if parent == nil || !parent.IsRecurring {
		t.Fatal("expected recurring parent task")
	}
}

func TestServiceCreateRecurringDailyRejectsOtherFields(t *testing.T) {
	repo := newFakeRepo()
	svc := taskusecase.NewService(repo)

	_, err := svc.Create(context.Background(), taskusecase.CreateInput{
		Title:                "Task",
		Description:          "Desc",
		DueDate:              "2026-05-01",
		IsRecurring:          boolPtr(true),
		RecurrenceType:       "daily",
		RecurrenceInterval:   2,
		RecurrenceDayOfMonth: 10,
		RecurrenceEvenOdd:    "even",
		RecurrenceEndDate:    "2026-05-31",
	})
	if err == nil {
		t.Fatal("expected error when daily recurrence includes invalid fields")
	}
}

func TestHandlerCreateSuccess(t *testing.T) {
	fake := &fakeUsecase{
		createFn: func(ctx context.Context, input taskusecase.CreateInput) (*taskdomain.Task, error) {
			return &taskdomain.Task{ID: 1, Title: input.Title, Description: input.Description, DueDate: time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC), Status: taskdomain.StatusNew}, nil
		},
	}
	h := handlers.NewTaskHandler(fake)

	body := []byte(`{"title":"Prepare presentation","description":"Update slides","due_date":"2026-05-20","is_recurring":true,"recurrence_type":"daily","recurrence_interval":2,"recurrence_end_date":"2026-06-20"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", bytes.NewReader(body))
	rr := httptest.NewRecorder()

	h.Create(rr, req)

	if rr.Code != http.StatusCreated {
		t.Fatalf("expected status 201, got %d", rr.Code)
	}

	var payload map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&payload); err != nil {
		t.Fatalf("failed to decode body: %v", err)
	}
	if payload["title"] != "Prepare presentation" {
		t.Fatalf("expected title in response, got %v", payload["title"])
	}
}

func TestHandlerCreateInvalidJSON(t *testing.T) {
	fake := &fakeUsecase{}
	h := handlers.NewTaskHandler(fake)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/tasks", bytes.NewReader([]byte(`{"title":`)))
	rr := httptest.NewRecorder()

	h.Create(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}
}

func TestHandlerUpdateInvalidID(t *testing.T) {
	fake := &fakeUsecase{}
	h := handlers.NewTaskHandler(fake)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/tasks/abc", bytes.NewReader([]byte(`{"title":"Test"}`)))
	req = mux.SetURLVars(req, map[string]string{"id": "abc"})
	rr := httptest.NewRecorder()

	h.Update(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}
}

func TestHandlerUpdateInvalidInput(t *testing.T) {
	fake := &fakeUsecase{
		updateFn: func(ctx context.Context, id int64, input taskusecase.UpdateInput) (*taskdomain.Task, error) {
			return nil, taskusecase.ErrInvalidInput
		},
	}
	h := handlers.NewTaskHandler(fake)

	req := httptest.NewRequest(http.MethodPut, "/api/v1/tasks/1", bytes.NewReader([]byte(`{"title":"Test"}`)))
	req = mux.SetURLVars(req, map[string]string{"id": "1"})
	rr := httptest.NewRecorder()

	h.Update(rr, req)

	if rr.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400, got %d", rr.Code)
	}
}

func TestHandlerGetByIDNotFound(t *testing.T) {
	fake := &fakeUsecase{
		getFn: func(ctx context.Context, id int64) (*taskdomain.Task, error) {
			return nil, taskdomain.ErrNotFound
		},
	}
	h := handlers.NewTaskHandler(fake)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks/123", nil)
	req = mux.SetURLVars(req, map[string]string{"id": "123"})
	rr := httptest.NewRecorder()

	h.GetByID(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected status 404, got %d", rr.Code)
	}
}

func TestHandlerListSuccess(t *testing.T) {
	fake := &fakeUsecase{
		listFn: func(ctx context.Context) ([]taskdomain.Task, error) {
			return []taskdomain.Task{{ID: 1, Title: "Task 1", Description: "Desc 1", DueDate: time.Date(2026, 5, 20, 0, 0, 0, 0, time.UTC), Status: taskdomain.StatusNew}}, nil
		},
	}
	h := handlers.NewTaskHandler(fake)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/tasks", nil)
	rr := httptest.NewRecorder()

	h.List(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected status 200, got %d", rr.Code)
	}

	var payload []map[string]any
	if err := json.NewDecoder(rr.Body).Decode(&payload); err != nil {
		t.Fatalf("failed to decode body: %v", err)
	}
	if len(payload) != 1 {
		t.Fatalf("expected one task in response, got %d", len(payload))
	}
}
