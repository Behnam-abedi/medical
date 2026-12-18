package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/engine/brand_analyzer"
	"medmarket-intelligence/internal/utils/textutil"
)

// BrandMasterRepository پیاده‌سازی SQLite برای مدیریت جدول رسمی برندها و همگام‌سازی آن‌ها با محصولات.
type BrandMasterRepository struct {
	db *Database
}

// NewBrandMasterRepository نمونه جدید مخزن مدیریت برندها را می‌سازد.
func NewBrandMasterRepository(db *Database) *BrandMasterRepository {
	return &BrandMasterRepository{db: db}
}

func normalizeBrandStatus(raw string) (string, bool) {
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

func normalizeBrandSourceType(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "import":
		return "import"
	case "ai":
		return "ai"
	default:
		return "manual"
	}
}

func cleanAliases(raw []string) []string {
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, a := range raw {
		t := strings.TrimSpace(a)
		if t == "" {
			continue
		}
		key := strings.ToLower(textutil.NormalizePersian(t))
		if key == "" {
			continue
		}
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, t)
	}
	return out
}

func decodeAliasesJSON(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var arr []string
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return []string{}
	}
	return cleanAliases(arr)
}

func encodeAliasesJSON(aliases []string) string {
	cleaned := cleanAliases(aliases)
	b, err := json.Marshal(cleaned)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// ListWithCounts تمام برندهای جدول رسمی brands را همراه با تعداد محصولات فعال متصل برمی‌گرداند.
func (r *BrandMasterRepository) ListWithCounts(ctx context.Context) ([]product.BrandRecord, error) {
	const query = `
		SELECT
			b.id,
			b.name,
			b.name_fa,
			b.slug,
			b.aliases_json,
			b.source_type,
			b.status,
			(
				SELECT COUNT(DISTINCT p.id)
				FROM products p
				WHERE p.is_merged = 0
				  AND (
					p.brand_id = b.id
					OR (p.brand_id IS NULL AND LOWER(TRIM(p.brand)) = LOWER(TRIM(b.name)))
				  )
			) AS product_count,
			b.created_at,
			b.updated_at
		FROM brands b
		ORDER BY product_count DESC, b.name COLLATE NOCASE ASC;
	`
	rows, err := r.db.DB().QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("خطا در دریافت لیست برندها: %w", err)
	}
	defer rows.Close()

	return scanBrandRecords(rows)
}

// ListConfirmed تنها برندهای تأییدشده (status = 'confirmed') را برای تزریق به AI و تشخیص برند برمی‌گرداند.
func (r *BrandMasterRepository) ListConfirmed(ctx context.Context) ([]product.BrandRecord, error) {
	const query = `
		SELECT
			b.id,
			b.name,
			b.name_fa,
			b.slug,
			b.aliases_json,
			b.source_type,
			b.status,
			(
				SELECT COUNT(DISTINCT p.id)
				FROM products p
				WHERE p.is_merged = 0
				  AND (
					p.brand_id = b.id
					OR (p.brand_id IS NULL AND LOWER(TRIM(p.brand)) = LOWER(TRIM(b.name)))
				  )
			) AS product_count,
			b.created_at,
			b.updated_at
		FROM brands b
		WHERE b.status = 'confirmed'
		ORDER BY b.name COLLATE NOCASE ASC;
	`
	rows, err := r.db.DB().QueryContext(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("خطا در دریافت لیست برندهای تأییدشده: %w", err)
	}
	defer rows.Close()

	return scanBrandRecords(rows)
}

func scanBrandRecords(rows *sql.Rows) ([]product.BrandRecord, error) {
	out := make([]product.BrandRecord, 0)
	for rows.Next() {
		var (
			item         product.BrandRecord
			aliasesJSON  string
			createdAtStr string
			updatedAtStr string
		)
		if err := rows.Scan(
			&item.ID,
			&item.Name,
			&item.NameFA,
			&item.Slug,
			&aliasesJSON,
			&item.SourceType,
			&item.Status,
			&item.ProductCount,
			&createdAtStr,
			&updatedAtStr,
		); err != nil {
			return nil, fmt.Errorf("خطا در خواندن رکورد برند: %w", err)
		}
		item.Aliases = decodeAliasesJSON(aliasesJSON)
		item.CreatedAt = parseSQLiteTime(createdAtStr)
		item.UpdatedAt = parseSQLiteTime(updatedAtStr)
		out = append(out, item)
	}
	return out, rows.Err()
}

// Create یک برند جدید با نام و slug یکتا در جدول brands ایجاد می‌کند.
func (r *BrandMasterRepository) Create(ctx context.Context, input product.CreateBrandInput) (product.BrandRecord, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return product.BrandRecord{}, fmt.Errorf("نام برند نمی‌تواند خالی باشد")
	}

	slug := textutil.MakeSlug(name)
	if slug == "" {
		return product.BrandRecord{}, fmt.Errorf("نام برند %q برای ساخت شناسه یکتا نامعتبر است", name)
	}

	status, ok := normalizeBrandStatus(input.Status)
	if !ok {
		if strings.TrimSpace(input.Status) != "" {
			return product.BrandRecord{}, fmt.Errorf("وضعیت برند %q نامعتبر است", input.Status)
		}
		status = "confirmed"
	}
	sourceType := normalizeBrandSourceType(input.SourceType)
	aliasesJSON := encodeAliasesJSON(input.Aliases)

	res, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO brands (name, name_fa, slug, aliases_json, source_type, status)
		VALUES (?, ?, ?, ?, ?, ?)
	`, name, strings.TrimSpace(input.NameFA), slug, aliasesJSON, sourceType, status)
	if err != nil {
		if strings.Contains(strings.ToLower(err.Error()), "unique") {
			return product.BrandRecord{}, fmt.Errorf("برندی با نام مشابه %q از قبل وجود دارد", name)
		}
		return product.BrandRecord{}, fmt.Errorf("خطا در ایجاد برند: %w", err)
	}

	newID, err := res.LastInsertId()
	if err != nil {
		return product.BrandRecord{}, err
	}
	return r.getByID(ctx, newID)
}

// Update مشخصات، نام فارسی، نام‌های جایگزین یا وضعیت یک برند را ویرایش کرده و نام برند را روی محصولات متصل همگام می‌کند.
func (r *BrandMasterRepository) Update(ctx context.Context, input product.UpdateBrandInput) (product.BrandRecord, error) {
	if input.ID <= 0 {
		return product.BrandRecord{}, fmt.Errorf("شناسه برند نامعتبر است")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		return product.BrandRecord{}, fmt.Errorf("نام برند نمی‌تواند خالی باشد")
	}

	slug := textutil.MakeSlug(name)
	if slug == "" {
		return product.BrandRecord{}, fmt.Errorf("نام برند %q نامعتبر است", name)
	}

	status, ok := normalizeBrandStatus(input.Status)
	if !ok {
		if strings.TrimSpace(input.Status) != "" {
			return product.BrandRecord{}, fmt.Errorf("وضعیت برند %q نامعتبر است", input.Status)
		}
		status = "confirmed"
	}
	aliasesJSON := encodeAliasesJSON(input.Aliases)

	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		res, execErr := tx.ExecContext(ctx, `
			UPDATE brands
			SET name = ?, name_fa = ?, slug = ?, aliases_json = ?, status = ?,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`, name, strings.TrimSpace(input.NameFA), slug, aliasesJSON, status, input.ID)
		if execErr != nil {
			if strings.Contains(strings.ToLower(execErr.Error()), "unique") {
				return fmt.Errorf("برند دیگری با نام مشابه %q وجود دارد", name)
			}
			return fmt.Errorf("خطا در ویرایش برند: %w", execErr)
		}
		aff, _ := res.RowsAffected()
		if aff == 0 {
			return fmt.Errorf("برند موردنظر یافت نشد")
		}

		// همگام‌سازی نام متنی products.brand برای محصولاتی که به این brand_id متصل هستند
		if _, syncErr := tx.ExecContext(ctx, `
			UPDATE products
			SET brand = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE brand_id = ?
		`, name, input.ID); syncErr != nil {
			return fmt.Errorf("خطا در همگام‌سازی نام برند روی محصولات متصل: %w", syncErr)
		}
		return nil
	})
	if err != nil {
		return product.BrandRecord{}, err
	}

	return r.getByID(ctx, input.ID)
}

// Delete یک برند را حذف کرده و اتصال آن را از محصولات جدا می‌کند (محصولات حذف نمی‌شوند).
func (r *BrandMasterRepository) Delete(ctx context.Context, id int64) error {
	if id <= 0 {
		return fmt.Errorf("شناسه برند نامعتبر است")
	}
	res, err := r.DeleteBatch(ctx, []int64{id})
	if err != nil {
		return err
	}
	if res.DeletedCount == 0 {
		return fmt.Errorf("برند با شناسه %d یافت نشد", id)
	}
	return nil
}

// DeleteBatch چندین برند را به‌صورت گروهی و اتمیک حذف کرده و ارجاع brand_id محصولات مرتبط را پاک می‌کند.
func (r *BrandMasterRepository) DeleteBatch(ctx context.Context, ids []int64) (product.BulkDeleteBrandsResult, error) {
	cleanIDs := dedupPositiveInt64s(ids)
	if len(cleanIDs) == 0 {
		return product.BulkDeleteBrandsResult{}, fmt.Errorf("هیچ برندی برای حذف انتخاب نشده است")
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

			// پاک‌سازی اتصال برند روی محصولات بدون حذف خود محصولات
			if _, updErr := tx.ExecContext(ctx, fmt.Sprintf(`
				UPDATE products
				SET brand_id = NULL, brand = '',
				    updated_at = strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ', 'now')
				WHERE brand_id IN (%s);
			`, placeholders), args...); updErr != nil {
				return fmt.Errorf("خطا در آزادسازی برند محصولات مرتبط: %w", updErr)
			}

			res, delErr := tx.ExecContext(ctx, fmt.Sprintf("DELETE FROM brands WHERE id IN (%s);", placeholders), args...)
			if delErr != nil {
				return fmt.Errorf("خطا در حذف گروهی برندها: %w", delErr)
			}
			aff, _ := res.RowsAffected()
			deletedTotal += aff
		}
		return nil
	})
	if err != nil {
		return product.BulkDeleteBrandsResult{}, err
	}

	return product.BulkDeleteBrandsResult{
		RequestedCount: len(cleanIDs),
		DeletedCount:   deletedTotal,
		Message:        fmt.Sprintf("%d برند با موفقیت حذف شد (محصولات مرتبط حفظ شدند).", deletedTotal),
	}, nil
}

// UpdateStatusBatch وضعیت گروهی برندها را به تأییدشده، پیشنهادی یا غیرفعال تغییر می‌دهد.
func (r *BrandMasterRepository) UpdateStatusBatch(ctx context.Context, req product.BulkUpdateBrandStatusRequest) (int64, error) {
	cleanIDs := dedupPositiveInt64s(req.BrandIDs)
	if len(cleanIDs) == 0 {
		return 0, fmt.Errorf("هیچ برندی انتخاب نشده است")
	}
	status, ok := normalizeBrandStatus(req.Status)
	if !ok {
		return 0, fmt.Errorf("وضعیت برند %q نامعتبر است", req.Status)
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
			args := make([]any, 0, len(idArgs)+1)
			args = append(args, status)
			args = append(args, idArgs...)
			res, execErr := tx.ExecContext(ctx, fmt.Sprintf(`
				UPDATE brands
				SET status = ?, updated_at = strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ', 'now')
				WHERE id IN (%s);
			`, placeholders), args...)
			if execErr != nil {
				return fmt.Errorf("خطا در تغییر گروهی وضعیت برندها: %w", execErr)
			}
			aff, _ := res.RowsAffected()
			updatedTotal += aff
		}
		return nil
	})
	return updatedTotal, err
}

// AssignProductsBrand یک برند رسمی (یا nil برای حذف برند) را به محصولات انتخاب‌شده متصل کرده و products.brand را همگام نگه می‌دارد.
func (r *BrandMasterRepository) AssignProductsBrand(ctx context.Context, req product.AssignBrandRequest) (int64, error) {
	cleanProdIDs := dedupPositiveInt64s(req.ProductIDs)
	if len(cleanProdIDs) == 0 {
		return 0, fmt.Errorf("هیچ محصولی انتخاب نشده است")
	}

	var (
		brandID   sql.NullInt64
		brandName string
	)
	if req.BrandID != nil && *req.BrandID > 0 {
		if err := r.db.DB().QueryRowContext(ctx, "SELECT name FROM brands WHERE id = ?;", *req.BrandID).Scan(&brandName); err != nil {
			if err == sql.ErrNoRows {
				return 0, fmt.Errorf("برند با شناسه %d یافت نشد", *req.BrandID)
			}
			return 0, err
		}
		brandID = sql.NullInt64{Int64: *req.BrandID, Valid: true}
	}

	var updatedTotal int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			UPDATE products
			SET brand_id = ?, brand = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ? AND is_merged = 0
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, pid := range cleanProdIDs {
			res, execErr := stmt.ExecContext(ctx, brandID, brandName, pid)
			if execErr != nil {
				return execErr
			}
			aff, _ := res.RowsAffected()
			updatedTotal += aff
		}
		return nil
	})
	return updatedTotal, err
}

func (r *BrandMasterRepository) getByID(ctx context.Context, id int64) (product.BrandRecord, error) {
	const query = `
		SELECT
			b.id,
			b.name,
			b.name_fa,
			b.slug,
			b.aliases_json,
			b.source_type,
			b.status,
			(
				SELECT COUNT(DISTINCT p.id)
				FROM products p
				WHERE p.is_merged = 0
				  AND (
					p.brand_id = b.id
					OR (p.brand_id IS NULL AND LOWER(TRIM(p.brand)) = LOWER(TRIM(b.name)))
				  )
			) AS product_count,
			b.created_at,
			b.updated_at
		FROM brands b
		WHERE b.id = ?;
	`
	var (
		item         product.BrandRecord
		aliasesJSON  string
		createdAtStr string
		updatedAtStr string
	)
	err := r.db.DB().QueryRowContext(ctx, query, id).Scan(
		&item.ID,
		&item.Name,
		&item.NameFA,
		&item.Slug,
		&aliasesJSON,
		&item.SourceType,
		&item.Status,
		&item.ProductCount,
		&createdAtStr,
		&updatedAtStr,
	)
	if err != nil {
		return product.BrandRecord{}, err
	}
	item.Aliases = decodeAliasesJSON(aliasesJSON)
	item.CreatedAt = parseSQLiteTime(createdAtStr)
	item.UpdatedAt = parseSQLiteTime(updatedAtStr)
	return item, nil
}

func isNoBrandPlaceholder(raw string) bool {
	s := strings.ToLower(strings.TrimSpace(textutil.NormalizePersian(raw)))
	switch s {
	case "", "-", "—", "ندارد", "بدون برند", "بی برند", "متفرقه", "نامشخص", "عمومی",
		"generic", "no brand", "nobrand", "unbranded", "unknown", "none", "null", "n/a":
		return true
	default:
		return false
	}
}

// GetBrandScanStats آمار دقیق محصولات دارای برند، بررسی‌شده بدون برند و بررسی‌نشده را همراه با همگام‌سازی اولیه برمی‌گرداند.
func (r *BrandMasterRepository) GetBrandScanStats(ctx context.Context) (product.BrandScanStats, error) {
	// اگر محصولی از قبل در products.brand مقدار دارد ولی در جدول رسمی brands ثبت/متصل نشده، یکپارچه شود
	_ = r.syncOrphanProductBrands(ctx)

	var stats product.BrandScanStats
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN TRIM(COALESCE(brand, '')) <> '' OR brand_id IS NOT NULL THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN TRIM(COALESCE(brand, '')) = '' AND brand_id IS NULL AND COALESCE(ai_brand_status, 'unreviewed') = 'reviewed_no_brand' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN TRIM(COALESCE(brand, '')) = '' AND brand_id IS NULL AND COALESCE(ai_brand_status, 'unreviewed') <> 'reviewed_no_brand' THEN 1 ELSE 0 END), 0)
		FROM products
		WHERE is_merged = 0;
	`).Scan(
		&stats.TotalActive,
		&stats.WithBrand,
		&stats.ReviewedNoBrand,
		&stats.UnreviewedNoBrand,
	)
	if err != nil {
		return stats, fmt.Errorf("خطا در محاسبه آمار بررسی برند محصولات: %w", err)
	}
	_ = r.db.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM brands WHERE status <> 'inactive';`).Scan(&stats.TotalBrandsTable)
	return stats, nil
}

// ListProductsForBrandScan صف محصولات آماده استخراج هوشمند برند توسط AI را واکشی می‌کند.
func (r *BrandMasterRepository) ListProductsForBrandScan(
	ctx context.Context,
	offset int,
	limit int,
	includeReviewed bool,
) ([]product.ProductBrief, product.BrandScanStats, error) {
	stats, err := r.GetBrandScanStats(ctx)
	if err != nil {
		return nil, stats, err
	}
	if offset < 0 {
		offset = 0
	}
	if limit <= 0 || limit > 100000 {
		limit = 100000
	}

	var rows *sql.Rows
	if includeReviewed {
		rows, err = r.db.DB().QueryContext(ctx, `
			SELECT
				p.id,
				p.name,
				p.brand,
				p.category_id,
				COALESCE(c.name, '') AS category_name
			FROM products p
			LEFT JOIN categories c ON c.id = p.category_id
			WHERE p.is_merged = 0
			ORDER BY p.id ASC
			LIMIT ? OFFSET ?;
		`, limit, offset)
	} else {
		rows, err = r.db.DB().QueryContext(ctx, `
			SELECT
				p.id,
				p.name,
				p.brand,
				p.category_id,
				COALESCE(c.name, '') AS category_name
			FROM products p
			LEFT JOIN categories c ON c.id = p.category_id
			WHERE p.is_merged = 0
			  AND TRIM(COALESCE(p.brand, '')) = ''
			  AND p.brand_id IS NULL
			  AND COALESCE(p.ai_brand_status, 'unreviewed') <> 'reviewed_no_brand'
			ORDER BY p.id ASC
			LIMIT ? OFFSET ?;
		`, limit, offset)
	}
	if err != nil {
		return nil, stats, fmt.Errorf("خطا در خواندن لیست محصولات برای شناسایی برند: %w", err)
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
			return nil, stats, scanErr
		}
		if catID.Valid {
			v := catID.Int64
			b.CategoryID = &v
		}
		items = append(items, b)
	}
	return items, stats, rows.Err()
}

// ApplyBrandScanAssignments نتایج تشخیص برند AI را یکپارچه کرده، برندهای یکسان را در جدول brands تجمیع و به محصولات متصل می‌کند.
func (r *BrandMasterRepository) ApplyBrandScanAssignments(
	ctx context.Context,
	assignments []product.ProductBrandAssignment,
	sourceType string,
) (int64, int64, int, error) {
	if len(assignments) == 0 {
		return 0, 0, 0, nil
	}
	src := normalizeBrandSourceType(sourceType)

	existing, err := r.ListWithCounts(ctx)
	if err != nil {
		return 0, 0, 0, err
	}

	byID := make(map[int64]*product.BrandRecord, len(existing))
	keyToID := make(map[string]int64, len(existing)*4)
	registerBrandKeys := func(rec *product.BrandRecord) {
		byID[rec.ID] = rec
		addKey := func(s string) {
			norm := strings.ToLower(strings.TrimSpace(textutil.NormalizePersian(s)))
			if norm != "" {
				keyToID[norm] = rec.ID
			}
			slug := textutil.MakeSlug(s)
			if slug != "" {
				keyToID["slug:"+slug] = rec.ID
			}
		}
		addKey(rec.Name)
		addKey(rec.NameFA)
		if canon := brand_analyzer.CanonicalizeBrand(rec.Name); canon != "" {
			addKey(canon)
			if fa := brand_analyzer.LookupPersianName(canon); fa != "" {
				addKey(fa)
			}
		}
		for _, al := range rec.Aliases {
			addKey(al)
		}
	}
	for i := range existing {
		recCopy := existing[i]
		registerBrandKeys(&recCopy)
	}

	findMatchingBrand := func(rawName string, rawFA string) *product.BrandRecord {
		candidates := []string{rawName, rawFA}
		if canon := brand_analyzer.CanonicalizeBrand(rawName); canon != "" && canon != rawName {
			candidates = append(candidates, canon)
			if fa := brand_analyzer.LookupPersianName(canon); fa != "" {
				candidates = append(candidates, fa)
			}
		}
		if canonFA := brand_analyzer.CanonicalizeBrand(rawFA); canonFA != "" && canonFA != rawFA {
			candidates = append(candidates, canonFA)
		}
		for _, c := range candidates {
			norm := strings.ToLower(strings.TrimSpace(textutil.NormalizePersian(c)))
			if norm != "" {
				if id, ok := keyToID[norm]; ok {
					return byID[id]
				}
			}
			if slug := textutil.MakeSlug(c); slug != "" {
				if id, ok := keyToID["slug:"+slug]; ok {
					return byID[id]
				}
			}
		}
		return nil
	}

	var (
		assignedCount int64
		noBrandCount  int64
		createdBrands int
	)

	err = r.db.WithTx(ctx, func(tx *sql.Tx) error {
		updateNoBrandStmt, err := tx.PrepareContext(ctx, `
			UPDATE products
			SET ai_brand_status = 'reviewed_no_brand',
			    ai_brand_reviewed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ? AND is_merged = 0 AND TRIM(COALESCE(brand, '')) = '' AND brand_id IS NULL;
		`)
		if err != nil {
			return err
		}
		defer updateNoBrandStmt.Close()

		updateWithBrandStmt, err := tx.PrepareContext(ctx, `
			UPDATE products
			SET brand_id = ?,
			    brand = ?,
			    ai_brand_status = 'has_brand',
			    ai_brand_reviewed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ? AND is_merged = 0;
		`)
		if err != nil {
			return err
		}
		defer updateWithBrandStmt.Close()

		insertBrandStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO brands (name, name_fa, slug, aliases_json, source_type, status)
			VALUES (?, ?, ?, ?, ?, 'confirmed');
		`)
		if err != nil {
			return err
		}
		defer insertBrandStmt.Close()

		enrichBrandStmt, err := tx.PrepareContext(ctx, `
			UPDATE brands
			SET name_fa = ?, aliases_json = ?, status = 'confirmed',
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?;
		`)
		if err != nil {
			return err
		}
		defer enrichBrandStmt.Close()

		seenProd := make(map[int64]struct{}, len(assignments))
		for _, a := range assignments {
			if a.ProductID <= 0 {
				continue
			}
			if _, dup := seenProd[a.ProductID]; dup {
				continue
			}
			seenProd[a.ProductID] = struct{}{}

			rawName := strings.Join(strings.Fields(strings.TrimSpace(a.BrandName)), " ")
			rawFA := strings.Join(strings.Fields(strings.TrimSpace(a.BrandFA)), " ")
			if isNoBrandPlaceholder(rawName) {
				rawName = ""
			}
			if isNoBrandPlaceholder(rawFA) {
				rawFA = ""
			}
			if rawName == "" && rawFA != "" {
				rawName = rawFA
			}

			if rawName == "" {
				res, execErr := updateNoBrandStmt.ExecContext(ctx, a.ProductID)
				if execErr != nil {
					return execErr
				}
				if aff, _ := res.RowsAffected(); aff > 0 {
					noBrandCount += aff
				}
				continue
			}

			matched := findMatchingBrand(rawName, rawFA)
			if matched != nil {
				needEnrich := matched.Status == "suggested"
				nextFA := matched.NameFA
				if nextFA == "" && rawFA != "" {
					nextFA = rawFA
					needEnrich = true
				}
				mergedAliases := append([]string{}, matched.Aliases...)
				for _, cand := range append([]string{rawName, rawFA}, a.Aliases...) {
					cTrim := strings.TrimSpace(cand)
					if cTrim == "" || isNoBrandPlaceholder(cTrim) {
						continue
					}
					if !strings.EqualFold(cTrim, matched.Name) && !strings.EqualFold(cTrim, nextFA) {
						mergedAliases = append(mergedAliases, cTrim)
					}
				}
				cleanedAliases := cleanAliases(mergedAliases)
				if len(cleanedAliases) != len(matched.Aliases) {
					needEnrich = true
				}
				if needEnrich {
					if _, eErr := enrichBrandStmt.ExecContext(ctx, nextFA, encodeAliasesJSON(cleanedAliases), matched.ID); eErr == nil {
						matched.NameFA = nextFA
						matched.Aliases = cleanedAliases
						matched.Status = "confirmed"
						registerBrandKeys(matched)
					}
				}
			} else {
				canonName := brand_analyzer.CanonicalizeBrand(rawName)
				if canonName == "" {
					canonName = rawName
				}
				nameFA := rawFA
				if nameFA == "" {
					nameFA = brand_analyzer.LookupPersianName(canonName)
				}
				slug := textutil.MakeSlug(canonName)
				if slug == "" {
					slug = fmt.Sprintf("brand-%d", a.ProductID)
				}
				aliasSeed := append([]string{}, a.Aliases...)
				if !strings.EqualFold(rawName, canonName) {
					aliasSeed = append(aliasSeed, rawName)
				}
				aliasesJSON := encodeAliasesJSON(aliasSeed)

				insRes, insErr := insertBrandStmt.ExecContext(ctx, canonName, nameFA, slug, aliasesJSON, src)
				if insErr != nil {
					// در صورت برخورد احتمالی slug، رکورد موجود را بازیابی می‌کنیم
					var existID int64
					var existName, existFA, existAliases string
					if qErr := tx.QueryRowContext(ctx, `SELECT id, name, name_fa, aliases_json FROM brands WHERE slug = ? LIMIT 1;`, slug).Scan(&existID, &existName, &existFA, &existAliases); qErr == nil && existID > 0 {
						rec := &product.BrandRecord{
							ID:      existID,
							Name:    existName,
							NameFA:  existFA,
							Slug:    slug,
							Aliases: decodeAliasesJSON(existAliases),
							Status:  "confirmed",
						}
						registerBrandKeys(rec)
						matched = rec
					} else {
						return fmt.Errorf("خطا در ثبت برند %q: %w", canonName, insErr)
					}
				} else {
					newID, _ := insRes.LastInsertId()
					rec := &product.BrandRecord{
						ID:         newID,
						Name:       canonName,
						NameFA:     nameFA,
						Slug:       slug,
						Aliases:    cleanAliases(aliasSeed),
						SourceType: src,
						Status:     "confirmed",
					}
					registerBrandKeys(rec)
					matched = rec
					createdBrands++
				}
			}

			res, execErr := updateWithBrandStmt.ExecContext(ctx, matched.ID, matched.Name, a.ProductID)
			if execErr != nil {
				return execErr
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				assignedCount += aff
			}
		}
		return nil
	})
	return assignedCount, noBrandCount, createdBrands, err
}

// syncOrphanProductBrands محصولاتی که فیلد متنی brand دارند ولی هنوز در جدول brands ثبت یا به brand_id وصل نشده‌اند را یکپارچه می‌کند.
func (r *BrandMasterRepository) syncOrphanProductBrands(ctx context.Context) error {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT id, TRIM(brand)
		FROM products
		WHERE is_merged = 0 AND brand_id IS NULL AND TRIM(COALESCE(brand, '')) <> '';
	`)
	if err != nil {
		return err
	}
	var pending []product.ProductBrandAssignment
	for rows.Next() {
		var pid int64
		var bName string
		if rows.Scan(&pid, &bName) == nil && !isNoBrandPlaceholder(bName) {
			pending = append(pending, product.ProductBrandAssignment{
				ProductID: pid,
				BrandName: bName,
			})
		}
	}
	_ = rows.Close()
	if len(pending) == 0 {
		return nil
	}
	_, _, _, err = r.ApplyBrandScanAssignments(ctx, pending, "import")
	return err
}
