package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	taskdomain "example.com/taskservice/internal/domain/task"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) nextID(ctx context.Context) (int64, error) {
	const query = `
WITH missing AS (
  SELECT 1 AS id
  WHERE NOT EXISTS (SELECT 1 FROM tasks WHERE id = 1)
  UNION ALL
  SELECT t.id + 1 AS id
  FROM tasks t
  LEFT JOIN tasks t2 ON t2.id = t.id + 1
  WHERE t2.id IS NULL
)
SELECT id
FROM missing
ORDER BY id
LIMIT 1;
`

	var id int64
	if err := r.pool.QueryRow(ctx, query).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

func (r *Repository) nextIDTx(ctx context.Context, tx pgx.Tx) (int64, error) {
	const query = `
WITH missing AS (
  SELECT 1 AS id
  WHERE NOT EXISTS (SELECT 1 FROM tasks WHERE id = 1)
  UNION ALL
  SELECT t.id + 1 AS id
  FROM tasks t
  LEFT JOIN tasks t2 ON t2.id = t.id + 1
  WHERE t2.id IS NULL
)
SELECT id
FROM missing
ORDER BY id
LIMIT 1;
`

	var id int64
	if err := tx.QueryRow(ctx, query).Scan(&id); err != nil {
		return 0, err
	}
	return id, nil
}

func (r *Repository) Create(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	id, err := r.nextID(ctx)
	if err != nil {
		return nil, err
	}
	task.ID = id

	const query = `
		INSERT INTO tasks (id, title, description, status, due_date, created_at, updated_at,
			parent_task_id, is_recurring, recurrence_type, recurrence_interval, recurrence_day_of_month,
			recurrence_specific_dates, recurrence_even_odd, recurrence_end_date)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id, title, description, status, due_date, created_at, updated_at,
			parent_task_id, is_recurring, recurrence_type, recurrence_interval, recurrence_day_of_month,
			recurrence_specific_dates, recurrence_even_odd, recurrence_end_date
	`

	// Конвертируем массив дат в JSON для PostgreSQL
	var recurrenceSpecificDatesJSON []byte
	if task.RecurrenceSpecificDates != nil {
		recurrenceSpecificDatesJSON, _ = json.Marshal(task.RecurrenceSpecificDates)
	}

	row := r.pool.QueryRow(ctx, query,
		task.ID,
		task.Title,
		task.Description,
		task.Status,
		task.DueDate,
		task.CreatedAt,
		task.UpdatedAt,
		task.ParentTaskID,
		task.IsRecurring,
		task.RecurrenceType,
		task.RecurrenceInterval,
		task.RecurrenceDayOfMonth,
		recurrenceSpecificDatesJSON,
		task.RecurrenceEvenOdd,
		task.RecurrenceEndDate,
	)

	created, err := scanTask(row)
	if err != nil {
		return nil, err
	}

	return created, nil
}

func (r *Repository) GetByID(ctx context.Context, id int64) (*taskdomain.Task, error) {
	const query = `
		SELECT id, title, description, status, due_date, created_at, updated_at,
			parent_task_id, is_recurring, recurrence_type, recurrence_interval, recurrence_day_of_month,
			recurrence_specific_dates, recurrence_even_odd, recurrence_end_date
		FROM tasks
		WHERE id = $1
	`

	row := r.pool.QueryRow(ctx, query, id)
	found, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}
		return nil, err
	}

	return found, nil
}

func (r *Repository) Update(ctx context.Context, task *taskdomain.Task) (*taskdomain.Task, error) {
	const query = `
		UPDATE tasks
		SET title = $1,
			description = $2,
			status = $3,
			due_date = $4,
			updated_at = $5,
			parent_task_id = $6,
			is_recurring = $7,
			recurrence_type = $8,
			recurrence_interval = $9,
			recurrence_day_of_month = $10,
			recurrence_specific_dates = $11,
			recurrence_even_odd = $12,
			recurrence_end_date = $13
		WHERE id = $14
		RETURNING id, title, description, status, due_date, created_at, updated_at,
			parent_task_id, is_recurring, recurrence_type, recurrence_interval, recurrence_day_of_month,
			recurrence_specific_dates, recurrence_even_odd, recurrence_end_date
	`

	// Конвертируем массив дат в JSON для PostgreSQL
	var recurrenceSpecificDatesJSON []byte
	if task.RecurrenceSpecificDates != nil {
		recurrenceSpecificDatesJSON, _ = json.Marshal(task.RecurrenceSpecificDates)
	}

	row := r.pool.QueryRow(ctx, query,
		task.Title,
		task.Description,
		task.Status,
		task.DueDate,
		task.UpdatedAt,
		task.ParentTaskID,
		task.IsRecurring,
		task.RecurrenceType,
		task.RecurrenceInterval,
		task.RecurrenceDayOfMonth,
		recurrenceSpecificDatesJSON,
		task.RecurrenceEvenOdd,
		task.RecurrenceEndDate,
		task.ID,
	)

	updated, err := scanTask(row)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, taskdomain.ErrNotFound
		}
		return nil, err
	}

	return updated, nil
}

func (r *Repository) Delete(ctx context.Context, id int64) error {
	const query = `DELETE FROM tasks WHERE id = $1`

	result, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}

	if result.RowsAffected() == 0 {
		return taskdomain.ErrNotFound
	}

	return nil
}

func (r *Repository) List(ctx context.Context) ([]taskdomain.Task, error) {
	const query = `
		SELECT id, title, description, status, due_date, created_at, updated_at,
			parent_task_id, is_recurring, recurrence_type, recurrence_interval, recurrence_day_of_month,
			recurrence_specific_dates, recurrence_even_odd, recurrence_end_date
		FROM tasks
		ORDER BY id ASC
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	tasks := make([]taskdomain.Task, 0)
	for rows.Next() {
		task, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, *task)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return tasks, nil
}

type taskScanner interface {
	Scan(dest ...any) error
}

func scanTask(scanner taskScanner) (*taskdomain.Task, error) {
	var (
		task              taskdomain.Task
		status            string
		specificDatesJSON []byte
	)

	if err := scanner.Scan(
		&task.ID,
		&task.Title,
		&task.Description,
		&status,
		&task.DueDate,
		&task.CreatedAt,
		&task.UpdatedAt,
		&task.ParentTaskID,
		&task.IsRecurring,
		&task.RecurrenceType,
		&task.RecurrenceInterval,
		&task.RecurrenceDayOfMonth,
		&specificDatesJSON,
		&task.RecurrenceEvenOdd,
		&task.RecurrenceEndDate,
	); err != nil {
		return nil, err
	}

	// Конвертируем JSON обратно в массив строк
	if specificDatesJSON != nil {
		var dates []string
		if err := json.Unmarshal(specificDatesJSON, &dates); err == nil {
			task.RecurrenceSpecificDates = dates
		}
	}

	task.Status = taskdomain.Status(status)

	return &task, nil
}

func (r *Repository) DeleteChildren(ctx context.Context, parentID int64) error {
	const query = `DELETE FROM tasks WHERE parent_task_id = $1`

	_, err := r.pool.Exec(ctx, query, parentID)
	return err
}

func (r *Repository) CreateMany(ctx context.Context, tasks []*taskdomain.Task) error {
	if len(tasks) == 0 {
		return nil
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() {
		if tx != nil {
			_ = tx.Rollback(ctx)
		}
	}()

	const query = `
		INSERT INTO tasks (id, title, description, status, due_date, created_at, updated_at,
			parent_task_id, is_recurring, recurrence_type, recurrence_interval, recurrence_day_of_month,
			recurrence_specific_dates, recurrence_even_odd, recurrence_end_date)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
	`

	for _, task := range tasks {
		if task.ID == 0 {
			task.ID, err = r.nextIDTx(ctx, tx)
			if err != nil {
				return err
			}
		}

		var recurrenceSpecificDatesJSON []byte
		if task.RecurrenceSpecificDates != nil {
			recurrenceSpecificDatesJSON, _ = json.Marshal(task.RecurrenceSpecificDates)
		}

		if _, err := tx.Exec(ctx, query,
			task.ID,
			task.Title,
			task.Description,
			task.Status,
			task.DueDate,
			task.CreatedAt,
			task.UpdatedAt,
			task.ParentTaskID,
			task.IsRecurring,
			task.RecurrenceType,
			task.RecurrenceInterval,
			task.RecurrenceDayOfMonth,
			recurrenceSpecificDatesJSON,
			task.RecurrenceEvenOdd,
			task.RecurrenceEndDate,
		); err != nil {
			return err
		}
	}

	err = tx.Commit(ctx)
	tx = nil
	return err
}
