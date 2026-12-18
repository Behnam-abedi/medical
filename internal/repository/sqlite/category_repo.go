package sqlite

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/utils/textutil"
)

var standardMedicalCategories = []string{
	"تجهیزات پزشکی خانگی",
	"تجهیزات بیمارستانی",
	"تجهیزات مصرفی پزشکی",
	"تجهیزات تشخیصی",
	"ارتوپدی و توانبخشی",
	"تجهیزات آزمایشگاهی",
}

// CategoryRepository پیاده‌سازی SQLite برای مدیریت دسته‌بندی‌ها و ارتباط چنددسته‌ای محصولات.
type CategoryRepository struct {
	db *Database
}

// NewCategoryRepository نمونه جدید مخزن دسته‌بندی‌ها را می‌سازد.
func NewCategoryRepository(db *Database) *CategoryRepository {
	return &CategoryRepository{db: db}
}

func normalizeCategoryStatus(raw string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "suggested":
		return "suggested", true
	case "confirmed":
		return "confirmed", true
	case "inactive":
		return "inactive", true
	default:
		return "", false
	}
}

// ListWithCounts تمام دسته‌بندی‌ها را همراه با نام والد، وضعیت سه‌حالته و تعداد محصولات فعال آن‌ها برمی‌گرداند.
func (r *CategoryRepository) ListWithCounts(ctx context.Context) ([]product.CategoryWithCount, error) {
	const query = `
		SELECT
			c.id,
			c.name,
			c.slug,
			c.parent_id,
			COALESCE(parent.name, '') AS parent_name,
			c.source_type,
			COALESCE(NULLIF(c.status, ''), CASE WHEN c.is_confirmed = 1 THEN 'confirmed' ELSE 'suggested' END) AS status,
			c.is_confirmed,
			(
				SELECT COUNT(DISTINCT pid) FROM (
					SELECT pc.product_id AS pid
					FROM product_categories pc
					INNER JOIN products p1 ON p1.id = pc.product_id AND p1.is_merged = 0
					WHERE pc.category_id = c.id
					UNION
					SELECT p2.id AS pid
					FROM products p2
					WHERE p2.category_id = c.id AND p2.is_merged = 0
				)
			) AS product_count,
			c.created_at,
			c.updated_at
		FROM categories c
		LEFT JOIN categories parent ON parent.id = c.parent_id
		ORDER BY product_count DESC, c.name ASC;
	`

	rows, err := r.db.DB().QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("خطا در دریافت لیست دسته‌بندی‌ها: %w", err)
	}
	defer rows.Close()

	list := make([]product.CategoryWithCount, 0)
	for rows.Next() {
		var (
			item         product.CategoryWithCount
			parentID     sql.NullInt64
			isConfirmed  int
			createdAtStr string
			updatedAtStr string
		)
		if err := rows.Scan(
			&item.ID,
			&item.Name,
			&item.Slug,
			&parentID,
			&item.ParentName,
			&item.SourceType,
			&item.Status,
			&isConfirmed,
			&item.ProductCount,
			&createdAtStr,
			&updatedAtStr,
		); err != nil {
			return nil, fmt.Errorf("خطا در خواندن ردیف دسته‌بندی: %w", err)
		}
		if parentID.Valid {
			v := parentID.Int64
			item.ParentID = &v
		}
		item.IsConfirmed = item.Status == "confirmed" || isConfirmed == 1
		item.CreatedAt = parseSQLiteTime(createdAtStr)
		item.UpdatedAt = parseSQLiteTime(updatedAtStr)
		list = append(list, item)
	}

	return list, rows.Err()
}

// Create یک دسته‌بندی جدید با نام یکتا و وضعیت تأییدشده ایجاد می‌کند.
func (r *CategoryRepository) Create(ctx context.Context, input product.CreateCategoryInput) (product.CategoryWithCount, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return product.CategoryWithCount{}, fmt.Errorf("نام دسته‌بندی نمی‌تواند خالی باشد")
	}

	slug := textutil.MakeSlug(name)
	var parentID sql.NullInt64
	if input.ParentID != nil && *input.ParentID > 0 {
		parentID = sql.NullInt64{Int64: *input.ParentID, Valid: true}
	}

	sourceType := "manual"
	switch strings.ToLower(strings.TrimSpace(input.SourceType)) {
	case "import":
		sourceType = "import"
	case "ai", "ai_suggested":
		sourceType = "ai_suggested"
	}
	status, ok := normalizeCategoryStatus(input.Status)
	if !ok {
		status = "confirmed"
	}
	isConfirmed := 0
	if status == "confirmed" {
		isConfirmed = 1
	}

	res, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO categories (name, slug, parent_id, source_type, status, is_confirmed)
		VALUES (?, ?, ?, ?, ?, ?)
	`, name, slug, parentID, sourceType, status, isConfirmed)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return product.CategoryWithCount{}, fmt.Errorf("دسته‌بندی با نام مشابه %q از قبل وجود دارد", name)
		}
		return product.CategoryWithCount{}, fmt.Errorf("خطا در ایجاد دسته‌بندی: %w", err)
	}

	newID, err := res.LastInsertId()
	if err != nil {
		return product.CategoryWithCount{}, err
	}

	return r.getByID(ctx, newID)
}

// Update نام، والد یا وضعیت یک دسته‌بندی موجود را همراه با بررسی چرخه والد ویرایش می‌کند.
func (r *CategoryRepository) Update(ctx context.Context, input product.UpdateCategoryInput) (product.CategoryWithCount, error) {
	if input.ID <= 0 {
		return product.CategoryWithCount{}, fmt.Errorf("شناسه دسته‌بندی نامعتبر است")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return product.CategoryWithCount{}, fmt.Errorf("نام دسته‌بندی نمی‌تواند خالی باشد")
	}
	if input.ParentID != nil && *input.ParentID == input.ID {
		return product.CategoryWithCount{}, fmt.Errorf("یک دسته‌بندی نمی‌تواند والد خودش باشد")
	}

	slug := textutil.MakeSlug(name)
	var parentID sql.NullInt64
	if input.ParentID != nil && *input.ParentID > 0 {
		parentID = sql.NullInt64{Int64: *input.ParentID, Valid: true}
		if hasCycle, cycleErr := r.wouldCreateParentCycle(ctx, input.ID, *input.ParentID); cycleErr != nil {
			return product.CategoryWithCount{}, cycleErr
		} else if hasCycle {
			return product.CategoryWithCount{}, fmt.Errorf("انتخاب این والد باعث ایجاد حلقه در ساختار درختی دسته‌بندی‌ها می‌شود")
		}
	}

	status, ok := normalizeCategoryStatus(input.Status)
	if !ok {
		if strings.TrimSpace(input.Status) != "" {
			return product.CategoryWithCount{}, fmt.Errorf("وضعیت دسته‌بندی %q نامعتبر است", input.Status)
		}
		// در صورت عدم ارسال وضعیت جدید، دسته‌بندی ویرایش‌شده به‌صورت پیش‌فرض تأییدشده ذخیره می‌شود (سازگار با رفتار قبلی).
		status = "confirmed"
	}
	isConfirmed := 0
	if status == "confirmed" {
		isConfirmed = 1
	}

	res, err := r.db.DB().ExecContext(ctx, `
		UPDATE categories
		SET name = ?, slug = ?, parent_id = ?, status = ?, is_confirmed = ?,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ?
	`, name, slug, parentID, status, isConfirmed, input.ID)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return product.CategoryWithCount{}, fmt.Errorf("دسته‌بندی دیگری با نام مشابه %q وجود دارد", name)
		}
		return product.CategoryWithCount{}, fmt.Errorf("خطا در ویرایش دسته‌بندی: %w", err)
	}

	affected, _ := res.RowsAffected()
	if affected == 0 {
		return product.CategoryWithCount{}, fmt.Errorf("دسته‌بندی موردنظر یافت نشد")
	}

	return r.getByID(ctx, input.ID)
}

func (r *CategoryRepository) wouldCreateParentCycle(ctx context.Context, catID int64, proposedParentID int64) (bool, error) {
	curr := proposedParentID
	visited := map[int64]struct{}{catID: {}}
	for depth := 0; depth < 64 && curr > 0; depth++ {
		if _, seen := visited[curr]; seen {
			return true, nil
		}
		visited[curr] = struct{}{}
		var nextParent sql.NullInt64
		err := r.db.DB().QueryRowContext(ctx, "SELECT parent_id FROM categories WHERE id = ?;", curr).Scan(&nextParent)
		if err == sql.ErrNoRows {
			return false, nil
		}
		if err != nil {
			return false, fmt.Errorf("خطا در بررسی حلقه درخت دسته‌بندی: %w", err)
		}
		if !nextParent.Valid {
			return false, nil
		}
		curr = nextParent.Int64
	}
	return false, nil
}

// Delete دسته‌بندی را حذف می‌کند (محصولات مرتبط حذف نمی‌شوند و در صورت داشتن دسته دوم، دسته اصلی جدید ترفیع می‌یابد).
func (r *CategoryRepository) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("شناسه دسته‌بندی نامعتبر است")
	}

	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, "DELETE FROM categories WHERE id = ?;", id)
		if err != nil {
			return fmt.Errorf("خطا در حذف دسته‌بندی: %w", err)
		}
		affected, _ := res.RowsAffected()
		if affected == 0 {
			return fmt.Errorf("دسته‌بندی با شناسه %d یافت نشد", id)
		}
		return reconcilePrimaryCategoriesTx(ctx, tx)
	})
}

// DeleteBatch چندین دسته‌بندی را به‌صورت گروهی و اتمیک حذف می‌کند (بدون حذف محصولات).
func (r *CategoryRepository) DeleteBatch(ctx context.Context, ids []int64) (product.BulkDeleteCategoriesResult, error) {
	cleanIDs := dedupPositiveInt64s(ids)
	if len(cleanIDs) == 0 {
		return product.BulkDeleteCategoriesResult{}, fmt.Errorf("هیچ دسته‌بندی‌ای برای حذف انتخاب نشده است")
	}

	var deletedTotal int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		const chunkSize = 400
		for start := 0; start < len(cleanIDs); start += chunkSize {
			end := start + chunkSize
			if end > len(cleanIDs) {
				end = len(cleanIDs)
			}
			placeholders, args := buildInClause(cleanIDs[start:end])
			res, execErr := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM categories WHERE id IN (%s);", placeholders), args...)
			if execErr != nil {
				return fmt.Errorf("خطا در حذف گروهی دسته‌بندی‌ها: %w", execErr)
			}
			aff, _ := res.RowsAffected()
			deletedTotal += aff
		}
		return reconcilePrimaryCategoriesTx(ctx, tx)
	})
	if err != nil {
		return product.BulkDeleteCategoriesResult{}, err
	}

	return product.BulkDeleteCategoriesResult{
		RequestedCount: len(cleanIDs),
		DeletedCount:   deletedTotal,
		Message:        fmt.Sprintf("%d دسته‌بندی با موفقیت حذف شد (محصولات مرتبط حفظ شدند).", deletedTotal),
	}, nil
}

// MergeCategoryInto تمام محصولات، زیردسته‌ها و کلیدواژه‌های یک دسته‌بندی کم‌تقاضا را به‌صورت اتمیک به دسته‌بندی مقصد منتقل می‌کند.
func (r *CategoryRepository) MergeCategoryInto(ctx context.Context, req product.MergeCategoriesRequest) (product.MergeCategoriesResult, error) {
	if req.SourceCategoryID <= 0 || req.TargetCategoryID <= 0 {
		return product.MergeCategoriesResult{}, fmt.Errorf("شناسه دسته‌بندی مبدأ و مقصد الزامی است")
	}
	if req.SourceCategoryID == req.TargetCategoryID {
		return product.MergeCategoriesResult{}, fmt.Errorf("دسته‌بندی مبدأ و مقصد نمی‌توانند یکسان باشند")
	}

	res := product.MergeCategoriesResult{
		SourceCategoryID: req.SourceCategoryID,
		TargetCategoryID: req.TargetCategoryID,
	}

	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, "SELECT name FROM categories WHERE id = ?;", req.SourceCategoryID).Scan(&res.SourceCategoryName); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("دسته‌بندی مبدأ یافت نشد")
			}
			return err
		}
		if err := tx.QueryRowContext(ctx, "SELECT name FROM categories WHERE id = ?;", req.TargetCategoryID).Scan(&res.TargetCategoryName); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("دسته‌بندی مقصد یافت نشد")
			}
			return err
		}

		// اگر دسته مقصد خودش زیرمجموعه دسته مبدأ بوده، ابتدا والد آن را آزاد کن تا حلقه ایجاد نشود
		if _, err := tx.ExecContext(ctx, "UPDATE categories SET parent_id = NULL WHERE id = ? AND parent_id = ?;", req.TargetCategoryID, req.SourceCategoryID); err != nil {
			return err
		}

		// شمارش محصولات یکتای متصل به دسته مبدأ قبل از انتقال
		_ = tx.QueryRowContext(ctx, `
			SELECT COUNT(DISTINCT pid) FROM (
				SELECT product_id AS pid FROM product_categories WHERE category_id = ?
				UNION
				SELECT id AS pid FROM products WHERE category_id = ?
			);
		`, req.SourceCategoryID, req.SourceCategoryID).Scan(&res.MovedProductsCount)

		// ۱. انتقال اتصالات چنددسته‌ای از مبدأ به مقصد (با حفظ اولویت دسته اصلی در صورت اصلی بودن مبدأ)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO product_categories (product_id, category_id, is_primary, confidence, source_type, assigned_at)
			SELECT
				pc.product_id,
				?,
				pc.is_primary,
				pc.confidence,
				pc.source_type,
				strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			FROM product_categories pc
			WHERE pc.category_id = ?
			ON CONFLICT(product_id, category_id) DO UPDATE SET
				is_primary = MAX(product_categories.is_primary, excluded.is_primary);
		`, req.TargetCategoryID, req.SourceCategoryID); err != nil {
			return fmt.Errorf("خطا در انتقال اتصالات چنددسته‌ای محصولات: %w", err)
		}

		if _, err := tx.ExecContext(ctx, "DELETE FROM product_categories WHERE category_id = ?;", req.SourceCategoryID); err != nil {
			return err
		}

		// ۲. انتقال ستون دسته اصلی و پیشنهادی در جدول products
		if _, err := tx.ExecContext(ctx, `
			UPDATE products
			SET category_id = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE category_id = ?;
		`, req.TargetCategoryID, req.SourceCategoryID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			UPDATE products
			SET suggested_category_id = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE suggested_category_id = ?;
		`, req.TargetCategoryID, req.SourceCategoryID); err != nil {
			return err
		}

		// ۳. انتقال زیردسته‌های احتمالی به دسته مقصد
		subRes, err := tx.ExecContext(ctx, `
			UPDATE categories
			SET parent_id = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE parent_id = ? AND id <> ?;
		`, req.TargetCategoryID, req.SourceCategoryID, req.TargetCategoryID)
		if err != nil {
			return err
		}
		res.MovedSubcategoriesCount, _ = subRes.RowsAffected()

		// ۴. انتقال کلیدواژه‌های سئوی دسته مبدأ به دسته مقصد (در صورت وجود جدول category_keywords)
		_, _ = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO category_keywords (category_id, keyword_id, role, cluster_name, source_type, is_excluded)
			SELECT ?, keyword_id, role, cluster_name, source_type, is_excluded
			FROM category_keywords
			WHERE category_id = ?;
		`, req.TargetCategoryID, req.SourceCategoryID)
		_, _ = tx.ExecContext(ctx, "DELETE FROM category_keywords WHERE category_id = ?;", req.SourceCategoryID)

		// ۵. حذف یا غیرفعال‌سازی دسته مبدأ
		if req.DeleteSource {
			if _, err := tx.ExecContext(ctx, "DELETE FROM categories WHERE id = ?;", req.SourceCategoryID); err != nil {
				return fmt.Errorf("خطا در حذف دسته مبدأ پس از ادغام: %w", err)
			}
		} else {
			if _, err := tx.ExecContext(ctx, `
				UPDATE categories
				SET status = 'inactive', is_confirmed = 0, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ?;
			`, req.SourceCategoryID); err != nil {
				return err
			}
		}

		return reconcilePrimaryCategoriesTx(ctx, tx)
	})
	if err != nil {
		return product.MergeCategoriesResult{}, err
	}

	actionDesc := "حذف شد"
	if !req.DeleteSource {
		actionDesc = "غیرفعال شد"
	}
	res.Message = fmt.Sprintf(
		"دسته‌بندی «%s» با موفقیت در «%s» ادغام شد (%d محصول منتقل شد و دسته مبدأ %s).",
		res.SourceCategoryName, res.TargetCategoryName, res.MovedProductsCount, actionDesc,
	)
	return res, nil
}

// UpdateStatusBatch وضعیت گروهی دسته‌بندی‌ها را به تأییدشده، پیشنهادی یا غیرفعال تغییر می‌دهد.
func (r *CategoryRepository) UpdateStatusBatch(ctx context.Context, req product.BulkUpdateCategoryStatusRequest) (int64, error) {
	cleanIDs := dedupPositiveInt64s(req.CategoryIDs)
	if len(cleanIDs) == 0 {
		return 0, fmt.Errorf("هیچ دسته‌بندی‌ای انتخاب نشده است")
	}
	status, ok := normalizeCategoryStatus(req.Status)
	if !ok {
		return 0, fmt.Errorf("وضعیت درخواستی %q نامعتبر است", req.Status)
	}
	isConfirmed := 0
	if status == "confirmed" {
		isConfirmed = 1
	}

	var updatedTotal int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		const chunkSize = 400
		for start := 0; start < len(cleanIDs); start += chunkSize {
			end := start + chunkSize
			if end > len(cleanIDs) {
				end = len(cleanIDs)
			}
			placeholders, idArgs := buildInClause(cleanIDs[start:end])
			args := make([]any, 0, len(idArgs)+2)
			args = append(args, status, isConfirmed)
			args = append(args, idArgs...)
			res, execErr := tx.ExecContext(ctx, fmt.Sprintf(`
				UPDATE categories
				SET status = ?, is_confirmed = ?,
				    updated_at = strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ', 'now')
				WHERE id IN (%s);
			`, placeholders), args...)
			if execErr != nil {
				return fmt.Errorf("خطا در تغییر گروهی وضعیت دسته‌بندی‌ها: %w", execErr)
			}
			aff, _ := res.RowsAffected()
			updatedTotal += aff
		}
		return nil
	})
	return updatedTotal, err
}

// ExtractFromImportRaw دسته‌بندی‌های یکتای موجود در ستون خام فایل‌های واردشده را بدون اختصاص خودکار، به‌صورت پیشنهادی (suggested) استخراج می‌کند.
func (r *CategoryRepository) ExtractFromImportRaw(ctx context.Context, importBatchID *int64) (product.ExtractImportCategoriesResult, error) {
	result := product.ExtractImportCategoriesResult{
		SuggestedCategories: make([]product.CategoryWithCount, 0),
	}

	type rawCatEntry struct {
		name    string
		batchID sql.NullInt64
	}
	uniqueBySlug := make(map[string]rawCatEntry)
	orderedSlugs := make([]string, 0)

	var (
		rows *sql.Rows
		err  error
	)
	if importBatchID != nil && *importBatchID > 0 {
		rows, err = r.db.DB().QueryContext(ctx, `
			SELECT TRIM(raw_import_category) AS cat_name, MIN(import_batch_id)
			FROM products
			WHERE is_merged = 0
			  AND import_batch_id = ?
			  AND TRIM(COALESCE(raw_import_category, '')) <> ''
			GROUP BY TRIM(raw_import_category)
			ORDER BY cat_name COLLATE NOCASE ASC;
		`, *importBatchID)
	} else {
		rows, err = r.db.DB().QueryContext(ctx, `
			SELECT TRIM(raw_import_category) AS cat_name, MIN(import_batch_id)
			FROM products
			WHERE is_merged = 0
			  AND TRIM(COALESCE(raw_import_category, '')) <> ''
			GROUP BY TRIM(raw_import_category)
			ORDER BY cat_name COLLATE NOCASE ASC;
		`)
	}
	if err != nil {
		return result, fmt.Errorf("خطا در خواندن دسته‌بندی‌های خام فایل‌های واردشده: %w", err)
	}
	for rows.Next() {
		var (
			name    string
			batchID sql.NullInt64
		)
		if scanErr := rows.Scan(&name, &batchID); scanErr != nil {
			_ = rows.Close()
			return result, scanErr
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		slug := textutil.MakeSlug(name)
		if slug == "" {
			continue
		}
		if _, exists := uniqueBySlug[slug]; !exists {
			uniqueBySlug[slug] = rawCatEntry{name: name, batchID: batchID}
			orderedSlugs = append(orderedSlugs, slug)
		}
	}
	if closeErr := rows.Close(); closeErr != nil {
		return result, closeErr
	}

	result.FoundUniqueCount = len(orderedSlugs)
	if len(orderedSlugs) == 0 {
		result.Message = "هیچ مقدار دسته‌بندی خامی در فایل‌های واردشده یافت نشد."
		return result, nil
	}

	createdIDs := make([]int64, 0)
	err = r.db.WithTx(ctx, func(tx *sql.Tx) error {
		existingSlugs := make(map[string]struct{})
		catRows, qErr := tx.QueryContext(ctx, "SELECT slug FROM categories;")
		if qErr != nil {
			return fmt.Errorf("خطا در بارگذاری دسته‌بندی‌های موجود: %w", qErr)
		}
		for catRows.Next() {
			var slug string
			if scanErr := catRows.Scan(&slug); scanErr != nil {
				_ = catRows.Close()
				return scanErr
			}
			existingSlugs[slug] = struct{}{}
		}
		if closeErr := catRows.Close(); closeErr != nil {
			return closeErr
		}

		stmt, prepErr := tx.PrepareContext(ctx, `
			INSERT INTO categories (name, slug, source_type, status, is_confirmed, import_batch_id)
			VALUES (?, ?, 'import', 'suggested', 0, ?)
		`)
		if prepErr != nil {
			return fmt.Errorf("خطا در آماده‌سازی ثبت دسته‌بندی پیشنهادی: %w", prepErr)
		}
		defer stmt.Close()

		for _, slug := range orderedSlugs {
			if _, exists := existingSlugs[slug]; exists {
				result.AlreadyExistingCount++
				continue
			}
			entry := uniqueBySlug[slug]
			res, execErr := stmt.ExecContext(ctx, entry.name, slug, entry.batchID)
			if execErr != nil {
				if strings.Contains(strings.ToLower(execErr.Error()), "unique") {
					result.AlreadyExistingCount++
					continue
				}
				return fmt.Errorf("خطا در ایجاد دسته‌بندی پیشنهادی %q: %w", entry.name, execErr)
			}
			if newID, idErr := res.LastInsertId(); idErr == nil && newID > 0 {
				createdIDs = append(createdIDs, newID)
			}
			existingSlugs[slug] = struct{}{}
			result.CreatedSuggestedCount++
		}
		return nil
	})
	if err != nil {
		return result, err
	}

	for _, id := range createdIDs {
		if item, getErr := r.getByID(ctx, id); getErr == nil {
			result.SuggestedCategories = append(result.SuggestedCategories, item)
		}
	}

	if result.CreatedSuggestedCount == 0 {
		result.Message = fmt.Sprintf("از %d دسته‌بندی یکتای موجود در فایل‌ها، تمام موارد قبلاً در سیستم ثبت شده بودند.", result.FoundUniqueCount)
	} else {
		result.Message = fmt.Sprintf("%d دسته‌بندی جدید به‌عنوان «پیشنهادی (استخراج از فایل)» ثبت شد (%d مورد از قبل موجود بود). پس از بررسی می‌توانید آن‌ها را تأیید یا حذف کنید.", result.CreatedSuggestedCount, result.AlreadyExistingCount)
	}
	return result, nil
}

// SeedStandardMedical شش دسته‌بندی پایه تجهیزات پزشکی را در صورت نبودن اضافه می‌کند.
func (r *CategoryRepository) SeedStandardMedical(ctx context.Context) (int, error) {
	created := 0
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT OR IGNORE INTO categories (name, slug, source_type, status, is_confirmed)
			VALUES (?, ?, 'manual', 'confirmed', 1)
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, name := range standardMedicalCategories {
			res, execErr := stmt.ExecContext(ctx, name, textutil.MakeSlug(name))
			if execErr != nil {
				return execErr
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				created++
			}
		}
		return nil
	})
	return created, err
}

// AssignProductsCategory یک دسته‌بندی تأییدشده (یا nil برای حذف دسته‌بندی) را به محصولات انتخاب‌شده اختصاص می‌دهد و product_categories را همگام می‌کند.
func (r *CategoryRepository) AssignProductsCategory(ctx context.Context, req product.AssignCategoryRequest) (int64, error) {
	if len(req.ProductIDs) == 0 {
		return 0, fmt.Errorf("هیچ محصولی انتخاب نشده است")
	}

	var catID sql.NullInt64
	if req.CategoryID != nil && *req.CategoryID > 0 {
		catID = sql.NullInt64{Int64: *req.CategoryID, Valid: true}
	}

	var totalUpdated int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			UPDATE products
			SET category_id = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ? AND is_merged = 0
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		clearLinksStmt, err := tx.PrepareContext(ctx, `DELETE FROM product_categories WHERE product_id = ?;`)
		if err != nil {
			return err
		}
		defer clearLinksStmt.Close()

		demotePrimaryStmt, err := tx.PrepareContext(ctx, `UPDATE product_categories SET is_primary = 0 WHERE product_id = ?;`)
		if err != nil {
			return err
		}
		defer demotePrimaryStmt.Close()

		upsertLinkStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO product_categories (product_id, category_id, is_primary, source_type, assigned_at)
			VALUES (?, ?, 1, 'manual', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
			ON CONFLICT(product_id, category_id) DO UPDATE SET
				is_primary = 1,
				source_type = 'manual',
				assigned_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		`)
		if err != nil {
			return err
		}
		defer upsertLinkStmt.Close()

		for _, prodID := range req.ProductIDs {
			res, execErr := stmt.ExecContext(ctx, catID, prodID)
			if execErr != nil {
				return execErr
			}
			aff, _ := res.RowsAffected()
			if aff == 0 {
				continue
			}
			if !catID.Valid {
				if _, delErr := clearLinksStmt.ExecContext(ctx, prodID); delErr != nil {
					return delErr
				}
			} else {
				if _, demErr := demotePrimaryStmt.ExecContext(ctx, prodID); demErr != nil {
					return demErr
				}
				if _, upsErr := upsertLinkStmt.ExecContext(ctx, prodID, catID.Int64); upsErr != nil {
					return upsErr
				}
			}
			totalUpdated += aff
		}
		return nil
	})

	return totalUpdated, err
}

// SetProductCategories لیست دسته‌بندی‌های چندگانه یک محصول را تنظیم کرده و دسته اصلی را با products.category_id همگام می‌کند.
func (r *CategoryRepository) SetProductCategories(ctx context.Context, req product.SetProductCategoriesRequest) error {
	if req.ProductID <= 0 {
		return fmt.Errorf("شناسه محصول نامعتبر است")
	}

	cleanCatIDs := dedupPositiveInt64s(req.CategoryIDs)

	var primaryID sql.NullInt64
	if len(cleanCatIDs) > 0 {
		chosen := cleanCatIDs[0]
		if req.PrimaryCategoryID != nil && *req.PrimaryCategoryID > 0 {
			for _, cid := range cleanCatIDs {
				if cid == *req.PrimaryCategoryID {
					chosen = cid
					break
				}
			}
		}
		primaryID = sql.NullInt64{Int64: chosen, Valid: true}
	}

	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		var isMerged int
		if err := tx.QueryRowContext(ctx, "SELECT is_merged FROM products WHERE id = ?;", req.ProductID).Scan(&isMerged); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("محصول با شناسه %d یافت نشد", req.ProductID)
			}
			return err
		}
		if isMerged == 1 {
			return fmt.Errorf("امکان تغییر دسته‌بندی محصول ادغام‌شده وجود ندارد")
		}

		if _, err := tx.ExecContext(ctx, "DELETE FROM product_categories WHERE product_id = ?;", req.ProductID); err != nil {
			return fmt.Errorf("خطا در پاک‌سازی دسته‌بندی‌های قبلی محصول: %w", err)
		}

		if len(cleanCatIDs) > 0 {
			stmt, err := tx.PrepareContext(ctx, `
				INSERT INTO product_categories (product_id, category_id, is_primary, source_type, assigned_at)
				VALUES (?, ?, ?, 'manual', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
			`)
			if err != nil {
				return err
			}
			defer stmt.Close()

			for _, cid := range cleanCatIDs {
				isPrimary := 0
				if primaryID.Valid && cid == primaryID.Int64 {
					isPrimary = 1
				}
				if _, execErr := stmt.ExecContext(ctx, req.ProductID, cid, isPrimary); execErr != nil {
					return fmt.Errorf("خطا در ثبت دسته‌بندی #%d برای محصول: %w", cid, execErr)
				}
			}
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE products
			SET category_id = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`, primaryID, req.ProductID); err != nil {
			return fmt.Errorf("خطا در همگام‌سازی دسته اصلی محصول: %w", err)
		}

		return nil
	})
}

// ListCategoriesForProduct تمام دسته‌بندی‌های متصل به یک محصول را (با اولویت دسته اصلی) برمی‌گرداند.
func (r *CategoryRepository) ListCategoriesForProduct(ctx context.Context, productID int64) ([]product.ProductCategoryLink, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			c.id,
			c.name,
			c.slug,
			COALESCE(NULLIF(c.status, ''), CASE WHEN c.is_confirmed = 1 THEN 'confirmed' ELSE 'suggested' END) AS status,
			pc.is_primary,
			pc.confidence,
			pc.source_type
		FROM product_categories pc
		INNER JOIN categories c ON c.id = pc.category_id
		WHERE pc.product_id = ?
		ORDER BY pc.is_primary DESC, c.name ASC;
	`, productID)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن دسته‌بندی‌های محصول: %w", err)
	}
	defer rows.Close()

	links := make([]product.ProductCategoryLink, 0)
	for rows.Next() {
		var (
			link      product.ProductCategoryLink
			isPrimary int
			conf      sql.NullFloat64
		)
		if scanErr := rows.Scan(
			&link.CategoryID,
			&link.CategoryName,
			&link.Slug,
			&link.Status,
			&isPrimary,
			&conf,
			&link.SourceType,
		); scanErr != nil {
			return nil, scanErr
		}
		link.IsPrimary = isPrimary == 1
		if conf.Valid {
			v := conf.Float64
			link.Confidence = &v
		}
		links = append(links, link)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// fallback برای رکوردهایی که ممکن است مستقیماً با products.category_id ثبت شده باشند
	if len(links) == 0 {
		var (
			link product.ProductCategoryLink
		)
		err := r.db.DB().QueryRowContext(ctx, `
			SELECT
				c.id,
				c.name,
				c.slug,
				COALESCE(NULLIF(c.status, ''), CASE WHEN c.is_confirmed = 1 THEN 'confirmed' ELSE 'suggested' END) AS status,
				c.source_type
			FROM products p
			INNER JOIN categories c ON c.id = p.category_id
			WHERE p.id = ?
		`, productID).Scan(&link.CategoryID, &link.CategoryName, &link.Slug, &link.Status, &link.SourceType)
		if err == nil {
			link.IsPrimary = true
			links = append(links, link)
		}
	}

	return links, nil
}

// ConfirmSuggestedCategory دسته‌بندی پیشنهادی AI یک محصول را با تأیید دستی کاربر قطعی می‌کند.
func (r *CategoryRepository) ConfirmSuggestedCategory(ctx context.Context, productID int64) error {
	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		var suggestedID sql.NullInt64
		if err := tx.QueryRowContext(ctx, "SELECT suggested_category_id FROM products WHERE id = ?;", productID).Scan(&suggestedID); err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("محصول موردنظر یافت نشد")
			}
			return err
		}
		if !suggestedID.Valid {
			return fmt.Errorf("پیشنهاد دسته‌بندی فعالی برای این محصول وجود ندارد")
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE products
			SET category_id = suggested_category_id,
			    suggested_category_id = NULL,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`, productID); err != nil {
			return fmt.Errorf("خطا در تأیید دسته‌بندی پیشنهادی: %w", err)
		}

		if _, err := tx.ExecContext(ctx, "UPDATE product_categories SET is_primary = 0 WHERE product_id = ?;", productID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO product_categories (product_id, category_id, is_primary, source_type, assigned_at)
			VALUES (?, ?, 1, 'ai', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
			ON CONFLICT(product_id, category_id) DO UPDATE SET
				is_primary = 1,
				assigned_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		`, productID, suggestedID.Int64); err != nil {
			return err
		}
		return nil
	})
}

// RejectSuggestedCategory دسته‌بندی پیشنهادی AI یک محصول را بدون تغییر دسته‌بندی فعلی رد می‌کند.
func (r *CategoryRepository) RejectSuggestedCategory(ctx context.Context, productID int64) error {
	_, err := r.db.DB().ExecContext(ctx, `
		UPDATE products
		SET suggested_category_id = NULL,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ?
	`, productID)
	if err != nil {
		return fmt.Errorf("خطا در رد دسته‌بندی پیشنهادی: %w", err)
	}
	return nil
}

// reconcilePrimaryCategoriesTx پس از حذف یک یا چند دسته‌بندی، برای محصولاتی که دسته اصلی خود را از دست داده‌اند اما هنوز دسته دومی دارند، یک دسته اصلی جدید ترفیع می‌دهد.
func reconcilePrimaryCategoriesTx(ctx context.Context, tx *sql.Tx) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT p.id, (
			SELECT pc.category_id
			FROM product_categories pc
			WHERE pc.product_id = p.id
			ORDER BY pc.is_primary DESC, pc.assigned_at ASC, pc.category_id ASC
			LIMIT 1
		) AS fallback_cat_id
		FROM products p
		WHERE p.category_id IS NULL
		  AND EXISTS (SELECT 1 FROM product_categories pc2 WHERE pc2.product_id = p.id);
	`)
	if err != nil {
		return fmt.Errorf("خطا در بازتنظیم دسته‌بندی اصلی محصولات چنددسته‌ای: %w", err)
	}
	type pair struct {
		prodID int64
		catID  int64
	}
	updates := make([]pair, 0)
	for rows.Next() {
		var (
			pid   int64
			catID sql.NullInt64
		)
		if scanErr := rows.Scan(&pid, &catID); scanErr != nil {
			_ = rows.Close()
			return scanErr
		}
		if catID.Valid {
			updates = append(updates, pair{prodID: pid, catID: catID.Int64})
		}
	}
	if closeErr := rows.Close(); closeErr != nil {
		return closeErr
	}

	for _, u := range updates {
		if _, err := tx.ExecContext(ctx, "UPDATE product_categories SET is_primary = CASE WHEN category_id = ? THEN 1 ELSE 0 END WHERE product_id = ?;", u.catID, u.prodID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "UPDATE products SET category_id = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now') WHERE id = ?;", u.catID, u.prodID); err != nil {
			return err
		}
	}
	return nil
}

func (r *CategoryRepository) getByID(ctx context.Context, id int64) (product.CategoryWithCount, error) {
	const query = `
		SELECT
			c.id,
			c.name,
			c.slug,
			c.parent_id,
			COALESCE(parent.name, '') AS parent_name,
			c.source_type,
			COALESCE(NULLIF(c.status, ''), CASE WHEN c.is_confirmed = 1 THEN 'confirmed' ELSE 'suggested' END) AS status,
			c.is_confirmed,
			(
				SELECT COUNT(DISTINCT pid) FROM (
					SELECT pc.product_id AS pid
					FROM product_categories pc
					INNER JOIN products p1 ON p1.id = pc.product_id AND p1.is_merged = 0
					WHERE pc.category_id = c.id
					UNION
					SELECT p2.id AS pid
					FROM products p2
					WHERE p2.category_id = c.id AND p2.is_merged = 0
				)
			) AS product_count,
			c.created_at,
			c.updated_at
		FROM categories c
		LEFT JOIN categories parent ON parent.id = c.parent_id
		WHERE c.id = ?;
	`

	var (
		item         product.CategoryWithCount
		parentID     sql.NullInt64
		isConfirmed  int
		createdAtStr string
		updatedAtStr string
	)
	err := r.db.DB().QueryRowContext(ctx, query, id).Scan(
		&item.ID,
		&item.Name,
		&item.Slug,
		&parentID,
		&item.ParentName,
		&item.SourceType,
		&item.Status,
		&isConfirmed,
		&item.ProductCount,
		&createdAtStr,
		&updatedAtStr,
	)
	if err != nil {
		return product.CategoryWithCount{}, err
	}
	if parentID.Valid {
		v := parentID.Int64
		item.ParentID = &v
	}
	item.IsConfirmed = item.Status == "confirmed" || isConfirmed == 1
	item.CreatedAt = parseSQLiteTime(createdAtStr)
	item.UpdatedAt = parseSQLiteTime(updatedAtStr)
	return item, nil
}
