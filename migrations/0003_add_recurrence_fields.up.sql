ALTER TABLE tasks ADD COLUMN is_recurring BOOLEAN DEFAULT FALSE;
ALTER TABLE tasks ADD COLUMN recurrence_type VARCHAR(40);
ALTER TABLE tasks ADD COLUMN recurrence_interval INT;
ALTER TABLE tasks ADD COLUMN recurrence_day_of_month INT;
ALTER TABLE tasks ADD COLUMN recurrence_specific_dates JSONB;
ALTER TABLE tasks ADD COLUMN recurrence_even_odd VARCHAR(10);
ALTER TABLE tasks ADD COLUMN recurrence_end_date DATE;