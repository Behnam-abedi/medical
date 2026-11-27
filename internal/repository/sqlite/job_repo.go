package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"
	"time"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
)

// JobRepository پیاده‌سازی SQLite برای صف پایدار پردازش، Checkpointing و بازیابی پس از کرش.
type JobRepository struct {
	db *Database
}

// NewJobRepository نمونه جدید مخزن Job را می‌سازد.
func NewJobRepository(db *Database) *JobRepository {
	return &JobRepository{db: db}
}

// ResolveProductIDsByScope شناسه‌های دقیق محصولات هدف را مطابق محدوده انتخابی کاربر استخراج می‌کند.
func (r *JobRepository) ResolveProductIDsByScope(ctx context.Context, req ops.CreateJobRequest) ([]int64, string, error) {
	scope := strings.TrimSpace(req.ScopeType)
	if scope == "" {
		scope = ops.ScopeUnprocessed
	}

	var (
		querySQL string
		args     []any
		summary  string
	)

	switch scope {
	case ops.ScopeAll:
		querySQL = "SELECT id FROM products WHERE is_merged = 0 ORDER BY id ASC;"
		summary = "تمام محصولات فعال بانک اطلاعاتی"

	case ops.ScopeUnprocessed:
		querySQL = "SELECT id FROM products WHERE is_merged = 0 AND processing_status IN ('pending', 'partially_completed', 'paused') ORDER BY id ASC;"
		summary = "محصولات پردازش‌نشده و ناتمام"

	case ops.ScopeRetryFailed:
		querySQL = "SELECT id FROM products WHERE is_merged = 0 AND processing_status IN ('failed', 'retry_scheduled') ORDER BY id ASC;"
		summary = "محصولات ناموفق و در صف تلاش مجدد"

	case ops.ScopeSelected:
		if len(req.ProductIDs) == 0 {
			return nil, "", fmt.Errorf("هیچ محصولی انتخاب نشده است")
		}
		placeholders := make([]string, len(req.ProductIDs))
		args = make([]any, len(req.ProductIDs))
		for i, id := range req.ProductIDs {
			placeholders[i] = "?"
			args[i] = id
		}
		querySQL = fmt.Sprintf(
			"SELECT id FROM products WHERE is_merged = 0 AND id IN (%s) ORDER BY id ASC;",
			strings.Join(placeholders, ","),
		)
		summary = fmt.Sprintf("%d محصول انتخاب‌شده توسط کاربر", len(req.ProductIDs))

	case ops.ScopeCategories:
		if len(req.CategoryIDs) == 0 {
			return nil, "", fmt.Errorf("حداقل یک دسته‌بندی باید انتخاب شود")
		}
		placeholders := make([]string, len(req.CategoryIDs))
		args = make([]any, len(req.CategoryIDs))
		for i, id := range req.CategoryIDs {
			placeholders[i] = "?"
			args[i] = id
		}
		querySQL = fmt.Sprintf(
			"SELECT id FROM products WHERE is_merged = 0 AND category_id IN (%s) ORDER BY id ASC;",
			strings.Join(placeholders, ","),
		)
		summary = fmt.Sprintf("محصولات %d دسته‌بندی انتخاب‌شده", len(req.CategoryIDs))

	case ops.ScopeFiltered:
		whereClause, filterArgs := buildProductWhereClause(req.FilterQuery)
		querySQL = "SELECT p.id " + baseProductFilterJoins + " " + whereClause + " ORDER BY p.id ASC;"
		args = filterArgs
		summary = "محصولات منطبق با فیلترهای فعال"

	default:
		return nil, "", fmt.Errorf("محدوده انتخاب‌شده (%q) نامعتبر است", scope)
	}

	rows, err := r.db.DB().QueryContext(ctx, querySQL, args...)
	if err != nil {
		return nil, "", fmt.Errorf("خطا در استخراج محصولات هدف صف: %w", err)
	}
	defer rows.Close()

	ids := make([]int64, 0, 256)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, "", err
		}
		ids = append(ids, id)
	}
	return ids, summary, rows.Err()
}

// CreateJobWithItems رکورد Job و تمامی اقلام job_items (حتی ۱۱ تا ۱۰۰ هزار مورد) را اتمیک و سریع در یک تراکنش ثبت می‌کند.
func (r *JobRepository) CreateJobWithItems(ctx context.Context, job ops.Job, productIDs []int64, initialStage string, maxRetries int) (ops.Job, error) {
	if len(productIDs) == 0 {
		return ops.Job{}, fmt.Errorf("هیچ محصولی برای افزودن به صف پردازش وجود ندارد")
	}

	var jobID int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, execErr := tx.ExecContext(ctx, `
			INSERT INTO jobs (
				job_type, title, status, total_items, worker_count, config_json, started_at
			) VALUES (?, ?, 'pending', ?, ?, ?, strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
		`, job.JobType, job.Title, len(productIDs), job.WorkerCount, job.ConfigJSON)
		if execErr != nil {
			return fmt.Errorf("خطا در ایجاد رکورد Job: %w", execErr)
		}
		jobID, execErr = res.LastInsertId()
		if execErr != nil {
			return execErr
		}

		stmt, prepErr := tx.PrepareContext(ctx, `
			INSERT INTO job_items (
				job_id, product_id, priority, status, current_stage,
				completed_stages_json, retry_count, max_retries, idempotency_key
			) VALUES (?, ?, ?, 'pending', ?, '[]', 0, ?, ?)
		`)
		if prepErr != nil {
			return fmt.Errorf("خطا در آماده‌سازی درج اقلام صف: %w", prepErr)
		}
		defer stmt.Close()

		for idx, prodID := range productIDs {
			priority := len(productIDs) - idx
			idemKey := fmt.Sprintf("job-%d-prod-%d", jobID, prodID)
			if _, itemErr := stmt.ExecContext(ctx, jobID, prodID, priority, initialStage, maxRetries, idemKey); itemErr != nil {
				return fmt.Errorf("خطا در افزودن محصول %d به صف: %w", prodID, itemErr)
			}
		}

		return nil
	})
	if err != nil {
		return ops.Job{}, err
	}

	return r.GetJob(ctx, jobID)
}

// GetJob اطلاعات کامل یک Job را برمی‌گرداند.
func (r *JobRepository) GetJob(ctx context.Context, jobID int64) (ops.Job, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			id, job_type, title, status, total_items, completed_items, partial_items,
			failed_items, no_data_items, worker_count, config_json,
			started_at, paused_at, finished_at, created_at, updated_at
		FROM jobs
		WHERE id = ?;
	`, jobID)
	if err != nil {
		return ops.Job{}, err
	}
	defer rows.Close()

	list, err := scanJobs(rows)
	if err != nil {
		return ops.Job{}, err
	}
	if len(list) == 0 {
		return ops.Job{}, fmt.Errorf("پردازش (Job) با شناسه %d یافت نشد", jobID)
	}
	return list[0], nil
}

// ListJobs فهرست آخرین عملیات‌های پردازش را به ترتیب جدیدترین برمی‌گرداند.
func (r *JobRepository) ListJobs(ctx context.Context, limit int) ([]ops.Job, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			id, job_type, title, status, total_items, completed_items, partial_items,
			failed_items, no_data_items, worker_count, config_json,
			started_at, paused_at, finished_at, created_at, updated_at
		FROM jobs
		ORDER BY id DESC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن لیست پردازش‌ها: %w", err)
	}
	defer rows.Close()

	return scanJobs(rows)
}

// ListJobItems لیست صفحه‌بندی‌شده اقلام یک Job را همراه با نام محصول برمی‌گرداند.
func (r *JobRepository) ListJobItems(ctx context.Context, jobID int64, status string, page int, pageSize int) (ops.JobItemListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 30
	}
	if pageSize > 200 {
		pageSize = 200
	}

	whereParts := []string{"ji.job_id = ?"}
	args := []any{jobID}

	if st := strings.TrimSpace(status); st != "" && st != "all" {
		whereParts = append(whereParts, "ji.status = ?")
		args = append(args, st)
	}
	whereClause := "WHERE " + strings.Join(whereParts, " AND ")

	var total int64
	if err := r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM job_items ji "+whereClause, args...).Scan(&total); err != nil {
		return ops.JobItemListResult{}, err
	}

	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages == 0 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	offset := (page - 1) * pageSize

	listArgs := append(append([]any{}, args...), pageSize, offset)
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			ji.id, ji.job_id, ji.product_id, ji.priority, ji.status,
			ji.current_stage, ji.completed_stages_json, ji.retry_count, ji.max_retries,
			ji.next_retry_at, ji.idempotency_key, ji.last_error_code, ji.last_error_message,
			ji.started_at, ji.finished_at, ji.updated_at,
			COALESCE(p.name, '') AS product_name
		FROM job_items ji
		LEFT JOIN products p ON p.id = ji.product_id
		`+whereClause+`
		ORDER BY ji.priority DESC, ji.id ASC
		LIMIT ? OFFSET ?;
	`, listArgs...)
	if err != nil {
		return ops.JobItemListResult{}, err
	}
	defer rows.Close()

	items, err := scanJobItemViews(rows)
	if err != nil {
		return ops.JobItemListResult{}, err
	}

	return ops.JobItemListResult{
		Items:      items,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

// ClaimNextBatch یک دسته از اقلام قابل اجرا (pending، partially_completed بدون خطای نهایی یا retry_scheduled سررسیدشده) را به‌صورت اتمیک به وضعیت running می‌برد.
func (r *JobRepository) ClaimNextBatch(ctx context.Context, jobID int64, limit int) ([]ops.JobItemView, error) {
	if limit <= 0 {
		limit = 20
	}

	nowStr := time.Now().UTC().Format(time.RFC3339Nano)
	claimed := make([]ops.JobItemView, 0, limit)

	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `
			SELECT
				ji.id, ji.job_id, ji.product_id, ji.priority, ji.status,
				ji.current_stage, ji.completed_stages_json, ji.retry_count, ji.max_retries,
				ji.next_retry_at, ji.idempotency_key, ji.last_error_code, ji.last_error_message,
				ji.started_at, ji.finished_at, ji.updated_at,
				COALESCE(p.name, '') AS product_name
			FROM job_items ji
			LEFT JOIN products p ON p.id = ji.product_id
			WHERE ji.job_id = ?
			  AND (
				ji.status = 'pending'
				OR (ji.status = 'partially_completed' AND TRIM(ji.last_error_code) = '')
				OR (ji.status = 'retry_scheduled' AND (ji.next_retry_at IS NULL OR ji.next_retry_at <= ?))
			  )
			ORDER BY ji.priority DESC, ji.id ASC
			LIMIT ?;
		`, jobID, nowStr, limit)
		if err != nil {
			return err
		}

		items, scanErr := scanJobItemViews(rows)
		_ = rows.Close()
		if scanErr != nil {
			return scanErr
		}
		if len(items) == 0 {
			return nil
		}

		stmt, prepErr := tx.PrepareContext(ctx, `
			UPDATE job_items
			SET status = 'running',
			    started_at = COALESCE(started_at, strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`)
		if prepErr != nil {
			return prepErr
		}
		defer stmt.Close()

		for i := range items {
			if _, execErr := stmt.ExecContext(ctx, items[i].ID); execErr != nil {
				return execErr
			}
			items[i].Status = common.StatusRunning
		}

		claimed = items
		return nil
	})

	return claimed, err
}

// SaveItemStageCheckpoint پیشرفت دقیق هر مرحله تکمیل‌شده را بلافاصله در دیتابیس ذخیره می‌کند.
func (r *JobRepository) SaveItemStageCheckpoint(ctx context.Context, itemID int64, currentStage string, completedStagesJSON string) error {
	_, err := r.db.DB().ExecContext(ctx, `
		UPDATE job_items
		SET current_stage = ?,
		    completed_stages_json = ?,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ?
	`, currentStage, completedStagesJSON, itemID)
	return err
}

// MarkItemCompleted اتمام موفق یک محصول (یا وضعیت No Data) را با تفکیک دقیق ثبت می‌کند.
func (r *JobRepository) MarkItemCompleted(ctx context.Context, itemID int64, productID int64, isNoData bool, completedStagesJSON string, markProductCompleted bool) error {
	errCode := ""
	if isNoData {
		errCode = "NO_DATA"
	}

	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			UPDATE job_items
			SET status = 'completed',
			    completed_stages_json = ?,
			    last_error_code = ?,
			    last_error_message = '',
			    finished_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`, completedStagesJSON, errCode, itemID); err != nil {
			return err
		}

		if markProductCompleted {
			if _, err := tx.ExecContext(ctx, `
				UPDATE products
				SET processing_status = 'completed',
				    last_processed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
				    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ? AND is_merged = 0
			`, productID); err != nil {
				return err
			}
		} else {
			if _, err := tx.ExecContext(ctx, `
				UPDATE products
				SET last_processed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
				    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ? AND is_merged = 0
			`, productID); err != nil {
				return err
			}
		}

		return nil
	})
}

// MarkItemFailed خطا یا زمان‌بندی تلاش مجدد یک محصول را بدون از بین بردن Checkpoint مراحل قبلی ثبت می‌کند.
func (r *JobRepository) MarkItemFailed(
	ctx context.Context,
	itemID int64,
	productID int64,
	status common.ProcessingStatus,
	retryCount int,
	nextRetryAt *time.Time,
	completedStagesJSON string,
	errCode string,
	errMsg string,
) error {
	var nextRetryStr sql.NullString
	if nextRetryAt != nil {
		nextRetryStr = sql.NullString{String: nextRetryAt.UTC().Format(time.RFC3339Nano), Valid: true}
	}

	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `
			UPDATE job_items
			SET status = ?,
			    retry_count = ?,
			    next_retry_at = ?,
			    completed_stages_json = ?,
			    last_error_code = ?,
			    last_error_message = ?,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`, string(status), retryCount, nextRetryStr, completedStagesJSON, errCode, errMsg, itemID); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE products
			SET processing_status = ?,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ? AND is_merged = 0
		`, string(status), productID); err != nil {
			return err
		}

		return nil
	})
}

// UpdateJobStatus وضعیت کلی یک Job را به‌روزرسانی می‌کند.
func (r *JobRepository) UpdateJobStatus(ctx context.Context, jobID int64, status common.ProcessingStatus) error {
	var extraSQL string
	switch status {
	case common.StatusRunning:
		extraSQL = ", started_at = COALESCE(started_at, strftime('%Y-%m-%dT%H:%M:%fZ', 'now')), paused_at = NULL"
	case common.StatusPaused:
		extraSQL = ", paused_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')"
	case common.StatusCompleted, common.StatusFailed, common.StatusCancelled, common.StatusPartiallyCompleted:
		extraSQL = ", finished_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')"
	}

	_, err := r.db.DB().ExecContext(ctx, fmt.Sprintf(`
		UPDATE jobs
		SET status = ?,
		    updated_at = strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ', 'now')%s
		WHERE id = ?
	`, extraSQL), string(status), jobID)
	return err
}

// SyncJobCounters شمارنده‌های دقیق Job را مستقیماً از جدول job_items محاسبه و همگام می‌کند.
func (r *JobRepository) SyncJobCounters(ctx context.Context, jobID int64) (ops.Job, error) {
	var (
		completed int
		partial   int
		failed    int
		noData    int
	)

	err := r.db.DB().QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN status = 'completed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'partially_completed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status IN ('failed', 'retry_scheduled') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN status = 'completed' AND last_error_code = 'NO_DATA' THEN 1 ELSE 0 END), 0)
		FROM job_items
		WHERE job_id = ?;
	`, jobID).Scan(&completed, &partial, &failed, &noData)
	if err != nil {
		return ops.Job{}, err
	}

	if _, err := r.db.DB().ExecContext(ctx, `
		UPDATE jobs
		SET completed_items = ?,
		    partial_items = ?,
		    failed_items = ?,
		    no_data_items = ?,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ?
	`, completed, partial, failed, noData, jobID); err != nil {
		return ops.Job{}, err
	}

	return r.GetJob(ctx, jobID)
}

// CancelRemainingItems اقلام تمام‌نشده یک Job لغوشده را به وضعیت cancelled می‌برد (اقلام تکمیل‌شده حفظ می‌شوند).
func (r *JobRepository) CancelRemainingItems(ctx context.Context, jobID int64) error {
	_, err := r.db.DB().ExecContext(ctx, `
		UPDATE job_items
		SET status = 'cancelled',
		    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE job_id = ? AND status IN ('pending', 'running', 'paused', 'retry_scheduled', 'partially_completed')
	`, jobID)
	return err
}

// RequeueFailedItems اقلام ناموفق یا ناقص دارای خطای یک Job را بدون بازنویسی اقلام تکمیل‌شده برای تلاش مجدد آماده می‌کند.
func (r *JobRepository) RequeueFailedItems(ctx context.Context, jobID int64) (int64, error) {
	res, err := r.db.DB().ExecContext(ctx, `
		UPDATE job_items
		SET status = CASE
				WHEN completed_stages_json <> '[]' AND completed_stages_json <> '' THEN 'partially_completed'
				ELSE 'pending'
			END,
		    retry_count = 0,
		    next_retry_at = NULL,
		    last_error_code = '',
		    last_error_message = '',
		    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE job_id = ?
		  AND (
			status IN ('failed', 'retry_scheduled')
			OR (status = 'partially_completed' AND TRIM(last_error_code) <> '')
		  )
	`, jobID)
	if err != nil {
		return 0, err
	}
	affected, _ := res.RowsAffected()
	if affected > 0 {
		_, _ = r.db.DB().ExecContext(ctx, `
			UPDATE jobs
			SET status = 'paused',
			    finished_at = NULL,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`, jobID)
		_, _ = r.SyncJobCounters(ctx, jobID)
	}
	return affected, nil
}

// RecoverInterruptedJobs هنگام شروع مجدد برنامه پس از کرش یا قطع برق، آیتم‌های نیمه‌کاره (running) را بازیابی و Job را به paused می‌برد.
func (r *JobRepository) RecoverInterruptedJobs(ctx context.Context) (ops.RecoveryReport, error) {
	report := ops.RecoveryReport{
		RecoverableIDs: make([]int64, 0),
	}

	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			UPDATE job_items
			SET status = CASE
					WHEN completed_stages_json <> '[]' AND completed_stages_json <> '' THEN 'partially_completed'
					ELSE 'pending'
				END,
			    last_error_code = '',
			    last_error_message = '',
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE status = 'running';
		`)
		if err != nil {
			return fmt.Errorf("خطا در بازیابی آیتم‌های نیمه‌کاره صف: %w", err)
		}
		report.ResetItems, _ = res.RowsAffected()

		jobRows, err := tx.QueryContext(ctx, "SELECT id FROM jobs WHERE status = 'running';")
		if err != nil {
			return err
		}
		runningIDs := make([]int64, 0)
		for jobRows.Next() {
			var id int64
			if scanErr := jobRows.Scan(&id); scanErr != nil {
				_ = jobRows.Close()
				return scanErr
			}
			runningIDs = append(runningIDs, id)
		}
		if closeErr := jobRows.Close(); closeErr != nil {
			return closeErr
		}

		for _, jid := range runningIDs {
			if _, execErr := tx.ExecContext(ctx, `
				UPDATE jobs
				SET status = 'paused',
				    paused_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
				    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ?
			`, jid); execErr != nil {
				return execErr
			}
		}

		recRows, err := tx.QueryContext(ctx, "SELECT id FROM jobs WHERE status IN ('paused', 'pending') ORDER BY id DESC;")
		if err != nil {
			return err
		}
		for recRows.Next() {
			var id int64
			if scanErr := recRows.Scan(&id); scanErr != nil {
				_ = recRows.Close()
				return scanErr
			}
			report.RecoverableIDs = append(report.RecoverableIDs, id)
		}
		if closeErr := recRows.Close(); closeErr != nil {
			return closeErr
		}

		report.RecoveredJobs = len(runningIDs)
		return nil
	})
	if err != nil {
		return report, err
	}

	for _, id := range report.RecoverableIDs {
		_, _ = r.SyncJobCounters(ctx, id)
	}

	return report, nil
}

func scanJobs(rows *sql.Rows) ([]ops.Job, error) {
	list := make([]ops.Job, 0)
	for rows.Next() {
		var (
			j          ops.Job
			statusStr  string
			startedStr sql.NullString
			pausedStr  sql.NullString
			finishStr  sql.NullString
			createdStr string
			updatedStr string
		)
		if err := rows.Scan(
			&j.ID,
			&j.JobType,
			&j.Title,
			&statusStr,
			&j.TotalItems,
			&j.CompletedItems,
			&j.PartialItems,
			&j.FailedItems,
			&j.NoDataItems,
			&j.WorkerCount,
			&j.ConfigJSON,
			&startedStr,
			&pausedStr,
			&finishStr,
			&createdStr,
			&updatedStr,
		); err != nil {
			return nil, err
		}
		j.Status = common.ProcessingStatus(statusStr)
		if startedStr.Valid && startedStr.String != "" {
			t := parseSQLiteTime(startedStr.String)
			j.StartedAt = &t
		}
		if pausedStr.Valid && pausedStr.String != "" {
			t := parseSQLiteTime(pausedStr.String)
			j.PausedAt = &t
		}
		if finishStr.Valid && finishStr.String != "" {
			t := parseSQLiteTime(finishStr.String)
			j.FinishedAt = &t
		}
		j.CreatedAt = parseSQLiteTime(createdStr)
		j.UpdatedAt = parseSQLiteTime(updatedStr)
		list = append(list, j)
	}
	return list, rows.Err()
}

func scanJobItemViews(rows *sql.Rows) ([]ops.JobItemView, error) {
	items := make([]ops.JobItemView, 0)
	for rows.Next() {
		var (
			v          ops.JobItemView
			statusStr  string
			nextRetry  sql.NullString
			startedStr sql.NullString
			finishStr  sql.NullString
			updatedStr string
		)
		if err := rows.Scan(
			&v.ID,
			&v.JobID,
			&v.ProductID,
			&v.Priority,
			&statusStr,
			&v.CurrentStage,
			&v.CompletedStagesJSON,
			&v.RetryCount,
			&v.MaxRetries,
			&nextRetry,
			&v.IdempotencyKey,
			&v.LastErrorCode,
			&v.LastErrorMessage,
			&startedStr,
			&finishStr,
			&updatedStr,
			&v.ProductName,
		); err != nil {
			return nil, err
		}
		v.Status = common.ProcessingStatus(statusStr)
		if nextRetry.Valid && nextRetry.String != "" {
			t := parseSQLiteTime(nextRetry.String)
			v.NextRetryAt = &t
		}
		if startedStr.Valid && startedStr.String != "" {
			t := parseSQLiteTime(startedStr.String)
			v.StartedAt = &t
		}
		if finishStr.Valid && finishStr.String != "" {
			t := parseSQLiteTime(finishStr.String)
			v.FinishedAt = &t
		}
		v.UpdatedAt = parseSQLiteTime(updatedStr)
		items = append(items, v)
	}
	return items, rows.Err()
}