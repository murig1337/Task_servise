package handlers

import (
	"time"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type taskMutationDTO struct {
	Title                   string   `json:"title"`
	Description             string   `json:"description"`
	DueDate                 string   `json:"due_date"`
	IsRecurring             *bool             `json:"is_recurring,omitempty"`
	RecurrenceType          string            `json:"recurrence_type,omitempty"`
	RecurrenceInterval      int               `json:"recurrence_interval,omitempty"`
	RecurrenceDayOfMonth    int               `json:"recurrence_day_of_month,omitempty"`
	RecurrenceSpecificDates []string          `json:"recurrence_specific_dates,omitempty"`
	RecurrenceEvenOdd       string            `json:"recurrence_even_odd,omitempty"`
	RecurrenceEndDate       string            `json:"recurrence_end_date,omitempty"`
}

type taskDTO struct {
	ID                      int64             `json:"id"`
	Title                   string            `json:"title"`
	Description             string            `json:"description"`
	Status                  taskdomain.Status `json:"status"`
	DueDate                 time.Time         `json:"due_date"`
	CreatedAt               time.Time         `json:"created_at"`
	UpdatedAt               time.Time         `json:"updated_at"`
	ParentTaskID            *int64            `json:"parent_task_id,omitempty"`
	IsRecurring             bool              `json:"is_recurring,omitempty"`
	RecurrenceType          string            `json:"recurrence_type,omitempty"`
	RecurrenceInterval      int               `json:"recurrence_interval,omitempty"`
	RecurrenceDayOfMonth    int               `json:"recurrence_day_of_month,omitempty"`
	RecurrenceSpecificDates []string          `json:"recurrence_specific_dates,omitempty"`
	RecurrenceEvenOdd       string            `json:"recurrence_even_odd,omitempty"`
	RecurrenceEndDate       *time.Time        `json:"recurrence_end_date,omitempty"`
}

func newTaskDTO(task *taskdomain.Task) taskDTO {
	var recurrenceType string
	if task.RecurrenceType != nil {
		recurrenceType = *task.RecurrenceType
	}

	var recurrenceInterval int
	if task.RecurrenceInterval != nil {
		recurrenceInterval = *task.RecurrenceInterval
	}

	var recurrenceDayOfMonth int
	if task.RecurrenceDayOfMonth != nil {
		recurrenceDayOfMonth = *task.RecurrenceDayOfMonth
	}

	var recurrenceEvenOdd string
	if task.RecurrenceEvenOdd != nil {
		recurrenceEvenOdd = *task.RecurrenceEvenOdd
	}

	return taskDTO{
		ID:                      task.ID,
		Title:                   task.Title,
		Description:             task.Description,
		Status:                  task.Status,
		DueDate:                 task.DueDate,
		CreatedAt:               task.CreatedAt,
		UpdatedAt:               task.UpdatedAt,
		ParentTaskID:            task.ParentTaskID,
		IsRecurring:             task.IsRecurring,
		RecurrenceType:          recurrenceType,
		RecurrenceInterval:      recurrenceInterval,
		RecurrenceDayOfMonth:    recurrenceDayOfMonth,
		RecurrenceSpecificDates: task.RecurrenceSpecificDates,
		RecurrenceEvenOdd:       recurrenceEvenOdd,
		RecurrenceEndDate:       task.RecurrenceEndDate,
	}
}
