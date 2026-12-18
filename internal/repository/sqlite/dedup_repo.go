package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"medmarket-intelligence/internal/domain/product"
)

// DedupRepository پیاده‌سازی SQLite برای مدیریت پیشنهادهای تشابه، ادغام دستی و Undo.
type DedupRepository struct {
	db *Database
}

// NewDedupRepository نمونه جدید مخزن تشابه‌یابی و ادغام می‌سازد.
func NewDedupRepository(db *Database) *DedupRepository {
	return &DedupRepository{db: db}
}

// ListActiveForScan اطلاعات سبک تمام محصولات فعال (غیرمدغم) را برای موتور تشابه‌یابی می‌خواند.
func (r *DedupRepository) ListActiveForScan(ctx context.Context) ([]product.ScanProductLite, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT id, name, normalized_name, brand
		FROM products
		WHERE is_merged = 0
		ORDER BY id ASC;
	`)
	if err != nil {
		return nil, fmt.Errorf("خطا در بارگذاری محصولات برای اسکن تشابه: %w", err)
	}
	defer rows.Close()

	items := make([]product.ScanProductLite, 0, 1024)
	for rows.Next() {
		var item product.ScanProductLite
		if err := rows.Scan(&item.ID, &item.Name, &item.NormalizedName, &item.Brand); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

// SaveCandidates جفت‌های مشکوک جدید را ثبت می‌کند، اما وضعیت جفت‌های قبلاً تأیید یا ردشده را هرگز بازنویسی نمی‌کند.
func (r *DedupRepository) SaveCandidates(ctx context.Context, candidates []product.DetectedCandidate) (int, error) {
	if len(candidates) == 0 {
		return 0, nil
	}

	saved := 0
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		stmt, err := tx.PrepareContext(ctx, `
			INSERT INTO product_merge_candidates (product_a_id, product_b_id, similarity_score, match_reason, status)
			VALUES (?, ?, ?, ?, 'pending')
			ON CONFLICT(product_a_id, product_b_id) DO UPDATE SET
				similarity_score = excluded.similarity_score,
				match_reason = excluded.match_reason
			WHERE product_merge_candidates.status = 'pending'
		`)
		if err != nil {
			return err
		}
		defer stmt.Close()

		for _, c := range candidates {
			aID, bID := c.ProductAID, c.ProductBID
			if aID == bID {
				continue
			}
			if aID > bID {
				aID, bID = bID, aID
			}
			res, execErr := stmt.ExecContext(ctx, aID, bID, c.SimilarityScore, c.MatchReason)
			if execErr != nil {
				return execErr
			}
			if aff, _ := res.RowsAffected(); aff > 0 {
				saved++
			}
		}
		return nil
	})
	return saved, err
}

// CountPendingCandidates تعداد پیشنهادهای در انتظار بررسی را که هر دو محصول آن هنوز فعال هستند می‌شمارد.
func (r *DedupRepository) CountPendingCandidates(ctx context.Context) (int64, error) {
	var total int64
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM product_merge_candidates mc
		INNER JOIN products pa ON pa.id = mc.product_a_id AND pa.is_merged = 0
		INNER JOIN products pb ON pb.id = mc.product_b_id AND pb.is_merged = 0
		WHERE mc.status = 'pending';
	`).Scan(&total)
	return total, err
}

// ListPendingCandidates پیشنهادهای در انتظار بررسی را همراه با اطلاعات کامل هر دو محصول برای مقایسه برمی‌گرداند.
func (r *DedupRepository) ListPendingCandidates(ctx context.Context, page int, pageSize int) (product.MergeCandidateListResult, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 20
	}
	if pageSize > 100 {
		pageSize = 100
	}

	total, err := r.CountPendingCandidates(ctx)
	if err != nil {
		return product.MergeCandidateListResult{}, err
	}

	totalPages := int(math.Ceil(float64(total) / float64(pageSize)))
	if totalPages == 0 {
		totalPages = 1
	}
	if page > totalPages {
		page = totalPages
	}
	offset := (page - 1) * pageSize

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			mc.id, mc.similarity_score, mc.match_reason, mc.status, mc.created_at,
			pa.id, pa.external_code, pa.name, pa.brand, COALESCE(ca.name, ''), pa.description,
			pb.id, pb.external_code, pb.name, pb.brand, COALESCE(cb.name, ''), pb.description
		FROM product_merge_candidates mc
		INNER JOIN products pa ON pa.id = mc.product_a_id AND pa.is_merged = 0
		INNER JOIN products pb ON pb.id = mc.product_b_id AND pb.is_merged = 0
		LEFT JOIN categories ca ON ca.id = pa.category_id
		LEFT JOIN categories cb ON cb.id = pb.category_id
		WHERE mc.status = 'pending'
		ORDER BY mc.similarity_score DESC, mc.id ASC
		LIMIT ? OFFSET ?;
	`, pageSize, offset)
	if err != nil {
		return product.MergeCandidateListResult{}, fmt.Errorf("خطا در خواندن پیشنهادهای تشابه: %w", err)
	}
	defer rows.Close()

	items := make([]product.MergeCandidateView, 0, pageSize)
	for rows.Next() {
		var view product.MergeCandidateView
		if err := rows.Scan(
			&view.ID,
			&view.SimilarityScore,
			&view.MatchReason,
			&view.Status,
			&view.CreatedAt,
			&view.ProductA.ID,
			&view.ProductA.ExternalCode,
			&view.ProductA.Name,
			&view.ProductA.Brand,
			&view.ProductA.CategoryName,
			&view.ProductA.Description,
			&view.ProductB.ID,
			&view.ProductB.ExternalCode,
			&view.ProductB.Name,
			&view.ProductB.Brand,
			&view.ProductB.CategoryName,
			&view.ProductB.Description,
		); err != nil {
			return product.MergeCandidateListResult{}, err
		}
		items = append(items, view)
	}
	if err := rows.Err(); err != nil {
		return product.MergeCandidateListResult{}, err
	}

	// بارگذاری منابع هر دو محصول برای مقایسه قیمت و سایت منبع
	for i := range items {
		sourcesA, err := r.loadSources(ctx, items[i].ProductA.ID)
		if err != nil {
			return product.MergeCandidateListResult{}, err
		}
		sourcesB, err := r.loadSources(ctx, items[i].ProductB.ID)
		if err != nil {
			return product.MergeCandidateListResult{}, err
		}
		items[i].ProductA.Sources = sourcesA
		items[i].ProductB.Sources = sourcesB
	}

	return product.MergeCandidateListResult{
		Items:      items,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}, nil
}

// RejectCandidate پیشنهاد ادغام را به‌صورت قطعی رد می‌کند تا مجدداً پیشنهاد نشود.
func (r *DedupRepository) RejectCandidate(ctx context.Context, candidateID int64) error {
	res, err := r.db.DB().ExecContext(ctx, `
		UPDATE product_merge_candidates
		SET status = 'rejected', reviewed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
		WHERE id = ?
	`, candidateID)
	if err != nil {
		return fmt.Errorf("خطا در رد پیشنهاد ادغام: %w", err)
	}
	if aff, _ := res.RowsAffected(); aff == 0 {
		return fmt.Errorf("پیشنهاد ادغام با شناسه %d یافت نشد", candidateID)
	}
	return nil
}

// ApproveMerge دو محصول را به‌صورت اتمیک با ثبت Snapshot کامل برای Undo Merge ادغام می‌کند.
func (r *DedupRepository) ApproveMerge(ctx context.Context, req product.ApproveMergeRequest) (product.MergeHistoryView, error) {
	if req.PrimaryProductID <= 0 || req.MergedProductID <= 0 {
		return product.MergeHistoryView{}, fmt.Errorf("شناسه‌های محصولات برای ادغام نامعتبر است")
	}
	if req.PrimaryProductID == req.MergedProductID {
		return product.MergeHistoryView{}, fmt.Errorf("نمی‌توان یک محصول را با خودش ادغام کرد")
	}

	var historyID int64
	err := r.db.WithTx(ctx, func(tx *sql.Tx) error {
		var primaryMerged int
		if err := tx.QueryRowContext(ctx, "SELECT is_merged FROM products WHERE id = ?;", req.PrimaryProductID).Scan(&primaryMerged); err != nil {
			return fmt.Errorf("محصول اصلی با شناسه %d یافت نشد", req.PrimaryProductID)
		}
		if primaryMerged == 1 {
			return fmt.Errorf("محصول انتخاب‌شده به‌عنوان اصلی قبلاً در محصول دیگری ادغام شده است")
		}

		var (
			mergedIsMerged int
			mergedName     string
			mergedBrand    string
			mergedCatID    sql.NullInt64
		)
		if err := tx.QueryRowContext(ctx, `
			SELECT is_merged, name, brand, category_id
			FROM products WHERE id = ?
		`, req.MergedProductID).Scan(&mergedIsMerged, &mergedName, &mergedBrand, &mergedCatID); err != nil {
			return fmt.Errorf("محصول ادغام‌شونده با شناسه %d یافت نشد", req.MergedProductID)
		}
		if mergedIsMerged == 1 {
			return fmt.Errorf("محصول ادغام‌شونده قبلاً ادغام شده است")
		}

		// ثبت شناسه‌های منابع محصول ادغام‌شونده جهت امکان بازگردانی دقیق (Undo)
		srcRows, err := tx.QueryContext(ctx, "SELECT id FROM product_sources WHERE product_id = ?;", req.MergedProductID)
		if err != nil {
			return err
		}
		movedSourceIDs := make([]int64, 0)
		for srcRows.Next() {
			var sid int64
			if scanErr := srcRows.Scan(&sid); scanErr != nil {
				_ = srcRows.Close()
				return scanErr
			}
			movedSourceIDs = append(movedSourceIDs, sid)
		}
		if closeErr := srcRows.Close(); closeErr != nil {
			return closeErr
		}

		snapshot := product.MergeSnapshot{
			CandidateID:        req.CandidateID,
			MergedProductName:  mergedName,
			MergedProductBrand: mergedBrand,
			MovedSourceIDs:     movedSourceIDs,
		}
		if mergedCatID.Valid {
			v := mergedCatID.Int64
			snapshot.MergedProductCategory = &v
		}

		snapshotBytes, err := json.Marshal(snapshot)
		if err != nil {
			return fmt.Errorf("خطا در ساخت Snapshot ادغام: %w", err)
		}

		// انتقال تمام منابع محصول ادغام‌شونده به محصول اصلی با حفظ شناسه محصول اولیه
		if _, err := tx.ExecContext(ctx, `
			UPDATE product_sources
			SET original_product_id = COALESCE(original_product_id, product_id),
			    product_id = ?,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE product_id = ?
		`, req.PrimaryProductID, req.MergedProductID); err != nil {
			return fmt.Errorf("خطا در انتقال منابع محصول: %w", err)
		}

		// نشانه‌گذاری غیرمخرب محصول ادغام‌شونده (هیچ رکوردی حذف نمی‌شود)
		if _, err := tx.ExecContext(ctx, `
			UPDATE products
			SET is_merged = 1,
			    merged_into_id = ?,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`, req.PrimaryProductID, req.MergedProductID); err != nil {
			return fmt.Errorf("خطا در ثبت وضعیت ادغام محصول: %w", err)
		}

		// ثبت در تاریخچه ادغام‌ها
		histRes, err := tx.ExecContext(ctx, `
			INSERT INTO product_merge_history (primary_product_id, merged_product_id, snapshot_json, note)
			VALUES (?, ?, ?, ?)
		`, req.PrimaryProductID, req.MergedProductID, string(snapshotBytes), strings.TrimSpace(req.Note))
		if err != nil {
			return fmt.Errorf("خطا در ثبت تاریخچه ادغام: %w", err)
		}
		historyID, err = histRes.LastInsertId()
		if err != nil {
			return err
		}

		// به‌روزرسانی وضعیت پیشنهاد ادغام در صورت وجود
		aID, bID := req.PrimaryProductID, req.MergedProductID
		if aID > bID {
			aID, bID = bID, aID
		}
		_, _ = tx.ExecContext(ctx, `
			UPDATE product_merge_candidates
			SET status = 'approved', reviewed_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE (product_a_id = ? AND product_b_id = ?) OR (? IS NOT NULL AND id = ?)
		`, aID, bID, req.CandidateID, req.CandidateID)

		return nil
	})
	if err != nil {
		return product.MergeHistoryView{}, err
	}

	return r.getHistoryByID(ctx, historyID)
}

// ListMergeHistory تاریخچه کامل ادغام‌ها و بازگردانی‌ها را برمی‌گرداند.
func (r *DedupRepository) ListMergeHistory(ctx context.Context, limit int) ([]product.MergeHistoryView, error) {
	if limit <= 0 || limit > 500 {
		limit = 100
	}

	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			h.id,
			h.primary_product_id,
			COALESCE(pp.name, '') AS primary_name,
			h.merged_product_id,
			COALESCE(mp.name, '') AS merged_name,
			h.snapshot_json,
			h.merged_at,
			COALESCE(h.reverted_at, ''),
			h.note
		FROM product_merge_history h
		LEFT JOIN products pp ON pp.id = h.primary_product_id
		LEFT JOIN products mp ON mp.id = h.merged_product_id
		ORDER BY h.id DESC
		LIMIT ?;
	`, limit)
	if err != nil {
		return nil, fmt.Errorf("خطا در خواندن تاریخچه ادغام‌ها: %w", err)
	}
	defer rows.Close()

	list := make([]product.MergeHistoryView, 0)
	for rows.Next() {
		var (
			item         product.MergeHistoryView
			snapshotJSON string
		)
		if err := rows.Scan(
			&item.ID,
			&item.PrimaryProductID,
			&item.PrimaryProductName,
			&item.MergedProductID,
			&item.MergedProductName,
			&snapshotJSON,
			&item.MergedAt,
			&item.RevertedAt,
			&item.Note,
		); err != nil {
			return nil, err
		}

		var snap product.MergeSnapshot
		if json.Unmarshal([]byte(snapshotJSON), &snap) == nil {
			item.MovedSourcesCount = len(snap.MovedSourceIDs)
		}
		item.IsReverted = item.RevertedAt != ""
		list = append(list, item)
	}

	return list, rows.Err()
}

// RevertMerge یک ادغام قبلی را با استفاده از Snapshot ذخیره‌شده به‌صورت کامل و ایمن برمی‌گرداند (Undo).
func (r *DedupRepository) RevertMerge(ctx context.Context, historyID int64) error {
	if historyID <= 0 {
		return fmt.Errorf("شناسه تاریخچه ادغام نامعتبر است")
	}

	return r.db.WithTx(ctx, func(tx *sql.Tx) error {
		var (
			primaryID    int64
			mergedID     int64
			snapshotJSON string
			revertedAt   sql.NullString
		)
		err := tx.QueryRowContext(ctx, `
			SELECT primary_product_id, merged_product_id, snapshot_json, reverted_at
			FROM product_merge_history
			WHERE id = ?
		`, historyID).Scan(&primaryID, &mergedID, &snapshotJSON, &revertedAt)
		if err != nil {
			if err == sql.ErrNoRows {
				return fmt.Errorf("رکورد تاریخچه ادغام با شناسه %d یافت نشد", historyID)
			}
			return err
		}
		if revertedAt.Valid && revertedAt.String != "" {
			return fmt.Errorf("این ادغام قبلاً بازگردانی شده است")
		}

		var snap product.MergeSnapshot
		if err := json.Unmarshal([]byte(snapshotJSON), &snap); err != nil {
			return fmt.Errorf("خطا در خواندن Snapshot تاریخچه ادغام: %w", err)
		}

		// بازگردانی وضعیت محصول ادغام‌شده به حالت فعال
		if _, err := tx.ExecContext(ctx, `
			UPDATE products
			SET is_merged = 0,
			    merged_into_id = NULL,
			    updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`, mergedID); err != nil {
			return fmt.Errorf("خطا در بازگردانی وضعیت محصول: %w", err)
		}

		// بازگرداندن تمام منابع منتقل‌شده به محصول اولیه
		if len(snap.MovedSourceIDs) > 0 {
			stmt, err := tx.PrepareContext(ctx, `
				UPDATE product_sources
				SET product_id = ?, updated_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
				WHERE id = ? AND product_id = ?
			`)
			if err != nil {
				return err
			}
			defer stmt.Close()

			for _, srcID := range snap.MovedSourceIDs {
				if _, execErr := stmt.ExecContext(ctx, mergedID, srcID, primaryID); execErr != nil {
					return fmt.Errorf("خطا در بازگردانی منبع %d: %w", srcID, execErr)
				}
			}
		}

		// ثبت زمان بازگردانی در تاریخچه (تاریخچه حفظ می‌شود)
		if _, err := tx.ExecContext(ctx, `
			UPDATE product_merge_history
			SET reverted_at = strftime('%Y-%m-%dT%H:%M:%fZ', 'now')
			WHERE id = ?
		`, historyID); err != nil {
			return err
		}

		// بازگرداندن پیشنهاد مرتبط به حالت در انتظار بررسی تا کاربر بتواند در صورت تمایل آن را رد کند
		aID, bID := primaryID, mergedID
		if aID > bID {
			aID, bID = bID, aID
		}
		_, _ = tx.ExecContext(ctx, `
			UPDATE product_merge_candidates
			SET status = 'pending', reviewed_at = NULL
			WHERE product_a_id = ? AND product_b_id = ? AND status = 'approved'
		`, aID, bID)

		return nil
	})
}

func (r *DedupRepository) loadSources(ctx context.Context, productID int64) ([]product.ProductSource, error) {
	rows, err := r.db.DB().QueryContext(ctx, `
		SELECT
			id, product_id, source_site, source_url, source_product_id,
			buy_price, sell_price, stock_status, raw_keywords, created_at, updated_at
		FROM product_sources
		WHERE product_id = ?
		ORDER BY id ASC;
	`, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	list := make([]product.ProductSource, 0)
	for rows.Next() {
		var (
			s          product.ProductSource
			buyPrice   sql.NullInt64
			sellPrice  sql.NullInt64
			createdStr string
			updatedStr string
		)
		if err := rows.Scan(
			&s.ID,
			&s.ProductID,
			&s.SourceSite,
			&s.SourceURL,
			&s.SourceProductID,
			&buyPrice,
			&sellPrice,
			&s.StockStatus,
			&s.RawKeywords,
			&createdStr,
			&updatedStr,
		); err != nil {
			return nil, err
		}
		if buyPrice.Valid {
			v := buyPrice.Int64
			s.BuyPrice = &v
		}
		if sellPrice.Valid {
			v := sellPrice.Int64
			s.SellPrice = &v
		}
		s.CreatedAt = parseSQLiteTime(createdStr)
		s.UpdatedAt = parseSQLiteTime(updatedStr)
		list = append(list, s)
	}
	return list, rows.Err()
}

func (r *DedupRepository) getHistoryByID(ctx context.Context, id int64) (product.MergeHistoryView, error) {
	var (
		item         product.MergeHistoryView
		snapshotJSON string
	)
	err := r.db.DB().QueryRowContext(ctx, `
		SELECT
			h.id,
			h.primary_product_id,
			COALESCE(pp.name, '') AS primary_name,
			h.merged_product_id,
			COALESCE(mp.name, '') AS merged_name,
			h.snapshot_json,
			h.merged_at,
			COALESCE(h.reverted_at, ''),
			h.note
		FROM product_merge_history h
		LEFT JOIN products pp ON pp.id = h.primary_product_id
		LEFT JOIN products mp ON mp.id = h.merged_product_id
		WHERE h.id = ?
	`, id).Scan(
		&item.ID,
		&item.PrimaryProductID,
		&item.PrimaryProductName,
		&item.MergedProductID,
		&item.MergedProductName,
		&snapshotJSON,
		&item.MergedAt,
		&item.RevertedAt,
		&item.Note,
	)
	if err != nil {
		return product.MergeHistoryView{}, err
	}

	var snap product.MergeSnapshot
	if json.Unmarshal([]byte(snapshotJSON), &snap) == nil {
		item.MovedSourcesCount = len(snap.MovedSourceIDs)
	}
	item.IsReverted = item.RevertedAt != ""
	return item, nil
}