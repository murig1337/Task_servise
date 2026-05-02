package task

import (
	"context"
	"fmt"
	"strings"
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Service struct {
	repo Repository
	now  func() time.Time
}

func NewService(repo Repository) *Service {
	return &Service{
		repo: repo,
		now:  func() time.Time { return time.Now().UTC() },
	}
}

func (s *Service) Create(ctx context.Context, input CreateInput) (*taskdomain.Task, error) {
	// Валидация входных данных
	if err := validateInput(input); err != nil {
		return nil, err
	}

	// Конвертируем DueDate из строки в time.Time
	var dueDate time.Time
	if input.DueDate != "" {
		var err error
		dueDate, err = time.Parse("2006-01-02", input.DueDate)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid due_date format, expected YYYY-MM-DD", ErrInvalidInput)
		}
	}

	// Конвертируем RecurrenceEndDate из строки в *time.Time
	var recurrenceEndDate *time.Time
	if input.RecurrenceEndDate != "" {
		parsed, err := time.Parse("2006-01-02", input.RecurrenceEndDate)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid recurrence_end_date format, expected YYYY-MM-DD", ErrInvalidInput)
		}
		recurrenceEndDate = &parsed
	}

	// Создаём модель задачи
	now := s.now()
	isRecurring := boolOrDefault(input.IsRecurring, false)

	var recurrenceType *string
	var recurrenceInterval *int
	var recurrenceDayOfMonth *int
	var recurrenceEvenOdd *string
	var recurrenceDateEnd *time.Time

	if isRecurring {
		recurrenceType = &input.RecurrenceType
		recurrenceInterval = &input.RecurrenceInterval
		recurrenceDayOfMonth = &input.RecurrenceDayOfMonth
		recurrenceEvenOdd = &input.RecurrenceEvenOdd
		recurrenceDateEnd = recurrenceEndDate
	}

	model := &taskdomain.Task{
		Title:       strings.TrimSpace(input.Title),
		Description: strings.TrimSpace(input.Description),
		DueDate:     dueDate,
		CreatedAt:   now,
		UpdatedAt:   now,
		// Поля периодичности
		IsRecurring:             isRecurring,
		RecurrenceType:          recurrenceType,
		RecurrenceInterval:      recurrenceInterval,
		RecurrenceDayOfMonth:    recurrenceDayOfMonth,
		RecurrenceSpecificDates: input.RecurrenceSpecificDates,
		RecurrenceEvenOdd:       recurrenceEvenOdd,
		RecurrenceEndDate:       recurrenceDateEnd,
	}

	model.Status = determineStatus(dueDate, isRecurring, recurrenceDateEnd)

	// Сохраняем в базу данных
	created, err := s.repo.Create(ctx, model)
	if err != nil {
		return nil, err
	}

	if isRecurring {
		children, err := generateChildTasks(created)
		if err != nil {
			return nil, err
		}
		if err := s.repo.CreateMany(ctx, children); err != nil {
			return nil, err
		}
	}

	return created, nil
}

func (s *Service) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	return s.repo.GetByID(ctx, id)
}

func (s *Service) Update(ctx context.Context, id int64, input UpdateInput) (*taskdomain.Task, error) {
	if id <= 0 {
		return nil, fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	normalized, err := validateUpdateInput(input)
	if err != nil {
		return nil, err
	}

	existing, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	if existing.ParentTaskID != nil {
		// Дочерняя задача редактируется только по заголовку и описанию.
		if normalized.DueDate != "" || normalized.IsRecurring != nil || normalized.RecurrenceType != "" || normalized.RecurrenceInterval != 0 || normalized.RecurrenceDayOfMonth != 0 || len(normalized.RecurrenceSpecificDates) > 0 || normalized.RecurrenceEvenOdd != "" || normalized.RecurrenceEndDate != "" {
			return nil, fmt.Errorf("%w: нельзя редактировать поля расписания дочерней задачи", ErrInvalidInput)
		}

		existing.Title = normalized.Title
		existing.Description = normalized.Description
		existing.UpdatedAt = s.now()
		existing.Status = determineStatus(existing.DueDate, false, nil)

		updated, err := s.repo.Update(ctx, existing)
		if err != nil {
			return nil, err
		}

		return updated, nil
	}

	var dueDate time.Time
	if normalized.DueDate != "" {
		dueDate, err = time.Parse("2006-01-02", normalized.DueDate)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid due_date format, expected YYYY-MM-DD", ErrInvalidInput)
		}
	}

	var recurrenceEndDate *time.Time
	if normalized.RecurrenceEndDate != "" {
		parsed, err := time.Parse("2006-01-02", normalized.RecurrenceEndDate)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid recurrence_end_date format, expected YYYY-MM-DD", ErrInvalidInput)
		}
		recurrenceEndDate = &parsed
	}

	isRecurring := boolOrDefault(normalized.IsRecurring, false)

	var recurrenceType *string
	var recurrenceInterval *int
	var recurrenceDayOfMonth *int
	var recurrenceEvenOdd *string
	var recurrenceDateEnd *time.Time

	if isRecurring {
		recurrenceType = &normalized.RecurrenceType
		recurrenceInterval = &normalized.RecurrenceInterval
		recurrenceDayOfMonth = &normalized.RecurrenceDayOfMonth
		recurrenceEvenOdd = &normalized.RecurrenceEvenOdd
		recurrenceDateEnd = recurrenceEndDate
	}

	model := &taskdomain.Task{
		ID:                      id,
		Title:                   normalized.Title,
		Description:             normalized.Description,
		DueDate:                 dueDate,
		UpdatedAt:               s.now(),
		IsRecurring:             isRecurring,
		RecurrenceType:          recurrenceType,
		RecurrenceInterval:      recurrenceInterval,
		RecurrenceDayOfMonth:    recurrenceDayOfMonth,
		RecurrenceSpecificDates: normalized.RecurrenceSpecificDates,
		RecurrenceEvenOdd:       recurrenceEvenOdd,
		RecurrenceEndDate:       recurrenceDateEnd,
	}

	model.Status = determineStatus(dueDate, isRecurring, recurrenceDateEnd)

	updated, err := s.repo.Update(ctx, model)
	if err != nil {
		return nil, err
	}

	if err := s.repo.DeleteChildren(ctx, id); err != nil {
		return nil, err
	}

	if isRecurring {
		children, err := generateChildTasks(updated)
		if err != nil {
			return nil, err
		}
		if err := s.repo.CreateMany(ctx, children); err != nil {
			return nil, err
		}
	}

	return updated, nil
}

func (s *Service) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("%w: id must be positive", ErrInvalidInput)
	}

	return s.repo.Delete(ctx, id)
}

func (s *Service) List(ctx context.Context) ([]taskdomain.Task, error) {
	return s.repo.List(ctx)
}

// validateInput проверяет входные данные при создании задачи
func validateInput(input CreateInput) error {
	// Проверка названия
	if strings.TrimSpace(input.Title) == "" {
		return fmt.Errorf("%w: название задачи не может быть пустым", ErrInvalidInput)
	}

	// Проверка даты выполнения
	if input.DueDate != "" {
		if _, err := time.Parse("2006-01-02", input.DueDate); err != nil {
			return fmt.Errorf("%w: дата должна быть в формате ГГГГ-ММ-ДД", ErrInvalidInput)
		}
	}

	if err := validateRecurrenceInput(input.IsRecurring, input.RecurrenceType, input.RecurrenceInterval,
		input.RecurrenceDayOfMonth, input.RecurrenceSpecificDates, input.RecurrenceEvenOdd,
		input.RecurrenceEndDate, input.DueDate); err != nil {
		return err
	}

	return nil
}

// validateUpdateInput проверяет входные данные при обновлении задачи
func validateUpdateInput(input UpdateInput) (UpdateInput, error) {
	input.Title = strings.TrimSpace(input.Title)
	input.Description = strings.TrimSpace(input.Description)

	if input.Title == "" {
		return UpdateInput{}, fmt.Errorf("%w: title is required", ErrInvalidInput)
	}

	if input.DueDate != "" {
		if _, err := time.Parse("2006-01-02", input.DueDate); err != nil {
			return UpdateInput{}, fmt.Errorf("%w: invalid due_date format, expected YYYY-MM-DD", ErrInvalidInput)
		}
	}

	if err := validateRecurrenceInput(input.IsRecurring, input.RecurrenceType, input.RecurrenceInterval,
		input.RecurrenceDayOfMonth, input.RecurrenceSpecificDates, input.RecurrenceEvenOdd,
		input.RecurrenceEndDate, input.DueDate); err != nil {
		return UpdateInput{}, err
	}

	return input, nil
}

func validateRecurrenceInput(isRecurring *bool, recurrenceType string, recurrenceInterval int,
	recurrenceDayOfMonth int, recurrenceSpecificDates []string, recurrenceEvenOdd string,
	recurrenceEndDate string, dueDate string) error {
	if isRecurring == nil || !*isRecurring {
		if recurrenceType != "" || recurrenceInterval != 0 || recurrenceDayOfMonth != 0 || len(recurrenceSpecificDates) > 0 || recurrenceEvenOdd != "" || recurrenceEndDate != "" {
			return fmt.Errorf("%w: recurrence fields can only be set when is_recurring=true", ErrInvalidInput)
		}
		return nil
	}

	if dueDate == "" {
		return fmt.Errorf("%w: recurring task must have due_date", ErrInvalidInput)
	}

	if recurrenceType == "" {
		return fmt.Errorf("%w: для повторяющейся задачи нужен recurrence_type", ErrInvalidInput)
	}

	if recurrenceEndDate == "" {
		return fmt.Errorf("%w: для повторяющейся задачи нужен recurrence_end_date", ErrInvalidInput)
	}

	switch recurrenceType {
	case "daily":
		if recurrenceInterval < 1 || recurrenceInterval > 30 {
			return fmt.Errorf("%w: интервал должен быть от 1 до 30 дней", ErrInvalidInput)
		}
		if recurrenceDayOfMonth != 0 || len(recurrenceSpecificDates) > 0 || recurrenceEvenOdd != "" {
			return fmt.Errorf("%w: для daily нельзя указывать recurrence_day_of_month, recurrence_specific_dates или recurrence_even_odd", ErrInvalidInput)
		}
	case "monthly":
		if recurrenceDayOfMonth < 1 || recurrenceDayOfMonth > 31 {
			return fmt.Errorf("%w: число месяца должно быть от 1 до 31", ErrInvalidInput)
		}
		if recurrenceInterval != 0 || len(recurrenceSpecificDates) > 0 || recurrenceEvenOdd != "" {
			return fmt.Errorf("%w: для monthly можно указать только recurrence_day_of_month", ErrInvalidInput)
		}
	case "specific_dates":
		if len(recurrenceSpecificDates) == 0 {
			return fmt.Errorf("%w: укажите хотя бы одну дату", ErrInvalidInput)
		}
		if len(recurrenceSpecificDates) > 10 {
			return fmt.Errorf("%w: максимум 10 дат для specific_dates", ErrInvalidInput)
		}
		for _, d := range recurrenceSpecificDates {
			if _, err := time.Parse("2006-01-02", d); err != nil {
				return fmt.Errorf("%w: recurrence_specific_dates содержит неверную дату %q, ожидается YYYY-MM-DD", ErrInvalidInput, d)
			}
		}
		if recurrenceInterval != 0 || recurrenceDayOfMonth != 0 || recurrenceEvenOdd != "" {
			return fmt.Errorf("%w: для specific_dates можно указать только recurrence_specific_dates", ErrInvalidInput)
		}
	case "even_odd":
		if recurrenceEvenOdd != "even" && recurrenceEvenOdd != "odd" {
			return fmt.Errorf("%w: укажите 'even' или 'odd'", ErrInvalidInput)
		}
		if recurrenceInterval != 0 || recurrenceDayOfMonth != 0 || len(recurrenceSpecificDates) > 0 {
			return fmt.Errorf("%w: для even_odd можно указать только recurrence_even_odd", ErrInvalidInput)
		}
	default:
		return fmt.Errorf("%w: тип должен быть daily, monthly, specific_dates или even_odd", ErrInvalidInput)
	}

	if recurrenceEndDate != "" {
		parsed, err := time.Parse("2006-01-02", recurrenceEndDate)
		if err != nil {
			return fmt.Errorf("%w: recurrence_end_date должен быть в формате ГГГГ-ММ-ДД", ErrInvalidInput)
		}

		if dueDate != "" {
			dueDateParsed, err := time.Parse("2006-01-02", dueDate)
			if err == nil && parsed.Before(dueDateParsed) {
				return fmt.Errorf("%w: recurrence_end_date не может быть меньше due_date", ErrInvalidInput)
			}
		}
	}

	return nil
}

func determineStatus(dueDate time.Time, isRecurring bool, recurrenceEndDate *time.Time) taskdomain.Status {
	today := time.Now().UTC()
	today = time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)

	if isRecurring {
		if recurrenceEndDate != nil && recurrenceEndDate.Before(today) {
			return taskdomain.StatusDone
		}
		if !dueDate.IsZero() && (dueDate.Before(today) || dueDate.Equal(today)) {
			return taskdomain.StatusInProgress
		}
		return taskdomain.StatusNew
	}

	if !dueDate.IsZero() {
		if dueDate.Before(today) {
			return taskdomain.StatusDone
		}
		if dueDate.Equal(today) {
			return taskdomain.StatusInProgress
		}
	}

	return taskdomain.StatusNew
}

func generateChildTasks(parent *taskdomain.Task) ([]*taskdomain.Task, error) {
	if parent == nil || !parent.IsRecurring || parent.RecurrenceEndDate == nil {
		return nil, nil
	}

	startDate := parent.DueDate
	endDate := *parent.RecurrenceEndDate
	if startDate.IsZero() {
		return nil, fmt.Errorf("%w: recurring task must have due_date", ErrInvalidInput)
	}

	if endDate.Before(startDate) {
		return nil, fmt.Errorf("%w: recurrence_end_date cannot be before due_date", ErrInvalidInput)
	}

	tasks := make([]*taskdomain.Task, 0)
	current := startDate
	now := time.Now().UTC()

	switch strings.ToLower(*parent.RecurrenceType) {
	case "daily":
		interval := 1
		if parent.RecurrenceInterval != nil {
			interval = *parent.RecurrenceInterval
		}
		for !current.After(endDate) {
			if !current.Before(startDate) {
				tasks = append(tasks, buildChildTask(parent, current, now))
				if len(tasks) > 30 {
					return nil, fmt.Errorf("%w: daily recurrence can create at most 30 child tasks", ErrInvalidInput)
				}
			}
			current = current.AddDate(0, 0, interval)
		}
	case "monthly":
		if parent.RecurrenceDayOfMonth == nil {
			return nil, fmt.Errorf("%w: recurrence_day_of_month is required for monthly recurrence", ErrInvalidInput)
		}
		day := *parent.RecurrenceDayOfMonth
		current = time.Date(startDate.Year(), startDate.Month(), day, 0, 0, 0, 0, time.UTC)
		if current.Before(startDate) {
			current = current.AddDate(0, 1, 0)
		}
		for !current.After(endDate) {
			if !current.Before(startDate) {
				tasks = append(tasks, buildChildTask(parent, current, now))
				if len(tasks) > 12 {
					return nil, fmt.Errorf("%w: monthly recurrence can create at most 12 child tasks", ErrInvalidInput)
				}
			}
			current = current.AddDate(0, 1, 0)
		}
	case "specific_dates":
		for _, dateStr := range parent.RecurrenceSpecificDates {
			occurrence, err := time.Parse("2006-01-02", dateStr)
			if err != nil {
				return nil, fmt.Errorf("%w: invalid specific date %q", ErrInvalidInput, dateStr)
			}
			if !occurrence.Before(startDate) && !occurrence.After(endDate) {
				tasks = append(tasks, buildChildTask(parent, occurrence, now))
				if len(tasks) > 10 {
					return nil, fmt.Errorf("%w: specific_dates recurrence can create at most 10 child tasks", ErrInvalidInput)
				}
			}
		}
	case "even_odd":
		if parent.RecurrenceEvenOdd == nil {
			return nil, fmt.Errorf("%w: recurrence_even_odd is required for even_odd recurrence", ErrInvalidInput)
		}
		parity := strings.ToLower(*parent.RecurrenceEvenOdd)
		for !current.After(endDate) {
			if !current.Before(startDate) && ((current.Day()%2 == 0 && parity == "even") || (current.Day()%2 == 1 && parity == "odd")) {
				tasks = append(tasks, buildChildTask(parent, current, now))
				if len(tasks) > 20 {
					return nil, fmt.Errorf("%w: even_odd recurrence can create at most 20 child tasks", ErrInvalidInput)
				}
			}
			current = current.AddDate(0, 0, 1)
		}
	default:
		return nil, fmt.Errorf("%w: unsupported recurrence type %q", ErrInvalidInput, *parent.RecurrenceType)
	}

	return tasks, nil
}

func buildChildTask(parent *taskdomain.Task, dueDate, now time.Time) *taskdomain.Task {
	parentID := parent.ID
	return &taskdomain.Task{
		Title:        parent.Title,
		Description:  parent.Description,
		Status:       determineStatus(dueDate, false, nil),
		DueDate:      dueDate,
		CreatedAt:    now,
		UpdatedAt:    now,
		ParentTaskID: &parentID,
	}
}

// boolOrDefault возвращает значение bool указателя или значение по умолчанию
func boolOrDefault(b *bool, def bool) bool {
	if b == nil {
		return def
	}
	return *b
}
