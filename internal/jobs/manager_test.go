package jobs

import (
	"context"
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/logger"
	"medmarket-intelligence/internal/repository/sqlite"
	"medmarket-intelligence/internal/service"
)

type funcStage struct {
	name string
	fn   func(ctx context.Context, item ops.JobItemView) error
}

func (f *funcStage) Name() string { return f.name }
func (f *funcStage) Execute(ctx context.Context, item ops.JobItemView) error {
	return f.fn(ctx, item)
}

func setupJobTestEnv(t *testing.T) (*sqlite.Database, *sqlite.ProductRepository, *sqlite.JobRepository, *sqlite.SettingsRepository, *service.ErrorService, *logger.Logger) {
	t.Helper()
	root := t.TempDir()
	db, err := sqlite.Open(filepath.Join(root, "data", "jobs_test.db"))
	if err != nil {
		t.Fatalf("خطا در باز کردن دیتابیس تست: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	prodRepo := sqlite.NewProductRepository(db)
	jobRepo := sqlite.NewJobRepository(db)
	settingsRepo := sqlite.NewSettingsRepository(db)
	logRepo := sqlite.NewLogRepository(db)
	errRepo := sqlite.NewErrorRepository(db)

	appLog, err := logger.New(logger.Options{
		LogsDir: filepath.Join(root, "logs"),
		Store:   logRepo,
	})
	if err != nil {
		t.Fatalf("خطا در ساخت لاگر تست: %v", err)
	}
	t.Cleanup(func() { _ = appLog.Close() })

	errSvc := service.NewErrorService(errRepo, appLog, filepath.Join(root, "exports"))
	return db, prodRepo, jobRepo, settingsRepo, errSvc, appLog
}

// TestJobManager_Scenario1_11000ProductsCrashAt3000AndResume سناریوی اول معیار پذیرش پروژه را به‌صورت واقعی تست می‌کند:
// ورود ۱۱٬۰۰۰ محصول -> پردازش تا ۳٬۰۰۰ محصول -> قطع ناگهانی و بسته شدن -> راه‌اندازی مجدد و بازیابی ->
// حفظ کامل ۳٬۰۰۰ محصول تکمیل‌شده بدون پردازش مجدد و اتمام ۸٬۰۰۰ محصول باقی‌مانده.
func TestJobManager_Scenario1_11000ProductsCrashAt3000AndResume(t *testing.T) {
	ctx := context.Background()
	db, prodRepo, jobRepo, settingsRepo, errSvc, appLog := setupJobTestEnv(t)

	const totalProducts = 11000
	const crashAfter = 3000

	rows := make([]product.ImportRowInput, totalProducts)
	for i := 0; i < totalProducts; i++ {
		rows[i] = product.ImportRowInput{
			Name:  fmt.Sprintf("تجهیز پزشکی سناریو یک شماره %d", i+1),
			Brand: "Omron",
		}
	}
	if _, err := prodRepo.ImportBatch(ctx, rows); err != nil {
		t.Fatalf("خطا در درج ۱۱ هزار محصول: %v", err)
	}

	var execCounts sync.Map // map[int64]*atomic.Int32 برای اثبات اینکه هیچ محصول تکمیل‌شده‌ای دوبار پردازش نمی‌شود
	var processedTotal atomic.Int32
	var crashOnce sync.Once
	var mgr1 *Manager

	stage := &funcStage{
		name: "mock_fetch",
		fn: func(_ context.Context, item ops.JobItemView) error {
			val, _ := execCounts.LoadOrStore(item.ProductID, &atomic.Int32{})
			val.(*atomic.Int32).Add(1)

			if processedTotal.Add(1) >= crashAfter {
				crashOnce.Do(func() {
					// شبیه‌سازی قطع ناگهانی در حین اجرا
					go mgr1.StopAllForShutdown()
				})
			}
			return nil
		},
	}

	mgr1 = NewManager(jobRepo, settingsRepo, errSvc, appLog)
	mgr1.SetRetryBaseDelay(10 * time.Millisecond)
	mgr1.RegisterStage(stage)

	job, err := mgr1.CreateAndStartJob(ctx, ops.CreateJobRequest{
		Title:           "تست سناریوی ۱۱ هزار محصول",
		JobType:         "test_pipeline",
		ScopeType:       ops.ScopeAll,
		WorkerCount:     8,
		RateLimitPerSec: 0, // بدون تأخیر برای سرعت تست
		MaxRetries:      2,
		Stages:          []string{"mock_fetch"},
	})
	if err != nil {
		t.Fatalf("خطا در ساخت و شروع Job: %v", err)
	}

	if err := mgr1.WaitJob(ctx, job.ID); err != nil {
		t.Fatalf("خطا در انتظار توقف Job اول: %v", err)
	}

	pausedJob, err := jobRepo.GetJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("خطا در خواندن وضعیت Job پس از قطع: %v", err)
	}
	if pausedJob.CompletedItems < crashAfter-50 || pausedJob.CompletedItems >= totalProducts {
		t.Fatalf("انتظار توقف حوالی %d محصول بود ولی completed=%d از %d است", crashAfter, pausedJob.CompletedItems, totalProducts)
	}

	// شبیه‌سازی کرش واقعی دیتابیس (گیر کردن چند آیتم در حالت running و job در حالت running)
	_, _ = db.DB().ExecContext(ctx, "UPDATE jobs SET status = 'running' WHERE id = ?;", job.ID)
	_, _ = db.DB().ExecContext(ctx, `
		UPDATE job_items SET status = 'running'
		WHERE id IN (SELECT id FROM job_items WHERE job_id = ? AND status = 'pending' LIMIT 10);
	`, job.ID)

	// راه‌اندازی یک Manager کاملاً جدید (شبیه‌سازی باز شدن مجدد برنامه پس از خاموشی سیستم)
	mgr2 := NewManager(jobRepo, settingsRepo, errSvc, appLog)
	mgr2.SetRetryBaseDelay(10 * time.Millisecond)
	mgr2.RegisterStage(&funcStage{
		name: "mock_fetch",
		fn: func(_ context.Context, item ops.JobItemView) error {
			val, _ := execCounts.LoadOrStore(item.ProductID, &atomic.Int32{})
			val.(*atomic.Int32).Add(1)
			return nil
		},
	})

	recovery, err := mgr2.RecoverOnStartup(ctx)
	if err != nil {
		t.Fatalf("خطا در RecoverOnStartup: %v", err)
	}
	if recovery.RecoveredJobs != 1 || recovery.ResetItems != 10 {
		t.Fatalf("گزارش بازیابی کرش نادرست است: %+v", recovery)
	}

	// پس از بازیابی، Job نباید خودکار شروع شده باشد؛ باید در وضعیت paused منتظر فرمان کاربر باشد
	recoveredJob, _ := jobRepo.GetJob(ctx, job.ID)
	if recoveredJob.Status != common.StatusPaused {
		t.Fatalf("پس از کرش، Job باید در وضعیت paused بماند ولی %s است", recoveredJob.Status)
	}

	// ادامه دستی پردازش از وضعیت باقی‌مانده
	if _, err := mgr2.ResumeJob(ctx, job.ID); err != nil {
		t.Fatalf("خطا در ResumeJob: %v", err)
	}
	if err := mgr2.WaitJob(ctx, job.ID); err != nil {
		t.Fatalf("خطا در WaitJob دوم: %v", err)
	}

	finalJob, err := jobRepo.GetJob(ctx, job.ID)
	if err != nil {
		t.Fatalf("خطا در خواندن Job نهایی: %v", err)
	}
	if finalJob.Status != common.StatusCompleted || finalJob.CompletedItems != totalProducts {
		t.Fatalf("پردازش نهایی باید ۱۱٬۰۰۰ محصول تکمیل‌شده داشته باشد ولی status=%s completed=%d", finalJob.Status, finalJob.CompletedItems)
	}

	// اثبات کلیدی: هر ۱۱٬۰۰۰ محصول دقیقاً ۱ بار پردازش شده (هیچ‌کدام از ۳٬۰۰۰ محصول اول دوباره پردازش نشده‌اند)
	duplicateExecs := 0
	execCounts.Range(func(_, val any) bool {
		if val.(*atomic.Int32).Load() != 1 {
			duplicateExecs++
		}
		return true
	})
	if duplicateExecs > 0 {
		t.Errorf("%d محصول بیش از یک بار پردازش شده‌اند (نقض Idempotency در Resume)", duplicateExecs)
	}
}

// TestJobManager_StageCheckpointingErrorIsolationAndNoData تست Checkpointing مرحله‌به‌مرحله، ایزوله‌سازی خطا و تفکیک No Data از Failed.
func TestJobManager_StageCheckpointingErrorIsolationAndNoData(t *testing.T) {
	ctx := context.Background()
	_, prodRepo, jobRepo, settingsRepo, errSvc, appLog := setupJobTestEnv(t)

	_, err := prodRepo.ImportBatch(ctx, []product.ImportRowInput{
		{Name: "محصول ۱ — موفق کامل"},
		{Name: "محصول ۲ — مرحله ۲ اول خطا، در Retry موفق"},
		{Name: "محصول ۳ — بدون داده گوگل (No Data)"},
		{Name: "محصول ۴ — خطای دائمی در مرحله ۲"},
	})
	if err != nil {
		t.Fatalf("خطا در درج ۴ محصول تست: %v", err)
	}

	var stage1Calls [5]atomic.Int32
	var prod2Stage2Attempts atomic.Int32

	mgr := NewManager(jobRepo, settingsRepo, errSvc, appLog)
	mgr.SetRetryBaseDelay(15 * time.Millisecond)

	mgr.RegisterStage(&funcStage{
		name: "stage_1",
		fn: func(_ context.Context, item ops.JobItemView) error {
			stage1Calls[item.ProductID].Add(1)
			return nil
		},
	})

	mgr.RegisterStage(&funcStage{
		name: "stage_2",
		fn: func(_ context.Context, item ops.JobItemView) error {
			switch item.ProductID {
			case 1:
				return nil
			case 2:
				if prod2Stage2Attempts.Add(1) == 1 {
					return &StageError{
						Category:  common.ErrCategoryNetwork,
						Code:      "NET_TMP",
						Message:   "خطای موقت شبکه",
						Retryable: true,
					}
				}
				return nil
			case 3:
				return ErrNoData
			case 4:
				return &StageError{
					Category:  common.ErrCategoryAPIRateLimit,
					Code:      "HTTP_429",
					Message:   "محدودیت نرخ درخواست دائمی تست",
					Retryable: false,
				}
			}
			return nil
		},
	})

	job, err := mgr.CreateAndStartJob(ctx, ops.CreateJobRequest{
		Title:           "تست Checkpointing و ایزوله‌سازی خطا",
		JobType:         "test_stages",
		ScopeType:       ops.ScopeAll,
		WorkerCount:     2,
		RateLimitPerSec: 0,
		MaxRetries:      2,
		Stages:          []string{"stage_1", "stage_2"},
	})
	if err != nil {
		t.Fatalf("خطا در شروع Job: %v", err)
	}

	if err := mgr.WaitJob(ctx, job.ID); err != nil {
		t.Fatalf("خطا در WaitJob: %v", err)
	}

	finalJob, _ := jobRepo.GetJob(ctx, job.ID)

	// محصولات ۱، ۲ و ۳ تکمیل شده‌اند (محصول ۳ با No Data) و محصول ۴ با حفظ مرحله ۱ در وضعیت partially_completed مانده است
	if finalJob.CompletedItems != 3 {
		t.Errorf("انتظار ۳ محصول تکمیل‌شده بود ولی %d شد", finalJob.CompletedItems)
	}
	if finalJob.NoDataItems != 1 {
		t.Errorf("انتظار ۱ محصول No Data بود ولی %d شد", finalJob.NoDataItems)
	}
	if finalJob.PartialItems != 1 {
		t.Errorf("محصول ۴ باید در وضعیت partially_completed باشد ولی partial=%d", finalJob.PartialItems)
	}

	// اثبات Checkpointing: برای محصول ۲ که در مرحله ۲ یک بار Retry شد، مرحله ۱ فقط ۱ بار اجرا شده است!
	if stage1Calls[2].Load() != 1 {
		t.Errorf("مرحله ۱ محصول ۲ نباید هنگام Retry مرحله ۲ دوباره اجرا می‌شد؛ تعداد اجرا=%d", stage1Calls[2].Load())
	}

	// اثبات قانون No Data: در مرکز خطاها فقط ۱ خطا (محصول ۴) ثبت شده و محصول ۳ (No Data) ثبت نشده است
	errSum, err := errSvc.Summary(ctx)
	if err != nil || errSum.OpenCount != 1 {
		t.Fatalf("در مرکز خطاها باید دقیقاً ۱ خطای باز (محصول ۴) ثبت شده باشد؛ summary=%+v err=%v", errSum, err)
	}
}