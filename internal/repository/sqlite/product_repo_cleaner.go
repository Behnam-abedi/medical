package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"medmarket-intelligence/internal/domain/product"
)

type productFKRef struct {
	table    string
	col      string
	onDelete string
}

// ListActiveBriefs محصولات فعال را با ترتیب پایدار (id ASC) در بسته‌های دلخواه (مثلاً ۵۰۰تایی) برمی‌گرداند.
func (r *ProductRepository) ListActiveBriefs(
	ctx context.Context,
	offset int,
	limit int,
	uncategorizedOnly bool,
) ([]product.ProductBrief, int64, error) {
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 {
		limit = 500
	}
	if limit > 2000 {
		limit = 2000
	}

	whereSQL := "p.is_merged = 0"
	if uncategorizedOnly {
		whereSQL += " AND p.category_id IS NULL AND NOT EXISTS (SELECT 1 FROM product_categories pc WHERE pc.product_id = p.id)"
	}

	var total int64
	if err := r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM products p WHERE "+whereSQL+";").Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("خطا در شمارش محصولات فعال: %w", err)
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT p.id, p.name, p.brand, p.category_id, COALESCE(c.name, '')
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE `+whereSQL+`
		ORDER BY p.id ASC
		LIMIT ? OFFSET ?;
	`, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("خطا در خواندن بسته محصولات: %w", err)
	}
	defer rows.Close()

	items := make([]product.ProductBrief, 0, limit)
	for rows.Next() {
		var (
			b     product.ProductBrief
			catID sql.NullInt64
		)
		if scanErr := rows.Scan(&b.ID, &b.Name, &b.Brand, &catID, &b.CategoryName); scanErr != nil {
			return nil, 0, scanErr
		}
		if catID.Valid {
			v := catID.Int64
			b.CategoryID = &v
		}
		items = append(items, b)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

// ListActiveBriefsByIDs اطلاعات خلاصه محصولات فعال را بر اساس فهرست شناسه‌ها برمی‌گرداند.
func (r *ProductRepository) ListActiveBriefsByIDs(ctx context.Context, ids []int64) ([]product.ProductBrief, error) {
	cleanIDs := dedupPositiveInt64s(ids)
	if len(cleanIDs) == 0 {
		return []product.ProductBrief{}, nil
	}

	out := make([]product.ProductBrief, 0, len(cleanIDs))
	const chunkSize = 400
	for start := 0; start < len(cleanIDs); start += chunkSize {
		end := start + chunkSize
		if end > len(cleanIDs) {
			end = len(cleanIDs)
		}
		chunk := cleanIDs[start:end]

		placeholders := make([]string, len(chunk))
		args := make([]any, len(chunk))
		for i, id := range chunk {
			placeholders[i] = "?"
			args[i] = id
		}

		rows, err := r.db.DB().QueryContext(ctx, fmt.Sprintf(`
			SELECT p.id, p.name, p.brand, p.category_id, COALESCE(c.name, '')
			FROM products p
			LEFT JOIN categories c ON c.id = p.category_id
			WHERE p.is_merged = 0 AND p.id IN (%s)
			ORDER BY p.id ASC;
		`, strings.Join(placeholders, ",")), args...)
		if err != nil {
			return nil, fmt.Errorf("خطا در خواندن محصولات بر اساس شناسه: %w", err)
		}
		for rows.Next() {
			var (
				b     product.ProductBrief
				catID sql.NullInt64
			)
			if scanErr := rows.Scan(&b.ID, &b.Name, &b.Brand, &catID, &b.CategoryName); scanErr != nil {
				_ = rows.Close()
				return nil, scanErr
			}
			if catID.Valid {
				v := catID.Int64
				b.CategoryID = &v
			}
			out = append(out, b)
		}
		if closeErr := rows.Close(); closeErr != nil {
			return nil, closeErr
		}
	}

	return out, nil
}

// DeleteProductsByIDs محصولات انتخاب‌شده را با شناسایی پویا و پاک‌سازی ایمن تمام وابستگی‌های Foreign Key حذف می‌کند.
func (r *ProductRepository) DeleteProductsByIDs(ctx context.Context, ids []int64) (int64, error) {
	cleanIDs := dedupPositiveInt64s(ids)
	if len(cleanIDs) == 0 {
		return 0, nil
	}

	var deletedTotal int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := ensureNoRunningJobsTx(ctx, tx); err != nil {
			return err
		}
		deleted, _, err := deleteProductsInTx(ctx, tx, cleanIDs)
		if err != nil {
			return err
		}
		deletedTotal = deleted
		if deletedTotal > 0 {
			if _, kwErr := cleanupOrphanKeywordsTx(ctx, tx); kwErr != nil {
				return kwErr
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}

	return deletedTotal, nil
}

// DeleteImportBatch یک لیست واردشده (بسته ورود) را همراه با تمام محصولات، دسته‌های ایجادشده مختص آن فایل، کلیدواژه‌های بی‌استفاده و سوابق وابسته به‌صورت اتمیک حذف می‌کند.
func (r *ProductRepository) DeleteImportBatch(ctx context.Context, batchID int64) (product.DeleteImportBatchResult, error) {
	if batchID <= 0 {
		return product.DeleteImportBatchResult{}, fmt.Errorf("شناسه لیست واردشده نامعتبر است")
	}

	var res product.DeleteImportBatchResult
	res.BatchID = batchID

	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := ensureNoRunningJobsTx(ctx, tx); err != nil {
			return err
		}

		if err := tx.QueryRowContext(ctx, "SELECT file_name FROM import_batches WHERE id = ?;", batchID).Scan(&res.FileName); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("لیست واردشده با شناسه #%d یافت نشد یا قبلاً حذف شده است", batchID)
			}
			return fmt.Errorf("خطا در خواندن اطلاعات بسته ورود: %w", err)
		}

		prodRows, err := tx.QueryContext(ctx, "SELECT id FROM products WHERE import_batch_id = ? ORDER BY id ASC;", batchID)
		if err != nil {
			return fmt.Errorf("خطا در دریافت محصولات بسته ورود: %w", err)
		}
		prodIDs := make([]int64, 0, 256)
		for prodRows.Next() {
			var pid int64
			if scanErr := prodRows.Scan(&pid); scanErr != nil {
				_ = prodRows.Close()
				return scanErr
			}
			prodIDs = append(prodIDs, pid)
		}
		if closeErr := prodRows.Close(); closeErr != nil {
			return closeErr
		}

		deletedProds, deletedJobs, err := deleteProductsInTx(ctx, tx, prodIDs)
		if err != nil {
			return err
		}
		res.DeletedProducts = deletedProds
		res.DeletedJobs = deletedJobs

		deletedCats, err := cleanupUnusedImportCategoriesTx(ctx, tx, batchID)
		if err != nil {
			return err
		}
		res.DeletedCategories = deletedCats

		deletedKws, err := cleanupOrphanKeywordsTx(ctx, tx)
		if err != nil {
			return err
		}
		res.DeletedKeywords = deletedKws

		if _, err := tx.ExecContext(ctx, "DELETE FROM import_batches WHERE id = ?;", batchID); err != nil {
			return fmt.Errorf("خطا در حذف رکورد بسته ورود: %w", err)
		}

		return nil
	})
	if err != nil {
		return product.DeleteImportBatchResult{}, err
	}

	res.Message = fmt.Sprintf(
		"لیست «%s» با %d محصول و %d دسته‌بندی اختصاصی به‌طور کامل از حافظه نرم‌افزار حذف شد.",
		res.FileName, res.DeletedProducts, res.DeletedCategories,
	)
	return res, nil
}

func ensureNoRunningJobsTx(ctx context.Context, tx *sql.Tx) error {
	var runningJobs int64
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM jobs WHERE status = 'running';").Scan(&runningJobs); err != nil {
		return fmt.Errorf("خطا در بررسی وضعیت صف‌های پردازش: %w", err)
	}
	if runningJobs > 0 {
		return fmt.Errorf("در حال حاضر یک صف پردازش در حال اجرا است؛ لطفاً ابتدا از بخش «مدیریت پردازش‌ها» آن را متوقف یا لغو کنید")
	}
	return nil
}

func deleteProductsInTx(ctx context.Context, tx *sql.Tx, cleanIDs []int64) (int64, int64, error) {
	if len(cleanIDs) == 0 {
		return 0, 0, nil
	}

	tableSet, fkRefs, err := loadProductFKRefs(ctx, tx)
	if err != nil {
		return 0, 0, fmt.Errorf("خطا در شناسایی وابستگی‌های دیتابیس: %w", err)
	}

	affectedJobIDs := make(map[int64]struct{})
	var deletedTotal int64

	const chunkSize = 400
	for start := 0; start < len(cleanIDs); start += chunkSize {
		end := start + chunkSize
		if end > len(cleanIDs) {
			end = len(cleanIDs)
		}
		chunk := cleanIDs[start:end]
		placeholders, args := buildInClause(chunk)

		if tableSet["job_items"] {
			jobRows, jErr := tx.QueryContext(ctx, fmt.Sprintf("SELECT DISTINCT job_id FROM job_items WHERE product_id IN (%s);", placeholders), args...)
			if jErr != nil {
				return 0, 0, fmt.Errorf("خطا در شناسایی صف‌های مرتبط با محصولات: %w", jErr)
			}
			for jobRows.Next() {
				var jid int64
				if scanErr := jobRows.Scan(&jid); scanErr != nil {
					_ = jobRows.Close()
					return 0, 0, scanErr
				}
				affectedJobIDs[jid] = struct{}{}
			}
			if closeErr := jobRows.Close(); closeErr != nil {
				return 0, 0, closeErr
			}
		}

		// ۱-الف. بازگرداندن منابع منتقل‌شده متعلق به محصولات اولیه ادغام‌شده پیش از حذف محصول اصلی
		if tableSet["product_sources"] {
			restoreArgs := append(append([]any{}, args...), args...)
			if _, execErr := tx.ExecContext(ctx, fmt.Sprintf(`
				UPDATE product_sources
				SET product_id = original_product_id,
				    updated_at = strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ', 'now')
				WHERE product_id IN (%s)
				  AND original_product_id IS NOT NULL
				  AND original_product_id != product_id
				  AND original_product_id NOT IN (%s)
				  AND EXISTS (SELECT 1 FROM products p2 WHERE p2.id = product_sources.original_product_id);
			`, placeholders, placeholders), restoreArgs...); execErr != nil {
				return 0, 0, fmt.Errorf("خطا در بازگردانی منابع محصولات اولیه پیش از حذف: %w", execErr)
			}
		}

		// ۱. آزادسازی محصولاتی که درون این محصولات ادغام شده بودند
		if _, execErr := tx.ExecContext(ctx, fmt.Sprintf(`
			UPDATE products
			SET is_merged = 0,
			    merged_into_id = NULL,
			    updated_at = strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ', 'now')
			WHERE merged_into_id IN (%s);
		`, placeholders), args...); execErr != nil {
			return 0, 0, fmt.Errorf("خطا در آزادسازی محصولات مدغم‌شده: %w", execErr)
		}

		// ۲. پاک‌سازی خطاها و آیتم‌های صف پردازش مرتبط با محصولات
		if tableSet["error_records"] {
			if _, execErr := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM error_records WHERE product_id IN (%s);", placeholders), args...); execErr != nil {
				return 0, 0, fmt.Errorf("خطا در پاک‌سازی error_records محصولات: %w", execErr)
			}
		}
		if tableSet["job_items"] {
			if _, execErr := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM job_items WHERE product_id IN (%s);", placeholders), args...); execErr != nil {
				return 0, 0, fmt.Errorf("خطا در پاک‌سازی job_items محصولات: %w", execErr)
			}
		}

		// ۳. پاک‌سازی خودکار سایر جدول‌های دارای کلید خارجی به products (در صورت نبود CASCADE یا SET NULL)
		for _, ref := range fkRefs {
			if ref.table == "error_records" || ref.table == "job_items" {
				continue
			}
			if ref.onDelete == "CASCADE" || ref.onDelete == "SET NULL" {
				continue
			}

			qTable := quoteSQLiteIdent(ref.table)
			qCol := quoteSQLiteIdent(ref.col)

			if ref.table == "system_logs" || ref.table == "ai_usage_ledger" {
				if _, execErr := tx.ExecContext(ctx, fmt.Sprintf("UPDATE %s SET %s = NULL WHERE %s IN (%s);", qTable, qCol, qCol, placeholders), args...); execErr != nil {
					return 0, 0, fmt.Errorf("خطا در پاک‌سازی ارجاع %s.%s: %w", ref.table, ref.col, execErr)
				}
			} else {
				if _, execErr := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM %s WHERE %s IN (%s);", qTable, qCol, placeholders), args...); execErr != nil {
					return 0, 0, fmt.Errorf("خطا در پاک‌سازی %s.%s: %w", ref.table, ref.col, execErr)
				}
			}
		}

		// ۴. حذف نهایی محصولات این بسته
		res, execErr := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM products WHERE id IN (%s);", placeholders), args...)
		if execErr != nil {
			return 0, 0, fmt.Errorf("خطا در حذف محصولات: %w", execErr)
		}
		if aff, _ := res.RowsAffected(); aff > 0 {
			deletedTotal += aff
		}
	}

	deletedJobs, err := reconcileAffectedJobsTx(ctx, tx, affectedJobIDs)
	if err != nil {
		return 0, 0, err
	}

	return deletedTotal, deletedJobs, nil
}

func reconcileAffectedJobsTx(ctx context.Context, tx *sql.Tx, affectedJobIDs map[int64]struct{}) (int64, error) {
	var deletedJobs int64
	for jobID := range affectedJobIDs {
		var (
			total     int
			completed int
			partial   int
			failed    int
			noData    int
		)
		if err := tx.QueryRowContext(ctx, `
			SELECT
				COUNT(*),
				COALESCE(SUM(CASE WHEN status = 'completed' THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN status = 'partially_completed' THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN status IN ('failed', 'retry_scheduled') THEN 1 ELSE 0 END), 0),
				COALESCE(SUM(CASE WHEN status = 'completed' AND last_error_code = 'NO_DATA' THEN 1 ELSE 0 END), 0)
			FROM job_items
			WHERE job_id = ?;
		`, jobID).Scan(&total, &completed, &partial, &failed, &noData); err != nil {
			return 0, fmt.Errorf("خطا در همگام‌سازی صف پردازش #%d: %w", jobID, err)
		}

		if total == 0 {
			res, delErr := tx.ExecContext(ctx, "DELETE FROM jobs WHERE id = ?;", jobID)
			if delErr != nil {
				return 0, fmt.Errorf("خطا در حذف صف پردازش خالی #%d: %w", jobID, delErr)
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				deletedJobs += aff
			}
			continue
		}

		if _, updErr := tx.ExecContext(ctx, `
			UPDATE jobs
			SET total_items = ?,
			    completed_items = ?,
			    partial_items = ?,
			    failed_items = ?,
			    no_data_items = ?,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?;
		`, total, completed, partial, failed, noData, jobID); updErr != nil {
			return 0, fmt.Errorf("خطا در به‌روزرسانی شمارنده صف پردازش #%d: %w", jobID, updErr)
		}
	}
	return deletedJobs, nil
}

func cleanupUnusedImportCategoriesTx(ctx context.Context, tx *sql.Tx, batchID int64) (int64, error) {
	var deletedCats int64
	for {
		res, err := tx.ExecContext(ctx, `
			DELETE FROM categories
			WHERE (import_batch_id = ? OR (import_batch_id IS NULL AND source_type = 'import'))
			  AND NOT EXISTS (
				SELECT 1 FROM products p
				WHERE p.category_id = categories.id OR p.suggested_category_id = categories.id
			  )
			  AND NOT EXISTS (
				SELECT 1 FROM product_categories pc
				WHERE pc.category_id = categories.id
			  )
			  AND NOT EXISTS (
				SELECT 1 FROM categories ch WHERE ch.parent_id = categories.id
			  );
		`, batchID)
		if err != nil {
			return 0, fmt.Errorf("خطا در پاک‌سازی دسته‌بندی‌های فایل واردشده: %w", err)
		}
		aff, _ := res.RowsAffected()
		if aff == 0 {
			break
		}
		deletedCats += aff
	}

	// دسته‌بندی‌هایی که هنوز توسط محصولات فایل‌های دیگر استفاده می‌شوند حفظ شده و پیوند بسته حذف‌شده از آن‌ها جدا می‌شود.
	if _, err := tx.ExecContext(ctx, `
		UPDATE categories
		SET import_batch_id = NULL,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE import_batch_id = ?;
	`, batchID); err != nil {
		return 0, fmt.Errorf("خطا در آزادسازی دسته‌بندی‌های مشترک: %w", err)
	}

	return deletedCats, nil
}

func cleanupOrphanKeywordsTx(ctx context.Context, tx *sql.Tx) (int64, error) {
	res, err := tx.ExecContext(ctx, `
		DELETE FROM keywords
		WHERE NOT EXISTS (SELECT 1 FROM product_keywords pk WHERE pk.keyword_id = keywords.id)
		  AND NOT EXISTS (SELECT 1 FROM keyword_metrics_history kmh WHERE kmh.keyword_id = keywords.id)
		  AND NOT EXISTS (SELECT 1 FROM keyword_monthly_volumes kmv WHERE kmv.keyword_id = keywords.id)
		  AND NOT EXISTS (SELECT 1 FROM trends_series_history tsh WHERE tsh.keyword_id = keywords.id);
	`)
	if err != nil {
		return 0, fmt.Errorf("خطا در پاک‌سازی کلمات کلیدی بدون محصول: %w", err)
	}
	aff, _ := res.RowsAffected()
	return aff, nil
}

func buildInClause(ids []int64) (string, []any) {
	placeholders := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		placeholders[i] = "?"
		args[i] = id
	}
	return strings.Join(placeholders, ","), args
}

func loadProductFKRefs(ctx context.Context, tx *sql.Tx) (map[string]bool, []productFKRef, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT name
		FROM sqlite_master
		WHERE type = 'table' AND name NOT LIKE 'sqlite_%';
	`)
	if err != nil {
		return nil, nil, err
	}

	tableNames := make([]string, 0, 32)
	tableSet := make(map[string]bool, 32)
	for rows.Next() {
		var name string
		if scanErr := rows.Scan(&name); scanErr != nil {
			_ = rows.Close()
			return nil, nil, scanErr
		}
		tableNames = append(tableNames, name)
		tableSet[name] = true
	}
	if closeErr := rows.Close(); closeErr != nil {
		return nil, nil, closeErr
	}

	refs := make([]productFKRef, 0)
	for _, tbl := range tableNames {
		if tbl == "products" {
			continue
		}
		fkRows, fkErr := tx.QueryContext(ctx, fmt.Sprintf("PRAGMA foreign_key_list(%s);", quoteSQLiteIdent(tbl)))
		if fkErr != nil {
			return nil, nil, fkErr
		}
		for fkRows.Next() {
			var (
				fkID     int
				seq      int
				refTable string
				fromCol  string
				toCol    sql.NullString
				onUpdate string
				onDelete string
				match    string
			)
			if scanErr := fkRows.Scan(&fkID, &seq, &refTable, &fromCol, &toCol, &onUpdate, &onDelete, &match); scanErr != nil {
				_ = fkRows.Close()
				return nil, nil, scanErr
			}
			if strings.EqualFold(strings.TrimSpace(refTable), "products") {
				refs = append(refs, productFKRef{
					table:    tbl,
					col:      fromCol,
					onDelete: strings.ToUpper(strings.TrimSpace(onDelete)),
				})
			}
		}
		if closeErr := fkRows.Close(); closeErr != nil {
			return nil, nil, closeErr
		}
	}

	return tableSet, refs, nil
}

func quoteSQLiteIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

func dedupPositiveInt64s(in []int64) []int64 {
	seen := make(map[int64]struct{}, len(in))
	out := make([]int64, 0, len(in))
	for _, id := range in {
		if id <= 0 {
			continue
		}
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// GetRelevanceReviewStats آمار کلی بررسی مرتبط‌بودن محصولات توسط AI و تصمیمات کاربر را برمی‌گرداند.
func (r *ProductRepository) GetRelevanceReviewStats(ctx context.Context) (product.RelevanceReviewStats, error) {
	var stats product.RelevanceReviewStats
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT
			COUNT(*) AS total_active,
			COALESCE(SUM(CASE WHEN ai_relevance_status != 'unreviewed' THEN 1 ELSE 0 END), 0) AS total_reviewed,
			COALESCE(SUM(CASE WHEN ai_relevance_status = 'unreviewed' THEN 1 ELSE 0 END), 0) AS total_unreviewed,
			COALESCE(SUM(CASE WHEN ai_relevance_status = 'flagged_irrelevant' THEN 1 ELSE 0 END), 0) AS total_flagged,
			COALESCE(SUM(CASE WHEN ai_relevance_status IN ('kept_relevant', 'kept_by_user') THEN 1 ELSE 0 END), 0) AS total_kept
		FROM products
		WHERE is_merged = 0
	`).Scan(
		&stats.TotalActive,
		&stats.TotalReviewed,
		&stats.TotalUnreviewed,
		&stats.TotalFlaggedIrrelevant,
		&stats.TotalKept,
	)
	if err != nil {
		return product.RelevanceReviewStats{}, fmt.Errorf("خطا در خواندن آمار بررسی پالایش AI: %w", err)
	}
	return stats, nil
}

// ensureFrozenCleanerBatches صفحه‌بندی ثابت محصولات فعال برای اندازه بسته مشخص را در دیتابیس تثبیت می‌کند
// تا حذف یا بررسی محصولات یک صفحه هیچ‌گاه باعث جابه‌جایی محصولات از صفحه‌های بعدی به این صفحه نشود.
func (r *ProductRepository) ensureFrozenCleanerBatches(ctx context.Context, batchSize int) (int, error) {
	if batchSize < 20 {
		batchSize = 20
	}
	if batchSize > 1000 {
		batchSize = 1000
	}

	var totalBatches int
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		// پاک‌سازی رکوردهای متعلق به محصولاتی که قبلاً ادغام شده‌اند
		if _, delErr := tx.ExecContext(ctx, `
			DELETE FROM cleaner_batch_assignments
			WHERE batch_size = ?
			  AND product_id IN (SELECT id FROM products WHERE is_merged != 0)
		`, batchSize); delErr != nil {
			return delErr
		}

		// یافتن محصولات فعالِ جدیدی که هنوز به صفحه‌ای در این batch_size تخصیص نیافته‌اند
		rows, qErr := tx.QueryContext(ctx, `
			SELECT p.id
			FROM products p
			LEFT JOIN cleaner_batch_assignments cba
			  ON cba.product_id = p.id AND cba.batch_size = ?
			WHERE p.is_merged = 0 AND cba.product_id IS NULL
			ORDER BY p.id ASC
		`, batchSize)
		if qErr != nil {
			return qErr
		}
		unassigned := make([]int64, 0, 64)
		for rows.Next() {
			var pid int64
			if scanErr := rows.Scan(&pid); scanErr != nil {
				_ = rows.Close()
				return scanErr
			}
			unassigned = append(unassigned, pid)
		}
		if rErr := rows.Err(); rErr != nil {
			_ = rows.Close()
			return rErr
		}
		_ = rows.Close()

		if len(unassigned) > 0 {
			var maxBatch int
			if maxErr := tx.QueryRowContext(ctx, `
				SELECT COALESCE(MAX(batch_number), 0)
				FROM cleaner_batch_assignments
				WHERE batch_size = ?
			`, batchSize).Scan(&maxBatch); maxErr != nil {
				return maxErr
			}

			stmt, prepErr := tx.PrepareContext(ctx, `
				INSERT INTO cleaner_batch_assignments (batch_size, batch_number, product_id)
				VALUES (?, ?, ?)
			`)
			if prepErr != nil {
				return prepErr
			}
			defer stmt.Close()

			for idx, pid := range unassigned {
				batchNo := maxBatch + 1 + (idx / batchSize)
				if _, execErr := stmt.ExecContext(ctx, batchSize, batchNo, pid); execErr != nil {
					return execErr
				}
			}
		}

		if maxErr := tx.QueryRowContext(ctx, `
			SELECT COALESCE(MAX(batch_number), 0)
			FROM cleaner_batch_assignments
			WHERE batch_size = ?
		`, batchSize).Scan(&totalBatches); maxErr != nil {
			return maxErr
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("خطا در تثبیت صفحه‌بندی پالایش: %w", err)
	}
	if totalBatches <= 0 {
		totalBatches = 1
	}
	return totalBatches, nil
}

// ResetCleanerBatches صفحه‌بندی ثابت اندازه بسته مشخص را به‌صورت دستی برای محصولات فعال باقی‌مانده از نو می‌سازد.
func (r *ProductRepository) ResetCleanerBatches(ctx context.Context, batchSize int) (int, error) {
	if batchSize < 20 {
		batchSize = 20
	}
	if batchSize > 1000 {
		batchSize = 1000
	}
	if err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		_, delErr := tx.ExecContext(ctx, `DELETE FROM cleaner_batch_assignments WHERE batch_size = ?`, batchSize)
		return delErr
	}); err != nil {
		return 0, fmt.Errorf("خطا در بازنشانی صفحه‌بندی پالایش: %w", err)
	}
	return r.ensureFrozenCleanerBatches(ctx, batchSize)
}

// ListRelevanceBatchBriefs یک صفحه ثابت از محصولات فعال را با تفکیک وضعیت بررسی‌شده / بررسی‌نشده واکشی می‌کند.
func (r *ProductRepository) ListRelevanceBatchBriefs(
	ctx context.Context,
	batchNumber int,
	batchSize int,
	includeReviewed bool,
) (product.RelevanceBatchSelection, error) {
	if batchNumber < 1 {
		batchNumber = 1
	}
	if batchSize < 20 {
		batchSize = 20
	}
	if batchSize > 1000 {
		batchSize = 1000
	}

	totalBatches, err := r.ensureFrozenCleanerBatches(ctx, batchSize)
	if err != nil {
		return product.RelevanceBatchSelection{}, err
	}
	if batchNumber > totalBatches {
		batchNumber = totalBatches
	}

	stats, err := r.GetRelevanceReviewStats(ctx)
	if err != nil {
		return product.RelevanceBatchSelection{}, err
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			p.id,
			p.name,
			p.brand,
			p.category_id,
			COALESCE(c.name, '') AS category_name,
			COALESCE(p.ai_relevance_status, 'unreviewed') AS ai_relevance_status
		FROM cleaner_batch_assignments cba
		INNER JOIN products p ON p.id = cba.product_id
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE cba.batch_size = ? AND cba.batch_number = ? AND p.is_merged = 0
		ORDER BY p.id ASC
	`, batchSize, batchNumber)
	if err != nil {
		return product.RelevanceBatchSelection{}, fmt.Errorf("خطا در واکشی صفحه پالایش محصولات: %w", err)
	}
	defer rows.Close()

	pageProductIDs := make([]int64, 0, batchSize)
	unreviewed := make([]product.ProductBrief, 0, batchSize)
	allPageItems := make([]product.ProductBrief, 0, batchSize)
	alreadyReviewed := 0

	for rows.Next() {
		var (
			b      product.ProductBrief
			catID  sql.NullInt64
			status string
		)
		if scanErr := rows.Scan(&b.ID, &b.Name, &b.Brand, &catID, &b.CategoryName, &status); scanErr != nil {
			return product.RelevanceBatchSelection{}, fmt.Errorf("خطا در خواندن ردیف پالایش: %w", scanErr)
		}
		if catID.Valid {
			v := catID.Int64
			b.CategoryID = &v
		}
		pageProductIDs = append(pageProductIDs, b.ID)
		if strings.TrimSpace(status) == "" || status == "unreviewed" {
			unreviewed = append(unreviewed, b)
		} else {
			alreadyReviewed++
		}
		if includeReviewed {
			allPageItems = append(allPageItems, b)
		}
	}
	if err := rows.Err(); err != nil {
		return product.RelevanceBatchSelection{}, err
	}

	selectedItems := unreviewed
	if includeReviewed {
		selectedItems = allPageItems
	}

	pageEmptyDeleted := len(pageProductIDs) == 0 && stats.TotalActive > 0

	return product.RelevanceBatchSelection{
		Stats:               stats,
		BatchNumber:         batchNumber,
		TotalBatches:        totalBatches,
		PageTotal:           len(pageProductIDs),
		PageUnreviewedCount: len(unreviewed),
		PageAlreadyReviewed: alreadyReviewed,
		AllPageReviewed:     len(pageProductIDs) > 0 && len(unreviewed) == 0,
		PageEmptyDeleted:    pageEmptyDeleted,
		PageProductIDs:      pageProductIDs,
		Items:               selectedItems,
	}, nil
}

// SaveRelevanceReviews وضعیت بررسی AI یا تصمیم «عدم حذف» کاربر را برای لیستی از محصولات در دیتابیس ذخیره می‌کند.
func (r *ProductRepository) SaveRelevanceReviews(ctx context.Context, records []product.RelevanceReviewRecord) (int64, error) {
	if len(records) == 0 {
		return 0, nil
	}

	var updatedCount int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		stmt, prepErr := tx.PrepareContext(ctx, `
			UPDATE products
			SET ai_relevance_status = ?,
			    ai_relevance_reason = ?,
			    ai_relevance_mode = ?,
			    ai_relevance_reviewed_at = CASE WHEN ? = 'unreviewed' THEN NULL ELSE strftime('%Y-%m-%dT%H:%M:%fZ', 'now') END,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ? AND is_merged = 0
		`)
		if prepErr != nil {
			return prepErr
		}
		defer stmt.Close()

		for _, rec := range records {
			if rec.ProductID <= 0 {
				continue
			}
			status := strings.TrimSpace(rec.Status)
			switch status {
			case "flagged_irrelevant", "kept_relevant", "kept_by_user", "unreviewed":
			default:
				status = "kept_relevant"
			}
			mode := strings.TrimSpace(rec.Mode)
			reason := strings.TrimSpace(rec.Reason)
			if status == "kept_relevant" && reason == "" {
				reason = ""
			}

			res, execErr := stmt.ExecContext(ctx, status, reason, mode, status, rec.ProductID)
			if execErr != nil {
				return execErr
			}
			aff, _ := res.RowsAffected()
			updatedCount += aff
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("خطا در ذخیره وضعیت بررسی پالایش محصولات: %w", err)
	}
	return updatedCount, nil
}

// ListFlaggedIrrelevant محصولاتی که به‌عنوان نامرتبط نشانه‌گذاری شده و هنوز توسط کاربر حذف یا حفظ نشده‌اند را برمی‌گرداند.
func (r *ProductRepository) ListFlaggedIrrelevant(ctx context.Context, limit int) ([]product.RelevanceFlaggedItem, error) {
	if limit <= 0 {
		limit = 500
	}
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			p.id,
			p.name,
			p.brand,
			COALESCE(c.name, '') AS category_name,
			COALESCE(p.ai_relevance_reason, '') AS ai_relevance_reason,
			COALESCE(p.ai_relevance_mode, '') AS ai_relevance_mode,
			p.ai_relevance_reviewed_at
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.is_merged = 0 AND p.ai_relevance_status = 'flagged_irrelevant'
		ORDER BY COALESCE(p.ai_relevance_reviewed_at, p.updated_at) DESC, p.id ASC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در واکشی لیست محصولات نامرتبطِ بازبینی‌نشده: %w", err)
	}
	defer rows.Close()

	out := make([]product.RelevanceFlaggedItem, 0, 32)
	for rows.Next() {
		var (
			item       product.RelevanceFlaggedItem
			reviewedAt sql.NullString
		)
		if scanErr := rows.Scan(
			&item.ProductID,
			&item.ProductName,
			&item.Brand,
			&item.CategoryName,
			&item.Reason,
			&item.Mode,
			&reviewedAt,
		); scanErr != nil {
			return nil, fmt.Errorf("خطا در خواندن ردیف محصول نامرتبط: %w", scanErr)
		}
		if reviewedAt.Valid {
			v := reviewedAt.String
			item.ReviewedAt = &v
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// ListUnreviewedRelevanceBriefs محصولات فعال بررسی‌نشده را به‌ترتیب شناسه از کل کاتالوگ واکشی می‌کند
// (اگر limit <= 0 باشد، تمام محصولات بررسی‌نشده باقی‌مانده را برمی‌گرداند).
func (r *ProductRepository) ListUnreviewedRelevanceBriefs(
	ctx context.Context,
	limit int,
) ([]product.ProductBrief, product.RelevanceReviewStats, error) {
	stats, err := r.GetRelevanceReviewStats(ctx)
	if err != nil {
		return nil, product.RelevanceReviewStats{}, err
	}
	if limit <= 0 || limit > 100000 {
		limit = 100000
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			p.id,
			p.name,
			p.brand,
			p.category_id,
			COALESCE(c.name, '') AS category_name
		FROM products p
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE p.is_merged = 0
		  AND COALESCE(NULLIF(TRIM(p.ai_relevance_status), ''), 'unreviewed') = 'unreviewed'
		ORDER BY p.id ASC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, stats, fmt.Errorf("خطا در واکشی صف محصولات بررسی‌نشده پالایش: %w", err)
	}
	defer rows.Close()

	capHint := limit
	if capHint > 1024 {
		capHint = 1024
	}
	items := make([]product.ProductBrief, 0, capHint)
	for rows.Next() {
		var (
			b     product.ProductBrief
			catID sql.NullInt64
		)
		if scanErr := rows.Scan(&b.ID, &b.Name, &b.Brand, &catID, &b.CategoryName); scanErr != nil {
			return nil, stats, fmt.Errorf("خطا در خواندن محصول بررسی‌نشده پالایش: %w", scanErr)
		}
		if catID.Valid {
			v := catID.Int64
			b.CategoryID = &v
		}
		items = append(items, b)
	}
	if err := rows.Err(); err != nil {
		return nil, stats, err
	}
	return items, stats, nil
}