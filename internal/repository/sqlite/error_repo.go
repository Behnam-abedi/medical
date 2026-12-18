package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"math"
	"strings"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
)

// ErrorRepository پیاده‌سازی SQLite برای مرکز خطاها (Failed Products & Error Center).
type ErrorRepository struct {
	db *Database
}

// NewErrorRepository نمونه جدید مخزن مرکز خطاها را می‌سازد.
func NewErrorRepository(db *Database) *ErrorRepository {
	return &ErrorRepository{db: db}
}

// Record یک خطای واقعی را در مرکز خطاها ثبت می‌کند (No Data هرگز در این جدول ثبت نمی‌شود).
func (r *ErrorRepository) Record(ctx context.Context, input ops.RecordErrorInput) (ops.ErrorRecord, error) {
	if string(input.ErrorCategory) == "no_data" {
		return ops.ErrorRecord{}, fmt.Errorf("وضعیت No Data نباید به‌عنوان خطا (Failed) ثبت شود")
	}

	stage := strings.TrimSpace(input.Stage)
	if stage == "" {
		stage = "processing"
	}
	msg := strings.TrimSpace(input.ErrorMessage)
	if msg == "" {
		msg = "خطای ثبت‌شده بدون توضیح"
	}

	var jobID, jobItemID, prodID sql.NullInt64
	if input.JobID != nil && *input.JobID > 0 {
		jobID = sql.NullInt64{Int64: *input.JobID, Valid: true}
	}
	if input.JobItemID != nil && *input.JobItemID > 0 {
		jobItemID = sql.NullInt64{Int64: *input.JobItemID, Valid: true}
	}
	if input.ProductID != nil && *input.ProductID > 0 {
		prodID = sql.NullInt64{Int64: *input.ProductID, Valid: true}
	}

	var id int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, execErr := tx.ExecContext(ctx, `
			INSERT INTO error_records (
				job_id, job_item_id, product_id, product_name, stage,
				error_category, error_code, error_message, technical_details,
				retry_count, status
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'open')
		`,
			jobID,
			jobItemID,
			prodID,
			strings.TrimSpace(input.ProductName),
			stage,
			string(input.ErrorCategory),
			strings.TrimSpace(input.ErrorCode),
			msg,
			strings.TrimSpace(input.TechnicalDetails),
			input.RetryCount,
		)
		if execErr != nil {
			return fmt.Errorf("خطا در ثبت رکورد مرکز خطاها: %w", execErr)
		}
		id, execErr = res.LastInsertId()
		if execErr != nil {
			return execErr
		}

		if prodID.Valid {
			_, _ = tx.ExecContext(ctx, `
				UPDATE products
				SET processing_status = 'failed',
				    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ? AND is_merged = 0
			`, prodID.Int64)
		}

		return nil
	})
	if err != nil {
		return ops.ErrorRecord{}, err
	}

	return r.getByID(ctx, id)
}

func buildErrorWhereClause(q ops.ErrorQuery) (string, []any) {
	parts := []string{"1 = 1"}
	args := make([]any, 0, 10)

	if s := strings.TrimSpace(q.Search); s != "" {
		like := "%" + s + "%"
		parts = append(parts, "(product_name LIKE ? OR error_message LIKE ? OR error_code LIKE ? OR technical_details LIKE ? OR stage LIKE ?)")
		args = append(args, like, like, like, like, like)
	}
	if cat := strings.TrimSpace(q.ErrorCategory); cat != "" && cat != "all" {
		parts = append(parts, "error_category = ?")
		args = append(args, cat)
	}
	if st := strings.TrimSpace(q.Status); st != "" && st != "all" {
		parts = append(parts, "status = ?")
		args = append(args, st)
	}
	if stage := strings.TrimSpace(q.Stage); stage != "" && stage != "all" {
		parts = append(parts, "stage = ?")
		args = append(args, stage)
	}
	if from := strings.TrimSpace(q.DateFrom); from != "" {
		parts = append(parts, "occurred_at >= ?")
		args = append(args, from)
	}
	if to := strings.TrimSpace(q.DateTo); to != "" {
		if len(to) == 10 {
			to += "T23:59:59.999Z"
		}
		parts = append(parts, "occurred_at <= ?")
		args = append(args, to)
	}

	return "WHERE " + strings.Join(parts, " AND "), args
}

// List لیست صفحه‌بندی‌شده خطاها را مطابق فیلترها برمی‌گرداند.
func (r *ErrorRepository) List(ctx context.Context, query ops.ErrorQuery) (ops.ErrorListResult, error) {
	page := query.Page
	if page < 1 {
		page = 1
	}
	pageSize := query.PageSize
	if pageSize < 1 {
		pageSize = 30
	}
	if pageSize > 200 {
		pageSize = 200
	}

	whereClause, args := buildErrorWhereClause(query)

	var total int64
	if err := r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM error_records "+whereClause, args...).Scan(&total); err != nil {
		return ops.ErrorListResult{}, fmt.Errorf("خطا در شمارش رکوردهای خطا: %w", err)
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
			id, job_id, job_item_id, product_id, product_name, stage,
			error_category, error_code, error_message, technical_details,
			retry_count, status, occurred_at, resolved_at
		FROM error_records
		`+whereClause+`
		ORDER BY id DESC
		LIMIT ? OFFSET ?;
	`, listArgs...)
	if err != nil {
		return ops.ErrorListResult{}, fmt.Errorf("خطا در خواندن لیست خطاها: %w", err)
	}
	defer rows.Close()

	items, err := scanErrorRecords(rows)
	if err != nil {
		return ops.ErrorListResult{}, err
	}

	return ops.ErrorListResult{
		Items:      items,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

// ListForExport تمام رکوردهای منطبق با فیلتر مرکز خطاها را برای خروجی Excel و CSV برمی‌گرداند.
func (r *ErrorRepository) ListForExport(ctx context.Context, query ops.ErrorQuery) ([]ops.ErrorRecord, error) {
	whereClause, args := buildErrorWhereClause(query)
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			id, job_id, job_item_id, product_id, product_name, stage,
			error_category, error_code, error_message, technical_details,
			retry_count, status, occurred_at, resolved_at
		FROM error_records
		`+whereClause+`
		ORDER BY id DESC;
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن خطاها برای خروجی: %w", err)
	}
	defer rows.Close()

	return scanErrorRecords(rows)
}

// Summary آمار تجمعی مرکز خطاها به تفکیک وضعیت و دسته را برمی‌گرداند.
func (r *ErrorRepository) Summary(ctx context.Context) (ops.ErrorSummary, error) {
	summary := ops.ErrorSummary{
		CategoryCounts:  make(map[string]int64),
		AvailableStages: make([]string, 0),
	}

	rows, err := r.db.DB().QueryContext(ctx, "SELECT status, COUNT(*) FROM error_records GROUP BY status;")
	if err != nil {
		return summary, err
	}
	for rows.Next() {
		var st string
		var cnt int64
		if scanErr := rows.Scan(&st, &cnt); scanErr != nil {
			_ = rows.Close()
			return summary, scanErr
		}
		summary.TotalErrors += cnt
		switch st {
		case "open":
			summary.OpenCount = cnt
		case "retrying":
			summary.RetryingCount = cnt
		case "resolved":
			summary.ResolvedCount = cnt
		case "dismissed":
			summary.DismissedCount = cnt
		}
	}
	if closeErr := rows.Close(); closeErr != nil {
		return summary, closeErr
	}

	catRows, err := r.db.DB().QueryContext(ctx, `
		SELECT error_category, COUNT(*)
		FROM error_records
		WHERE status IN ('open', 'retrying')
		GROUP BY error_category;
	`)
	if err != nil {
		return summary, err
	}
	for catRows.Next() {
		var cat string
		var cnt int64
		if scanErr := catRows.Scan(&cat, &cnt); scanErr != nil {
			_ = catRows.Close()
			return summary, scanErr
		}
		summary.CategoryCounts[cat] = cnt
	}
	if closeErr := catRows.Close(); closeErr != nil {
		return summary, closeErr
	}

	stageRows, err := r.db.DB().QueryContext(ctx, "SELECT DISTINCT stage FROM error_records WHERE TRIM(stage) <> '' ORDER BY stage ASC;")
	if err != nil {
		return summary, err
	}
	for stageRows.Next() {
		var stg string
		if scanErr := stageRows.Scan(&stg); scanErr != nil {
			_ = stageRows.Close()
			return summary, scanErr
		}
		summary.AvailableStages = append(summary.AvailableStages, stg)
	}
	if closeErr := stageRows.Close(); closeErr != nil {
		return summary, closeErr
	}

	return summary, nil
}

// ScheduleRetry خطاهای انتخاب‌شده (یا تمام خطاهای باز) را برای تلاش مجدد زمان‌بندی کرده و وضعیت محصول را به retry_scheduled تغییر می‌دهد.
func (r *ErrorRepository) ScheduleRetry(ctx context.Context, errorIDs []int64, allOpen bool) (ops.ErrorActionResult, error) {
	if !allOpen && len(errorIDs) == 0 {
		return ops.ErrorActionResult{}, fmt.Errorf("هیچ موردی برای تلاش مجدد انتخاب نشده است")
	}

	var affectedErrors, affectedProducts int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		targetIDs := errorIDs
		if allOpen {
			rows, err := tx.QueryContext(ctx, "SELECT id FROM error_records WHERE status = 'open';")
			if err != nil {
				return err
			}
			targetIDs = make([]int64, 0)
			for rows.Next() {
				var id int64
				if scanErr := rows.Scan(&id); scanErr != nil {
					_ = rows.Close()
					return scanErr
				}
				targetIDs = append(targetIDs, id)
			}
			if closeErr := rows.Close(); closeErr != nil {
				return closeErr
			}
		}

		if len(targetIDs) == 0 {
			return nil
		}

		seenProducts := make(map[int64]struct{})
		for _, errID := range targetIDs {
			var prodID, jobItemID sql.NullInt64
			if scanErr := tx.QueryRowContext(ctx, `
				SELECT product_id, job_item_id
				FROM error_records
				WHERE id = ? AND status IN ('open', 'retrying')
			`, errID).Scan(&prodID, &jobItemID); scanErr != nil {
				if scanErr == sql.ErrNoRows {
					continue
				}
				return scanErr
			}

			res, execErr := tx.ExecContext(ctx, `
				UPDATE error_records
				SET status = 'retrying',
				    retry_count = retry_count + 1
				WHERE id = ?
			`, errID)
			if execErr != nil {
				return execErr
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				affectedErrors += aff
			}

			if prodID.Valid {
				if _, dup := seenProducts[prodID.Int64]; !dup {
					seenProducts[prodID.Int64] = struct{}{}
					pRes, pErr := tx.ExecContext(ctx, `
						UPDATE products
						SET processing_status = 'retry_scheduled',
						    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
						WHERE id = ? AND is_merged = 0
					`, prodID.Int64)
					if pErr != nil {
						return pErr
					}
					if aff, _ := pRes.RowsAffected(); aff > 0 {
						affectedProducts += aff
					}
				}
			}

			if jobItemID.Valid {
				_, _ = tx.ExecContext(ctx, `
					UPDATE job_items
					SET status = 'retry_scheduled',
					    retry_count = retry_count + 1,
					    next_retry_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
					    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
					WHERE id = ?
				`, jobItemID.Int64)
			}
		}

		return nil
	})
	if err != nil {
		return ops.ErrorActionResult{}, err
	}

	return ops.ErrorActionResult{
		AffectedErrors:   affectedErrors,
		AffectedProducts: affectedProducts,
		Message:          fmt.Sprintf("%d خطا و %d محصول در صف تلاش مجدد (Retry Scheduled) قرار گرفتند.", affectedErrors, affectedProducts),
	}, nil
}

// RemoveFromQueue محصولات ناموفق انتخاب‌شده را از صف پردازش خارج می‌کند (بدون حذف خود محصول از بانک).
func (r *ErrorRepository) RemoveFromQueue(ctx context.Context, errorIDs []int64) (ops.ErrorActionResult, error) {
	if len(errorIDs) == 0 {
		return ops.ErrorActionResult{}, fmt.Errorf("هیچ موردی برای حذف از صف انتخاب نشده است")
	}

	var affectedErrors, affectedProducts int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		seenProducts := make(map[int64]struct{})
		for _, errID := range errorIDs {
			var prodID, jobItemID sql.NullInt64
			if scanErr := tx.QueryRowContext(ctx, `
				SELECT product_id, job_item_id
				FROM error_records
				WHERE id = ?
			`, errID).Scan(&prodID, &jobItemID); scanErr != nil {
				if scanErr == sql.ErrNoRows {
					continue
				}
				return scanErr
			}

			res, execErr := tx.ExecContext(ctx, `
				UPDATE error_records
				SET status = 'dismissed',
				    resolved_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ? AND status <> 'dismissed'
			`, errID)
			if execErr != nil {
				return execErr
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				affectedErrors += aff
			}

			if prodID.Valid {
				if _, dup := seenProducts[prodID.Int64]; !dup {
					seenProducts[prodID.Int64] = struct{}{}
					pRes, pErr := tx.ExecContext(ctx, `
						UPDATE products
						SET processing_status = 'paused',
						    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
						WHERE id = ? AND is_merged = 0
					`, prodID.Int64)
					if pErr != nil {
						return pErr
					}
					if aff, _ := pRes.RowsAffected(); aff > 0 {
						affectedProducts += aff
					}
				}
			}

			if jobItemID.Valid {
				_, _ = tx.ExecContext(ctx, `
					UPDATE job_items
					SET status = 'cancelled',
					    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
					WHERE id = ?
				`, jobItemID.Int64)
			}
		}
		return nil
	})
	if err != nil {
		return ops.ErrorActionResult{}, err
	}

	return ops.ErrorActionResult{
		AffectedErrors:   affectedErrors,
		AffectedProducts: affectedProducts,
		Message:          fmt.Sprintf("%d مورد از صف پردازش خارج شدند (محصولات اصلی در بانک اطلاعاتی حفظ شده‌اند).", affectedErrors),
	}, nil
}

// Resolve خطاهای انتخاب‌شده را به‌عنوان حل‌شده ثبت می‌کند.
func (r *ErrorRepository) Resolve(ctx context.Context, errorIDs []int64) (ops.ErrorActionResult, error) {
	if len(errorIDs) == 0 {
		return ops.ErrorActionResult{}, fmt.Errorf("هیچ موردی انتخاب نشده است")
	}

	var affected int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		for _, id := range errorIDs {
			res, execErr := tx.ExecContext(ctx, `
				UPDATE error_records
				SET status = 'resolved',
				    resolved_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ? AND status <> 'resolved'
			`, id)
			if execErr != nil {
				return execErr
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				affected += aff
			}
		}
		return nil
	})
	if err != nil {
		return ops.ErrorActionResult{}, err
	}

	return ops.ErrorActionResult{
		AffectedErrors: affected,
		Message:        fmt.Sprintf("%d خطا به‌عنوان برطرف‌شده ثبت شدند.", affected),
	}, nil
}

// DeleteErrors رکوردهای خطای انتخاب‌شده را به‌طور دائم از لیست پاک کرده و تلاش مجدد برای محصولات مرتبط را متوقف می‌کند.
func (r *ErrorRepository) DeleteErrors(ctx context.Context, errorIDs []int64) (ops.ErrorActionResult, error) {
	if len(errorIDs) == 0 {
		return ops.ErrorActionResult{}, fmt.Errorf("هیچ خطایی برای پاک کردن انتخاب نشده است")
	}

	var affectedErrors, affectedProducts int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		seenProducts := make(map[int64]struct{})
		productIDs := make([]int64, 0)

		for _, errID := range errorIDs {
			var prodID, jobItemID sql.NullInt64
			if scanErr := tx.QueryRowContext(ctx, `
				SELECT product_id, job_item_id
				FROM error_records
				WHERE id = ?
			`, errID).Scan(&prodID, &jobItemID); scanErr != nil {
				if scanErr == sql.ErrNoRows {
					continue
				}
				return scanErr
			}

			if jobItemID.Valid {
				if _, execErr := tx.ExecContext(ctx, `
					UPDATE job_items
					SET status = 'cancelled',
					    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
					WHERE id = ? AND status IN ('failed', 'retry_scheduled', 'pending')
				`, jobItemID.Int64); execErr != nil {
					return execErr
				}
			}

			res, execErr := tx.ExecContext(ctx, "DELETE FROM error_records WHERE id = ?;", errID)
			if execErr != nil {
				return execErr
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				affectedErrors += aff
			}

			if prodID.Valid {
				if _, dup := seenProducts[prodID.Int64]; !dup {
					seenProducts[prodID.Int64] = struct{}{}
					productIDs = append(productIDs, prodID.Int64)
				}
			}
		}

		for _, pid := range productIDs {
			var remainingOpen int64
			if scanErr := tx.QueryRowContext(ctx, `
				SELECT COUNT(*)
				FROM error_records
				WHERE product_id = ? AND status IN ('open', 'retrying')
			`, pid).Scan(&remainingOpen); scanErr != nil {
				return scanErr
			}
			if remainingOpen > 0 {
				continue
			}

			if _, execErr := tx.ExecContext(ctx, `
				UPDATE job_items
				SET status = 'cancelled',
				    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE product_id = ? AND status IN ('failed', 'retry_scheduled')
			`, pid); execErr != nil {
				return execErr
			}

			pRes, pErr := tx.ExecContext(ctx, `
				UPDATE products
				SET processing_status = 'paused',
				    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ? AND is_merged = 0 AND processing_status IN ('failed', 'retry_scheduled')
			`, pid)
			if pErr != nil {
				return pErr
			}
			if aff, _ := pRes.RowsAffected(); aff > 0 {
				affectedProducts += aff
			}
		}

		return nil
	})
	if err != nil {
		return ops.ErrorActionResult{}, err
	}

	return ops.ErrorActionResult{
		AffectedErrors:   affectedErrors,
		AffectedProducts: affectedProducts,
		Message:          fmt.Sprintf("%d خطا به‌طور کامل از لیست پاک شد و تلاش مجدد برای %d محصول متوقف گردید.", affectedErrors, affectedProducts),
	}, nil
}

// ClearAll کل لیست مرکز خطاها را خالی کرده و تمام محصولات ناموفق/در صف Retry را از تلاش مجدد خارج می‌کند (بدون حذف محصولات).
func (r *ErrorRepository) ClearAll(ctx context.Context) (ops.ErrorActionResult, error) {
	var affectedErrors, affectedProducts int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if _, execErr := tx.ExecContext(ctx, `
			UPDATE job_items
			SET status = 'cancelled',
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE status IN ('failed', 'retry_scheduled')
			   OR id IN (SELECT job_item_id FROM error_records WHERE job_item_id IS NOT NULL);
		`); execErr != nil {
			return execErr
		}

		pRes, pErr := tx.ExecContext(ctx, `
			UPDATE products
			SET processing_status = 'paused',
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE is_merged = 0 AND processing_status IN ('failed', 'retry_scheduled');
		`)
		if pErr != nil {
			return pErr
		}
		if aff, _ := pRes.RowsAffected(); aff > 0 {
			affectedProducts = aff
		}

		res, execErr := tx.ExecContext(ctx, "DELETE FROM error_records;")
		if execErr != nil {
			return execErr
		}
		if aff, _ := res.RowsAffected(); aff > 0 {
			affectedErrors = aff
		}

		return nil
	})
	if err != nil {
		return ops.ErrorActionResult{}, err
	}

	return ops.ErrorActionResult{
		AffectedErrors:   affectedErrors,
		AffectedProducts: affectedProducts,
		Message:          fmt.Sprintf("لیست خطاها به‌طور کامل خالی شد (%d خطا پاک و %d محصول از صف تلاش مجدد خارج شدند).", affectedErrors, affectedProducts),
	}, nil
}

func (r *ErrorRepository) getByID(ctx context.Context, id int64) (ops.ErrorRecord, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			id, job_id, job_item_id, product_id, product_name, stage,
			error_category, error_code, error_message, technical_details,
			retry_count, status, occurred_at, resolved_at
		FROM error_records
		WHERE id = ?;
	`, id)
	if err != nil {
		return ops.ErrorRecord{}, err
	}
	defer rows.Close()

	items, err := scanErrorRecords(rows)
	if err != nil {
		return ops.ErrorRecord{}, err
	}
	if len(items) == 0 {
		return ops.ErrorRecord{}, fmt.Errorf("رکورد خطا با شناسه %d یافت نشد", id)
	}
	return items[0], nil
}

func scanErrorRecords(rows *sql.Rows) ([]ops.ErrorRecord, error) {
	items := make([]ops.ErrorRecord, 0)
	for rows.Next() {
		var (
			rec         ops.ErrorRecord
			jobID       sql.NullInt64
			jobItemID   sql.NullInt64
			prodID      sql.NullInt64
			catStr      string
			occurredStr string
			resolvedStr sql.NullString
		)
		if err := rows.Scan(
			&rec.ID,
			&jobID,
			&jobItemID,
			&prodID,
			&rec.ProductName,
			&rec.Stage,
			&catStr,
			&rec.ErrorCode,
			&rec.ErrorMessage,
			&rec.TechnicalDetails,
			&rec.RetryCount,
			&rec.Status,
			&occurredStr,
			&resolvedStr,
		); err != nil {
			return nil, fmt.Errorf("خطا در خواندن رکورد خطا: %w", err)
		}
		if jobID.Valid {
			v := jobID.Int64
			rec.JobID = &v
		}
		if jobItemID.Valid {
			v := jobItemID.Int64
			rec.JobItemID = &v
		}
		if prodID.Valid {
			v := prodID.Int64
			rec.ProductID = &v
		}
		rec.ErrorCategory = common.ErrorCategory(catStr)
		rec.OccurredAt = parseSQLiteTime(occurredStr)
		if resolvedStr.Valid && resolvedStr.String != "" {
			t := parseSQLiteTime(resolvedStr.String)
			rec.ResolvedAt = &t
		}
		items = append(items, rec)
	}
	return items, rows.Err()
}