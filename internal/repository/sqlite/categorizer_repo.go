package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"

	"medmarket-intelligence/internal/domain/product"
)

// CategorizerStateRepository پیاده‌سازی SQLite برای وضعیت بررسی AI، صف بررسی دستی و تاریخچه/Undo دسته‌بندی و برند.
type CategorizerStateRepository struct {
	db *Database
}

// NewCategorizerStateRepository نمونه جدید مخزن وضعیت دسته‌بندی و برند هوشمند را می‌سازد.
func NewCategorizerStateRepository(db *Database) *CategorizerStateRepository {
	return &CategorizerStateRepository{db: db}
}

func (r *CategorizerStateRepository) GetReviewStats(ctx context.Context) (product.CatBrandReviewStats, error) {
	var st product.CatBrandReviewStats
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT
			COUNT(*),
			COALESCE(SUM(CASE WHEN COALESCE(ai_cat_brand_status, 'unreviewed') = 'unreviewed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ai_cat_brand_status = 'reviewed' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN ai_cat_brand_status = 'needs_manual_review' THEN 1 ELSE 0 END), 0)
		FROM products
		WHERE is_merged = 0;
	`).Scan(&st.TotalActive, &st.UnreviewedCount, &st.ReviewedCount, &st.NeedsManualReviewCount)
	if err != nil {
		return st, fmt.Errorf("خطا در خواندن آمار وضعیت بررسی دسته و برند: %w", err)
	}
	_ = r.db.DB().QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM ai_cat_brand_proposals ap
		INNER JOIN products p ON p.id = ap.product_id AND p.is_merged = 0
		WHERE ap.status = 'pending';
	`).Scan(&st.PendingProposalsCount)
	return st, nil
}

func (r *CategorizerStateRepository) ListProductsForCategorizer(
	ctx context.Context,
	q product.CategorizerBatchQuery,
) ([]product.ProductBrief, int64, error) {
	offset := q.Offset
	if offset < 0 {
		offset = 0
	}
	limit := q.Limit
	if limit <= 0 {
		limit = 500
	}
	if limit > 100000 {
		limit = 100000
	}

	whereParts := []string{"p.is_merged = 0"}
	if q.UncategorizedOnly {
		whereParts = append(whereParts, "p.category_id IS NULL AND NOT EXISTS (SELECT 1 FROM product_categories pc WHERE pc.product_id = p.id)")
	}
	if !q.IncludeReviewed {
		whereParts = append(whereParts, "COALESCE(p.ai_cat_brand_status, 'unreviewed') = 'unreviewed'")
	}
	whereSQL := strings.Join(whereParts, " AND ")

	var total int64
	if err := r.db.DB().QueryRowContext(ctx, "SELECT COUNT(*) FROM products p WHERE "+whereSQL+";").Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("خطا در شمارش محصولات آماده دسته‌بندی: %w", err)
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
		return nil, 0, fmt.Errorf("خطا در خواندن بسته محصولات برای دسته‌بندی هوشمند: %w", err)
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
	return items, total, rows.Err()
}

func (r *CategorizerStateRepository) UpdateProductReviewStatus(
	ctx context.Context,
	productID int64,
	status string,
	confidence *float64,
	note string,
) error {
	if productID <= 0 {
		return nil
	}
	cleanStatus := strings.TrimSpace(status)
	switch cleanStatus {
	case "unreviewed", "reviewed", "needs_manual_review":
	default:
		cleanStatus = "reviewed"
	}
	var conf sql.NullFloat64
	if confidence != nil {
		conf = sql.NullFloat64{Float64: *confidence, Valid: true}
	}
	_, err := r.db.DB().ExecContext(ctx, `
		UPDATE products
		SET ai_cat_brand_status = ?,
		    ai_cat_brand_confidence = ?,
		    ai_cat_brand_note = ?,
		    ai_cat_brand_reviewed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now'),
		    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ? AND is_merged = 0;
	`, cleanStatus, conf, strings.TrimSpace(note), productID)
	return err
}

func (r *CategorizerStateRepository) SavePendingProposals(
	ctx context.Context,
	proposals []product.AICatBrandProposal,
) (int, error) {
	if len(proposals) == 0 {
		return 0, nil
	}

	saved := 0
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		delOldStmt, err := tx.PrepareContext(ctx, `DELETE FROM ai_cat_brand_proposals WHERE product_id = ? AND status = 'pending';`)
		if err != nil {
			return err
		}
		defer delOldStmt.Close()

		insStmt, err := tx.PrepareContext(ctx, `
			INSERT INTO ai_cat_brand_proposals (
				product_id, primary_category, secondary_categories_json, brand_name,
				category_confidence, brand_confidence, reason, mode, status
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'pending')
		`)
		if err != nil {
			return err
		}
		defer insStmt.Close()

		for _, p := range proposals {
			if p.ProductID <= 0 {
				continue
			}
			if _, delErr := delOldStmt.ExecContext(ctx, p.ProductID); delErr != nil {
				return delErr
			}
			secJSON := encodeStringSliceJSON(p.SecondaryCategories)
			var catConf, brandConf sql.NullFloat64
			if p.CategoryConfidence != nil {
				catConf = sql.NullFloat64{Float64: *p.CategoryConfidence, Valid: true}
			}
			if p.BrandConfidence != nil {
				brandConf = sql.NullFloat64{Float64: *p.BrandConfidence, Valid: true}
			}
			mode := p.Mode
			if mode != "api" {
				mode = "manual"
			}
			if _, insErr := insStmt.ExecContext(
				ctx,
				p.ProductID,
				strings.TrimSpace(p.PrimaryCategory),
				secJSON,
				strings.TrimSpace(p.BrandName),
				catConf,
				brandConf,
				strings.TrimSpace(p.Reason),
				mode,
			); insErr != nil {
				return insErr
			}
			saved++
		}
		return nil
	})
	return saved, err
}

func (r *CategorizerStateRepository) ListPendingProposals(ctx context.Context, limit int) ([]product.AICatBrandProposal, error) {
	if limit <= 0 || limit > 1000 {
		limit = 200
	}
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			ap.id,
			ap.product_id,
			p.name,
			COALESCE(c.name, ''),
			p.brand,
			ap.primary_category,
			ap.secondary_categories_json,
			ap.brand_name,
			ap.category_confidence,
			ap.brand_confidence,
			ap.reason,
			ap.mode,
			ap.status,
			ap.created_at
		FROM ai_cat_brand_proposals ap
		INNER JOIN products p ON p.id = ap.product_id AND p.is_merged = 0
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE ap.status = 'pending'
		ORDER BY ap.id DESC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن صف بررسی دستی دسته و برند: %w", err)
	}
	defer rows.Close()
	return scanProposalRows(rows)
}

func (r *CategorizerStateRepository) GetPendingProposalsByIDs(ctx context.Context, ids []int64) ([]product.AICatBrandProposal, error) {
	cleanIDs := dedupPositiveInt64s(ids)
	if len(cleanIDs) == 0 {
		return []product.AICatBrandProposal{}, nil
	}
	placeholders, args := buildInClause(cleanIDs)
	rows, err := r.db.DB().QueryContext(ctx, fmt.Sprintf(`
		SELECT
			ap.id,
			ap.product_id,
			p.name,
			COALESCE(c.name, ''),
			p.brand,
			ap.primary_category,
			ap.secondary_categories_json,
			ap.brand_name,
			ap.category_confidence,
			ap.brand_confidence,
			ap.reason,
			ap.mode,
			ap.status,
			ap.created_at
		FROM ai_cat_brand_proposals ap
		INNER JOIN products p ON p.id = ap.product_id AND p.is_merged = 0
		LEFT JOIN categories c ON c.id = p.category_id
		WHERE ap.status = 'pending' AND ap.id IN (%s)
		ORDER BY ap.id ASC;
	`, placeholders), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanProposalRows(rows)
}

func scanProposalRows(rows *sql.Rows) ([]product.AICatBrandProposal, error) {
	out := make([]product.AICatBrandProposal, 0)
	for rows.Next() {
		var (
			item              product.AICatBrandProposal
			secJSON           string
			catConf, brConf   sql.NullFloat64
		)
		if err := rows.Scan(
			&item.ID,
			&item.ProductID,
			&item.ProductName,
			&item.CurrentCategory,
			&item.CurrentBrand,
			&item.PrimaryCategory,
			&secJSON,
			&item.BrandName,
			&catConf,
			&brConf,
			&item.Reason,
			&item.Mode,
			&item.Status,
			&item.CreatedAt,
		); err != nil {
			return nil, err
		}
		item.SecondaryCategories = decodeStringSliceJSON(secJSON)
		if catConf.Valid {
			v := catConf.Float64
			item.CategoryConfidence = &v
		}
		if brConf.Valid {
			v := brConf.Float64
			item.BrandConfidence = &v
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

func (r *CategorizerStateRepository) MarkProposalsStatus(ctx context.Context, ids []int64, status string) (int64, error) {
	cleanIDs := dedupPositiveInt64s(ids)
	if len(cleanIDs) == 0 {
		return 0, nil
	}
	if status != "approved" && status != "rejected" {
		return 0, fmt.Errorf("وضعیت پیشنهاد %q نامعتبر است", status)
	}
	placeholders, idArgs := buildInClause(cleanIDs)
	args := make([]any, 0, len(idArgs)+1)
	args = append(args, status)
	args = append(args, idArgs...)
	res, err := r.db.DB().ExecContext(ctx, fmt.Sprintf(`
		UPDATE ai_cat_brand_proposals
		SET status = ?, reviewed_at = strftime('%%Y-%%m-%%dT%%H:%%M:%%fZ', 'now')
		WHERE id IN (%s) AND status = 'pending';
	`, placeholders), args...)
	if err != nil {
		return 0, err
	}
	aff, _ := res.RowsAffected()
	return aff, nil
}

func (r *CategorizerStateRepository) RecordChange(ctx context.Context, rec product.CategorizationChangeRecord) (int64, error) {
	beforeJSON, _ := json.Marshal(rec.BeforeCategories)
	afterJSON, _ := json.Marshal(rec.AfterCategories)
	if len(rec.BeforeCategories) == 0 {
		beforeJSON = []byte("[]")
	}
	if len(rec.AfterCategories) == 0 {
		afterJSON = []byte("[]")
	}
	source := rec.Source
	switch source {
	case "ai_auto", "ai_manual", "user":
	default:
		source = "ai_manual"
	}

	var beforeBID, afterBID sql.NullInt64
	if rec.BeforeBrandID != nil && *rec.BeforeBrandID > 0 {
		beforeBID = sql.NullInt64{Int64: *rec.BeforeBrandID, Valid: true}
	}
	if rec.AfterBrandID != nil && *rec.AfterBrandID > 0 {
		afterBID = sql.NullInt64{Int64: *rec.AfterBrandID, Valid: true}
	}
	var conf sql.NullFloat64
	if rec.Confidence != nil {
		conf = sql.NullFloat64{Float64: *rec.Confidence, Valid: true}
	}

	res, err := r.db.DB().ExecContext(ctx, `
		INSERT INTO categorization_change_history (
			product_id, source, before_categories_json, after_categories_json,
			before_brand_id, before_brand_name, after_brand_id, after_brand_name,
			confidence, note
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`, rec.ProductID, source, string(beforeJSON), string(afterJSON), beforeBID, rec.BeforeBrandName, afterBID, rec.AfterBrandName, conf, strings.TrimSpace(rec.Note))
	if err != nil {
		return 0, fmt.Errorf("خطا در ثبت تاریخچه تغییر دسته‌بندی و برند: %w", err)
	}
	return res.LastInsertId()
}

func (r *CategorizerStateRepository) ListChangeHistory(ctx context.Context, limit int) ([]product.CategorizationChangeRecord, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			h.id,
			h.product_id,
			COALESCE(p.name, ''),
			h.source,
			h.before_categories_json,
			h.after_categories_json,
			h.before_brand_id,
			h.before_brand_name,
			h.after_brand_id,
			h.after_brand_name,
			h.confidence,
			h.note,
			h.applied_at,
			h.reverted_at
		FROM categorization_change_history h
		LEFT JOIN products p ON p.id = h.product_id
		ORDER BY h.id DESC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن تاریخچه تغییرات دسته‌بندی و برند: %w", err)
	}
	defer rows.Close()

	out := make([]product.CategorizationChangeRecord, 0)
	for rows.Next() {
		var (
			item              product.CategorizationChangeRecord
			beforeJSON        string
			afterJSON         string
			beforeBID         sql.NullInt64
			afterBID          sql.NullInt64
			conf              sql.NullFloat64
			revertedAt        sql.NullString
		)
		if scanErr := rows.Scan(
			&item.ID,
			&item.ProductID,
			&item.ProductName,
			&item.Source,
			&beforeJSON,
			&afterJSON,
			&beforeBID,
			&item.BeforeBrandName,
			&afterBID,
			&item.AfterBrandName,
			&conf,
			&item.Note,
			&item.AppliedAt,
			&revertedAt,
		); scanErr != nil {
			return nil, scanErr
		}
		_ = json.Unmarshal([]byte(beforeJSON), &item.BeforeCategories)
		_ = json.Unmarshal([]byte(afterJSON), &item.AfterCategories)
		if item.BeforeCategories == nil {
			item.BeforeCategories = []product.CategorizationChangeSnapshotCat{}
		}
		if item.AfterCategories == nil {
			item.AfterCategories = []product.CategorizationChangeSnapshotCat{}
		}
		if beforeBID.Valid {
			v := beforeBID.Int64
			item.BeforeBrandID = &v
		}
		if afterBID.Valid {
			v := afterBID.Int64
			item.AfterBrandID = &v
		}
		if conf.Valid {
			v := conf.Float64
			item.Confidence = &v
		}
		if revertedAt.Valid && revertedAt.String != "" {
			v := revertedAt.String
			item.RevertedAt = &v
			item.IsReverted = true
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// RevertChange یک رکورد تغییر دسته‌بندی/برند را به‌صورت اتمیک به وضعیت قبلی بازمی‌گرداند (Undo).
func (r *CategorizerStateRepository) RevertChange(ctx context.Context, historyID int64) error {
	if historyID <= 0 {
		return fmt.Errorf("شناسه تاریخچه تغییر نامعتبر است")
	}

	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		var (
			productID       int64
			beforeJSON      string
			beforeBID       sql.NullInt64
			beforeBrandName string
			revertedAt      sql.NullString
		)
		err := tx.QueryRowContext(ctx, `
			SELECT product_id, before_categories_json, before_brand_id, before_brand_name, reverted_at
			FROM categorization_change_history
			WHERE id = ?;
		`, historyID).Scan(&productID, &beforeJSON, &beforeBID, &beforeBrandName, &revertedAt)
		if err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("رکورد تاریخچه تغییر #%d یافت نشد", historyID)
			}
			return err
		}
		if revertedAt.Valid && revertedAt.String != "" {
			return fmt.Errorf("این تغییر قبلاً بازگردانی شده است")
		}

		var beforeCats []product.CategorizationChangeSnapshotCat
		_ = json.Unmarshal([]byte(beforeJSON), &beforeCats)

		if _, err := tx.ExecContext(ctx, "DELETE FROM product_categories WHERE product_id = ?;", productID); err != nil {
			return err
		}

		var primaryCatID sql.NullInt64
		for _, c := range beforeCats {
			if c.CategoryID <= 0 {
				continue
			}
			// اطمینان از اینکه دسته‌بندی هنوز در جدول categories وجود دارد
			var exists int
			if tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM categories WHERE id = ?;", c.CategoryID).Scan(&exists) != nil || exists == 0 {
				continue
			}
			isPrim := 0
			if c.IsPrimary || !primaryCatID.Valid {
				isPrim = 1
				primaryCatID = sql.NullInt64{Int64: c.CategoryID, Valid: true}
			}
			if _, err := tx.ExecContext(ctx, `
				INSERT OR IGNORE INTO product_categories (product_id, category_id, is_primary, source_type, assigned_at)
				VALUES (?, ?, ?, 'manual', strftime('%Y-%m-%dT%H:%M:%fZ', 'now'))
			`, productID, c.CategoryID, isPrim); err != nil {
				return err
			}
		}

		// اگر قبل از تغییر برند خاصی متصل بود، بررسی کن آیا آن brand_id هنوز وجود دارد
		var restoredBrandID sql.NullInt64
		if beforeBID.Valid {
			var bExists int
			if tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM brands WHERE id = ?;", beforeBID.Int64).Scan(&bExists) == nil && bExists > 0 {
				restoredBrandID = beforeBID
			}
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE products
			SET category_id = ?,
			    brand_id = ?,
			    brand = ?,
			    ai_cat_brand_status = 'unreviewed',
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?;
		`, primaryCatID, restoredBrandID, beforeBrandName, productID); err != nil {
			return fmt.Errorf("خطا در بازگردانی وضعیت محصول: %w", err)
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE categorization_change_history
			SET reverted_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?;
		`, historyID); err != nil {
			return err
		}
		return nil
	})
}

func encodeStringSliceJSON(in []string) string {
	cleaned := cleanAliases(in)
	b, err := json.Marshal(cleaned)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func decodeStringSliceJSON(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	var arr []string
	if err := json.Unmarshal([]byte(raw), &arr); err != nil {
		return []string{}
	}
	return cleanAliases(arr)
}
