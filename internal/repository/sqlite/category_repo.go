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

// CategoryRepository پیاده‌سازی SQLite برای مدیریت دسته‌بندی‌ها.
type CategoryRepository struct {
	db *Database
}

// NewCategoryRepository نمونه جدید مخزن دسته‌بندی‌ها را می‌سازد.
func NewCategoryRepository(db *Database) *CategoryRepository {
	return &CategoryRepository{db: db}
}

// ListWithCounts تمام دسته‌بندی‌ها را همراه با نام والد و تعداد محصولات فعال آن‌ها برمی‌گرداند.
func (r *CategoryRepository) ListWithCounts(ctx context.Context) ([]product.CategoryWithCount, error) {
	const query = `
		SELECT
			c.id,
			c.name,
			c.slug,
			c.parent_id,
			COALESCE(parent.name, '') AS parent_name,
			c.source_type,
			c.is_confirmed,
			COUNT(CASE WHEN p.id IS NOT NULL AND p.is_merged = 0 THEN 1 END) AS product_count,
			c.created_at,
			c.updated_at
		FROM categories c
		LEFT JOIN categories parent ON parent.id = c.parent_id
		LEFT JOIN products p ON p.category_id = c.id
		GROUP BY c.id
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
		item.IsConfirmed = isConfirmed == 1
		item.CreatedAt = parseSQLiteTime(createdAtStr)
		item.UpdatedAt = parseSQLiteTime(updatedAtStr)
		list = append(list, item)
	}

	return list, rows.Err()
}

// Create یک دسته‌بندی جدید با نام یکتا ایجاد می‌کند.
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

	res, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO categories (name, slug, parent_id, source_type, is_confirmed)
		VALUES (?, ?, ?, 'manual', 1)
	`, name, slug, parentID)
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

// Update نام یا والد یک دسته‌بندی موجود را ویرایش می‌کند.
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
	}

	res, err := r.db.DB().ExecContext(ctx, `
		UPDATE categories
		SET name = ?, slug = ?, parent_id = ?, is_confirmed = 1,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ?
	`, name, slug, parentID, input.ID)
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

// Delete دسته‌بندی را حذف می‌کند (محصولات مرتبط حذف نمی‌شوند و به حالت دسته‌بندی‌نشده می‌روند).
func (r *CategoryRepository) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("شناسه دسته‌بندی نامعتبر است")
	}

	res, err := r.db.DB().ExecContext(ctx, "DELETE FROM categories WHERE id = ?;", id)
	if err != nil {
		return fmt.Errorf("خطا در حذف دسته‌بندی: %w", err)
	}
	affected, _ := res.RowsAffected()
	if affected == 0 {
		return fmt.Errorf("دسته‌بندی با شناسه %d یافت نشد", id)
	}
	return nil
}

// SeedStandardMedical شش دسته‌بندی پایه تجهیزات پزشکی را در صورت نبودن اضافه می‌کند.
func (r *CategoryRepository) SeedStandardMedical(ctx context.Context) (int, error) {
	created := 0
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT OR IGNORE INTO categories (name, slug, source_type, is_confirmed)
			VALUES (?, ?, 'manual', 1)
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

// AssignProductsCategory یک دسته‌بندی تأییدشده (یا nil برای حذف دسته‌بندی) را به محصولات انتخاب‌شده اختصاص می‌دهد.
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

		for _, prodID := range req.ProductIDs {
			res, execErr := stmt.ExecContext(ctx, catID, prodID)
			if execErr != nil {
				return execErr
			}
			aff, _ := res.RowsAffected()
			totalUpdated += aff
		}
		return nil
	})

	return totalUpdated, err
}

// ConfirmSuggestedCategory دسته‌بندی پیشنهادی AI یک محصول را با تأیید دستی کاربر قطعی می‌کند.
func (r *CategoryRepository) ConfirmSuggestedCategory(ctx context.Context, productID int64) error {
	res, err := r.db.DB().ExecContext(ctx, `
		UPDATE products
		SET category_id = suggested_category_id,
		    suggested_category_id = NULL,
		    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ? AND suggested_category_id IS NOT NULL
	`, productID)
	if err != nil {
		return fmt.Errorf("خطا در تأیید دسته‌بندی پیشنهادی: %w", err)
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return fmt.Errorf("پیشنهاد دسته‌بندی فعالی برای این محصول وجود ندارد")
	}
	return nil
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

func (r *CategoryRepository) getByID(ctx context.Context, id int64) (product.CategoryWithCount, error) {
	const query = `
		SELECT
			c.id,
			c.name,
			c.slug,
			c.parent_id,
			COALESCE(parent.name, '') AS parent_name,
			c.source_type,
			c.is_confirmed,
			COUNT(CASE WHEN p.id IS NOT NULL AND p.is_merged = 0 THEN 1 END) AS product_count,
			c.created_at,
			c.updated_at
		FROM categories c
		LEFT JOIN categories parent ON parent.id = c.parent_id
		LEFT JOIN products p ON p.category_id = c.id
		WHERE c.id = ?
		GROUP BY c.id;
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
	item.IsConfirmed = isConfirmed == 1
	item.CreatedAt = parseSQLiteTime(createdAtStr)
	item.UpdatedAt = parseSQLiteTime(updatedAtStr)
	return item, nil
}