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

// LogRepository پیاده‌سازی SQLite برای ذخیره، جستجو و فیلتر لاگ‌های ساختاریافته.
type LogRepository struct {
	db *Database
}

// NewLogRepository نمونه جدید مخزن لاگ را می‌سازد.
func NewLogRepository(db *Database) *LogRepository {
	return &LogRepository{db: db}
}

// Insert یک رکورد لاگ ساختاریافته را در جدول system_logs ثبت می‌کند.
func (r *LogRepository) Insert(ctx context.Context, entry ops.SystemLog) (int64, error) {
	createdAt := entry.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}

	var prodID sql.NullInt64
	if entry.ProductID != nil && *entry.ProductID > 0 {
		prodID = sql.NullInt64{Int64: *entry.ProductID, Valid: true}
	}

	details := strings.TrimSpace(entry.DetailsJSON)
	if details == "" {
		details = "{}"
	}

	res, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO system_logs (
			created_at, level, operation_id, product_id, product_name,
			module, api_name, request_type, duration_ms, request_status,
			retry_count, error_code, message, details_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		createdAt.Format(time.RFC3339Nano),
		string(entry.Level),
		entry.OperationID,
		prodID,
		entry.ProductName,
		entry.Module,
		entry.APIName,
		entry.RequestType,
		entry.DurationMs,
		entry.RequestStatus,
		entry.RetryCount,
		entry.ErrorCode,
		entry.Message,
		details,
	)
	if err != nil {
		return 0, fmt.Errorf("خطا در ثبت لاگ در دیتابیس: %w", err)
	}
	return res.LastInsertId()
}

func buildLogWhereClause(q ops.LogQuery) (string, []any) {
	parts := []string{"1 = 1"}
	args := make([]any, 0, 12)

	if s := strings.TrimSpace(q.Search); s != "" {
		like := "%" + s + "%"
		parts = append(parts, "(message LIKE ? OR details_json LIKE ? OR operation_id LIKE ? OR product_name LIKE ? OR error_code LIKE ?)")
		args = append(args, like, like, like, like, like)
	}
	if lvl := strings.ToUpper(strings.TrimSpace(q.Level)); lvl != "" && lvl != "ALL" {
		parts = append(parts, "level = ?")
		args = append(args, lvl)
	}
	if mod := strings.TrimSpace(q.Module); mod != "" && mod != "all" {
		parts = append(parts, "module = ?")
		args = append(args, mod)
	}
	if api := strings.TrimSpace(q.APIName); api != "" && api != "all" {
		parts = append(parts, "api_name = ?")
		args = append(args, api)
	}
	if opID := strings.TrimSpace(q.OperationID); opID != "" {
		parts = append(parts, "operation_id LIKE ?")
		args = append(args, "%"+opID+"%")
	}
	if q.ProductID != nil && *q.ProductID > 0 {
		parts = append(parts, "product_id = ?")
		args = append(args, *q.ProductID)
	} else if pq := strings.TrimSpace(q.ProductQuery); pq != "" {
		parts = append(parts, "product_name LIKE ?")
		args = append(args, "%"+pq+"%")
	}
	if code := strings.TrimSpace(q.ErrorCode); code != "" && code != "all" {
		parts = append(parts, "error_code LIKE ?")
		args = append(args, "%"+code+"%")
	}
	if status := strings.TrimSpace(q.RequestStatus); status != "" && status != "all" {
		parts = append(parts, "request_status = ?")
		args = append(args, status)
	}
	if from := strings.TrimSpace(q.DateFrom); from != "" {
		parts = append(parts, "created_at >= ?")
		args = append(args, from)
	}
	if to := strings.TrimSpace(q.DateTo); to != "" {
		if len(to) == 10 {
			to += "T23:59:59.999Z"
		}
		parts = append(parts, "created_at <= ?")
		args = append(args, to)
	}

	return "WHERE " + strings.Join(parts, " AND "), args
}

// List لاگ‌های فیلترشده را با صفحه‌بندی سمت دیتابیس برمی‌گرداند.
func (r *LogRepository) List(ctx context.Context, query ops.LogQuery) (ops.LogListResult, error) {
	page := query.Page
	if page < 1 {
		page = 1
	}
	pageSize := query.PageSize
	if pageSize < 1 {
		pageSize = 50
	}
	if pageSize > 200 {
		pageSize = 200
	}

	whereClause, args := buildLogWhereClause(query)

	var total int64
	if err := r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM system_logs "+whereClause, args...).Scan(&total); err != nil {
		return ops.LogListResult{}, fmt.Errorf("خطا در شمارش لاگ‌ها: %w", err)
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
			id, created_at, level, operation_id, product_id, product_name,
			module, api_name, request_type, duration_ms, request_status,
			retry_count, error_code, message, details_json
		FROM system_logs
		`+whereClause+`
		ORDER BY id DESC
		LIMIT ? OFFSET ?;
	`, listArgs...)
	if err != nil {
		return ops.LogListResult{}, fmt.Errorf("خطا در خواندن لیست لاگ‌ها: %w", err)
	}
	defer rows.Close()

	items, err := scanSystemLogs(rows)
	if err != nil {
		return ops.LogListResult{}, err
	}

	return ops.LogListResult{
		Items:      items,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

// ListForExport تمام لاگ‌های منطبق با فیلتر فعال را برای خروجی فایل برمی‌گرداند.
func (r *LogRepository) ListForExport(ctx context.Context, query ops.LogQuery) ([]ops.SystemLog, error) {
	whereClause, args := buildLogWhereClause(query)
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			id, created_at, level, operation_id, product_id, product_name,
			module, api_name, request_type, duration_ms, request_status,
			retry_count, error_code, message, details_json
		FROM system_logs
		`+whereClause+`
		ORDER BY id DESC;
	`, args...)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن لاگ‌ها برای خروجی: %w", err)
	}
	defer rows.Close()

	return scanSystemLogs(rows)
}

// GetFilterOptions مقادیر یکتای ماژول‌ها، APIها و کدهای خطای ثبت‌شده را برمی‌گرداند.
func (r *LogRepository) GetFilterOptions(ctx context.Context) (ops.LogFilterOptions, error) {
	opts := ops.LogFilterOptions{
		Modules:    make([]string, 0),
		APINames:   make([]string, 0),
		ErrorCodes: make([]string, 0),
	}

	readDistinct := func(col string) ([]string, error) {
		rows, err := r.db.DB().QueryContext(ctx, fmt.Sprintf("SELECT DISTINCT %s FROM system_logs WHERE TRIM(%s) <> '' ORDER BY %s ASC;", col, col, col))
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := make([]string, 0)
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, rows.Err()
	}

	var err error
	if opts.Modules, err = readDistinct("module"); err != nil {
		return opts, err
	}
	if opts.APINames, err = readDistinct("api_name"); err != nil {
		return opts, err
	}
	if opts.ErrorCodes, err = readDistinct("error_code"); err != nil {
		return opts, err
	}

	return opts, nil
}

// ListProductRetryHistory تاریخچه لاگ‌ها و تلاش‌های مجدد مرتبط با یک محصول مشخص را برمی‌گرداند.
func (r *LogRepository) ListProductRetryHistory(ctx context.Context, productID int64, limit int) ([]ops.SystemLog, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			id, created_at, level, operation_id, product_id, product_name,
			module, api_name, request_type, duration_ms, request_status,
			retry_count, error_code, message, details_json
		FROM system_logs
		WHERE product_id = ?
		ORDER BY id DESC
		LIMIT ?;
	`, productID, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن سابقه تلاش مجدد محصول: %w", err)
	}
	defer rows.Close()

	return scanSystemLogs(rows)
}

func scanSystemLogs(rows *sql.Rows) ([]ops.SystemLog, error) {
	items := make([]ops.SystemLog, 0)
	for rows.Next() {
		var (
			item         ops.SystemLog
			createdAtStr string
			levelStr     string
			prodID       sql.NullInt64
		)
		if err := rows.Scan(
			&item.ID,
			&createdAtStr,
			&levelStr,
			&item.OperationID,
			&prodID,
			&item.ProductName,
			&item.Module,
			&item.APIName,
			&item.RequestType,
			&item.DurationMs,
			&item.RequestStatus,
			&item.RetryCount,
			&item.ErrorCode,
			&item.Message,
			&item.DetailsJSON,
		); err != nil {
			return nil, fmt.Errorf("خطا در خواندن ردیف لاگ: %w", err)
		}
		item.CreatedAt = parseSQLiteTime(createdAtStr)
		item.Level = common.LogLevel(levelStr)
		if prodID.Valid {
			v := prodID.Int64
			item.ProductID = &v
		}
		items = append(items, item)
	}
	return items, rows.Err()
}