package logger

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"medmarket-intelligence/internal/domain/common"
	"medmarket-intelligence/internal/domain/ops"
)

type memoryLogStore struct {
	records []ops.SystemLog
}

func (m *memoryLogStore) Insert(_ context.Context, entry ops.SystemLog) (int64, error) {
	id := int64(len(m.records) + 1)
	entry.ID = id
	m.records = append(m.records, entry)
	return id, nil
}

func TestLogger_RedactsSecretsAcrossFileDBAndLiveStream(t *testing.T) {
	logsDir := t.TempDir()
	store := &memoryLogStore{}

	l, err := New(Options{
		LogsDir: logsDir,
		Store:   store,
	})
	if err != nil {
		t.Fatalf("خطا در ساخت Logger: %v", err)
	}
	defer l.Close()

	var emitted ops.SystemLog
	l.SetLiveEmitter(func(entry ops.SystemLog) {
		emitted = entry
	})

	l.Log(context.Background(), Entry{
		Level:         common.LogLevelError,
		OperationID:   "op-secret-test",
		Module:        "google_ads",
		APIName:       "KeywordPlanner",
		RequestStatus: "failed",
		ErrorCode:     "AUTH_401",
		Message:       "Failed with Authorization Bearer superSecretToken12345 and key sk-proj-9988776655443322 and AIzaSyDummySecretKey1234567890",
		Details: map[string]any{
			"api_key":      "my-secret-api-key",
			"password":     "P@ssw0rd!",
			"safe_metric":  42,
			"nested_input": map[string]any{"developer_token": "dev-tok-999"},
		},
	})

	if len(store.records) != 1 {
		t.Fatalf("انتظار ۱ رکورد در Store بود ولی %d ثبت شد", len(store.records))
	}

	rawFileBytes, err := os.ReadFile(l.FilePath())
	if err != nil {
		t.Fatalf("خطا در خواندن فایل لاگ: %v", err)
	}
	fileText := string(rawFileBytes)

	leakedSecrets := []string{
		"superSecretToken12345",
		"sk-proj-9988776655443322",
		"AIzaSyDummySecretKey1234567890",
		"my-secret-api-key",
		"P@ssw0rd!",
		"dev-tok-999",
	}

	for _, secret := range leakedSecrets {
		if strings.Contains(fileText, secret) {
			t.Errorf("اطلاعات محرمانه %q به فایل لاگ نشت کرده است!", secret)
		}
		if strings.Contains(store.records[0].Message, secret) || strings.Contains(store.records[0].DetailsJSON, secret) {
			t.Errorf("اطلاعات محرمانه %q به دیتابیس لاگ نشت کرده است!", secret)
		}
		if strings.Contains(emitted.Message, secret) || strings.Contains(emitted.DetailsJSON, secret) {
			t.Errorf("اطلاعات محرمانه %q به استریم زنده UI نشت کرده است!", secret)
		}
	}

	if !strings.Contains(store.records[0].DetailsJSON, RedactedPlaceholder) {
		t.Error("مقدار جایگزین [REDACTED] باید در جزئیات ثبت شده باشد")
	}
}

func TestLogger_RotatesFileWhenMaxSizeExceeded(t *testing.T) {
	logsDir := t.TempDir()
	l, err := New(Options{
		LogsDir:      logsDir,
		FileName:     "rotate.jsonl",
		MaxFileBytes: 400,
		MaxBackups:   2,
	})
	if err != nil {
		t.Fatalf("خطا در ساخت Logger چرخشی: %v", err)
	}
	defer l.Close()

	for i := 0; i < 12; i++ {
		l.Info(context.Background(), "rotation_test", "پیام تست برای بررسی چرخش خودکار فایل لاگ ساختاریافته", map[string]any{
			"iteration": i,
		})
	}

	rotated1 := filepath.Join(logsDir, "rotate.jsonl.1")
	if _, err := os.Stat(rotated1); err != nil {
		t.Fatalf("فایل چرخشی rotate.jsonl.1 باید ایجاد شده باشد: %v", err)
	}
}