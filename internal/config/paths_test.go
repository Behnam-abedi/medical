package config

import (
	"os"
	"path/filepath"
	"testing"
)

func TestResolvePathsFromBase_CreatesAllDirectories(t *testing.T) {
	tempBase := t.TempDir()

	paths, err := ResolvePathsFromBase(tempBase, "MedMarketTest")
	if err != nil {
		t.Fatalf("انتظار خطا نداشتیم ولی دریافت شد: %v", err)
	}

	expectedDirs := map[string]string{
		"RootDir":    filepath.Join(tempBase, "MedMarketTest"),
		"DataDir":    filepath.Join(tempBase, "MedMarketTest", "data"),
		"LogsDir":    filepath.Join(tempBase, "MedMarketTest", "logs"),
		"BackupsDir": filepath.Join(tempBase, "MedMarketTest", "backups"),
		"ExportsDir": filepath.Join(tempBase, "MedMarketTest", "exports"),
		"TempDir":    filepath.Join(tempBase, "MedMarketTest", "temp"),
	}

	actualDirs := map[string]string{
		"RootDir":    paths.RootDir,
		"DataDir":    paths.DataDir,
		"LogsDir":    paths.LogsDir,
		"BackupsDir": paths.BackupsDir,
		"ExportsDir": paths.ExportsDir,
		"TempDir":    paths.TempDir,
	}

	for name, expected := range expectedDirs {
		if actualDirs[name] != expected {
			t.Errorf("مسیر %s نادرست است: دریافت %s، انتظار %s", name, actualDirs[name], expected)
		}

		info, statErr := os.Stat(actualDirs[name])
		if statErr != nil {
			t.Errorf("پوشه %s ایجاد نشده است: %v", name, statErr)
			continue
		}
		if !info.IsDir() {
			t.Errorf("مسیر %s یک پوشه نیست", name)
		}
	}
}

func TestResolvePathsFromBase_RejectsEmptyInputs(t *testing.T) {
	if _, err := ResolvePathsFromBase("", "MedMarketTest"); err == nil {
		t.Error("برای مسیر پایه خالی باید خطا برگردانده شود")
	}

	if _, err := ResolvePathsFromBase(t.TempDir(), "   "); err == nil {
		t.Error("برای نام برنامه خالی باید خطا برگردانده شود")
	}
}