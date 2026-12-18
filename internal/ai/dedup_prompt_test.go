package ai

import (
	"strings"
	"testing"
)

func TestDedupPrompt_BuildsSideBySideAndParsesDecisions(t *testing.T) {
	prompt := BuildDedupUserPrompt([]DedupCandidatePromptInput{
		{
			CandidateID:     11,
			SimilarityScore: 0.91,
			MatchReason:     "شباهت نام و برند",
			ProductA:        DedupProductSnapshot{ID: 1, Name: "فشارسنج بازویی امرن M3", Brand: "Omron", SourcesCount: 2},
			ProductB:        DedupProductSnapshot{ID: 2, Name: "دستگاه فشارسنج بازویی Omron M3", Brand: "Omron", SourcesCount: 1},
		},
	})

	if !strings.Contains(prompt, "candidate_id: 11") || !strings.Contains(prompt, "Omron M3") {
		t.Fatal("پرامپت مقایسه جفت محصولات ناقص است")
	}

	raw := `{"decisions":[{"candidate_id":11,"action":"merge","keep":"A","confidence":96,"reason":"یکسان"},{"candidate_id":"12","action":"reject","keep":"B","confidence":0.95,"reason":"تفاوت سایز"}]}`
	parsed, err := ParseDedupResponse(raw)
	if err != nil {
		t.Fatalf("خطا در پارس پاسخ داوری ادغام: %v", err)
	}
	if len(parsed) != 2 {
		t.Fatalf("تعداد تصمیم‌های پارس‌شده باید ۲ باشد: %d", len(parsed))
	}
	if parsed[0].CandidateID != 11 || parsed[0].Action != "merge" || parsed[0].Keep != "A" || parsed[0].Confidence != 96 {
		t.Fatalf("تصمیم اول نادرست پارس شد: %+v", parsed[0])
	}
	if parsed[1].CandidateID != 12 || parsed[1].Action != "reject" || parsed[1].Confidence != 95 {
		t.Fatalf("تصمیم دوم نادرست پارس شد: %+v", parsed[1])
	}
}