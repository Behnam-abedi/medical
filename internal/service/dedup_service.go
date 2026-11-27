package service

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
	"unicode"

	"medmarket-intelligence/internal/domain/product"
	"medmarket-intelligence/internal/utils/textutil"
)

// نگاشت عبارت‌های هم‌معنی رایج در تجهیزات پزشکی ایران به مفهوم استاندارد واحد.
var medicalConceptReplacer = strings.NewReplacer(
	"اندازه گیری فشار خون", "فشارسنج",
	"اندازه گیری فشارخون", "فشارسنج",
	"سنجش فشار خون", "فشارسنج",
	"فشار خون", "فشارسنج",
	"فشارخون", "فشارسنج",
	"فشار سنج", "فشارسنج",
	"اندازه گیری قند خون", "گلوکومتر",
	"تست قند خون", "گلوکومتر",
	"قند خون", "گلوکومتر",
	"قندخون", "گلوکومتر",
	"پالس اکسیمتر", "اکسیمتر",
	"پالس اکسی متر", "اکسیمتر",
	"اکسی متر", "اکسیمتر",
	"تب سنج", "دماسنج",
	"ترمومتر", "دماسنج",
	"صندلی چرخدار", "ویلچر",
	"رطوبت ساز", "بخور",
	"گوشی پزشکی", "استتوسکوپ",
	"گوشی معاینه", "استتوسکوپ",
	"اکسیژن ساز", "اکسیژنساز",
	"تشک مواج", "تشکمواج",
	"یورین باتل", "یورینباتل",
	"چراغ معاینه", "چراغمعاینه",
	"تخت معاینه", "تختمعاینه",
)

var persianMedicalStopwords = map[string]struct{}{
	"دستگاه":  {},
	"تجهیزات": {},
	"لوازم":   {},
	"پزشکی":   {},
	"مدل":     {},
	"مارک":    {},
	"برند":    {},
	"سایز":    {},
	"شماره":   {},
	"بسته":    {},
	"عددی":    {},
	"عدد":     {},
	"طرح":     {},
	"نوع":     {},
	"با":      {},
	"از":      {},
	"در":      {},
	"به":      {},
	"برای":    {},
	"و":       {},
	"یا":      {},
	"همراه":   {},
	"دارای":   {},
}

type preparedProduct struct {
	id         int64
	brandNorm  string
	canonical  string
	tokens     map[string]struct{}
	bigrams    map[string]struct{}
	tokenSlice []string
}

// DedupService موتور شناسایی محصولات مشکوک به تشابه معنایی است (هرگز ادغام خودکار انجام نمی‌دهد).
type DedupService struct {
	repo product.DedupRepository
}

// NewDedupService نمونه جدید سرویس تشابه‌یابی را می‌سازد.
func NewDedupService(repo product.DedupRepository) *DedupService {
	return &DedupService{repo: repo}
}

// ScanDuplicates محصولات فعال را با شاخص معکوس (Inverted Index) اسکن کرده و پیشنهادها را ذخیره می‌کند.
func (s *DedupService) ScanDuplicates(ctx context.Context, opts product.DedupScanOptions) (product.DedupScanResult, error) {
	started := time.Now()

	minSim := opts.MinSimilarity
	if minSim < 0.40 || minSim > 0.99 {
		minSim = 0.62
	}
	maxCandidates := opts.MaxCandidates
	if maxCandidates <= 0 || maxCandidates > 2000 {
		maxCandidates = 400
	}

	activeProducts, err := s.repo.ListActiveForScan(ctx)
	if err != nil {
		return product.DedupScanResult{}, err
	}

	prepared := make([]preparedProduct, 0, len(activeProducts))
	invertedIndex := make(map[string][]int, len(activeProducts)*2)

	for _, p := range activeProducts {
		pp := prepareProductForMatch(p)
		if len(pp.tokens) == 0 {
			continue
		}
		idx := len(prepared)
		prepared = append(prepared, pp)
		for _, tok := range pp.tokenSlice {
			invertedIndex[tok] = append(invertedIndex[tok], idx)
		}
	}

	// سقف فراوانی توکن در مرحله کاندیدسازی برای جلوگیری از انفجار مقایسه‌ها در بانک ۱۱ تا ۱۰۰ هزار محصولی.
	maxBucketSize := 240
	if len(prepared) < 1000 {
		maxBucketSize = 500
	}

	seenPairs := make(map[uint64]struct{}, 4096)
	detected := make([]product.DetectedCandidate, 0, 256)

	for tok, indices := range invertedIndex {
		if len(indices) < 2 || len(indices) > maxBucketSize {
			continue
		}
		if len([]rune(tok)) < 2 {
			continue
		}

		for i := 0; i < len(indices); i++ {
			idxA := indices[i]
			pA := prepared[idxA]
			for j := i + 1; j < len(indices); j++ {
				idxB := indices[j]
				if idxA == idxB {
					continue
				}

				a, b := idxA, idxB
				if a > b {
					a, b = b, a
				}
				pairKey := (uint64(a) << 32) | uint64(b)
				if _, exists := seenPairs[pairKey]; exists {
					continue
				}
				seenPairs[pairKey] = struct{}{}

				pB := prepared[idxB]
				score, reason := computeSimilarity(pA, pB)
				if score >= minSim {
					detected = append(detected, product.DetectedCandidate{
						ProductAID:      pA.id,
						ProductBID:      pB.id,
						SimilarityScore: math.Round(score*1000) / 1000,
						MatchReason:     reason,
					})
				}
			}
		}
	}

	sort.Slice(detected, func(i, j int) bool {
		if detected[i].SimilarityScore == detected[j].SimilarityScore {
			return detected[i].ProductAID < detected[j].ProductAID
		}
		return detected[i].SimilarityScore > detected[j].SimilarityScore
	})

	totalMatched := len(detected)
	if len(detected) > maxCandidates {
		detected = detected[:maxCandidates]
	}

	saved, err := s.repo.SaveCandidates(ctx, detected)
	if err != nil {
		return product.DedupScanResult{}, err
	}

	pendingTotal, err := s.repo.CountPendingCandidates(ctx)
	if err != nil {
		return product.DedupScanResult{}, err
	}

	return product.DedupScanResult{
		ScannedProducts: len(activeProducts),
		MatchedPairs:    totalMatched,
		SavedOrUpdated:  saved,
		PendingTotal:    pendingTotal,
		DurationMs:      time.Since(started).Milliseconds(),
	}, nil
}

func prepareProductForMatch(p product.ScanProductLite) preparedProduct {
	base := p.NormalizedName
	if base == "" {
		base = textutil.NormalizePersian(p.Name)
	}

	canonical := medicalConceptReplacer.Replace(base)
	canonical = strings.Map(func(r rune) rune {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsSpace(r) {
			return r
		}
		return ' '
	}, canonical)

	fields := strings.Fields(canonical)
	tokens := make(map[string]struct{}, len(fields))
	tokenSlice := make([]string, 0, len(fields))

	for _, f := range fields {
		if _, isStop := persianMedicalStopwords[f]; isStop {
			continue
		}
		if len([]rune(f)) < 2 {
			continue
		}
		if _, dup := tokens[f]; !dup {
			tokens[f] = struct{}{}
			tokenSlice = append(tokenSlice, f)
		}
	}

	// اگر همه کلمات جزو Stopwords بودند، کلمات اصلی را حفظ می‌کنیم تا محصول جا نماند.
	if len(tokens) == 0 {
		for _, f := range fields {
			if _, dup := tokens[f]; !dup {
				tokens[f] = struct{}{}
				tokenSlice = append(tokenSlice, f)
			}
		}
	}

	compactCanonical := strings.Join(tokenSlice, " ")
	return preparedProduct{
		id:         p.ID,
		brandNorm:  textutil.NormalizePersian(p.Brand),
		canonical:  compactCanonical,
		tokens:     tokens,
		bigrams:    charBigrams(compactCanonical),
		tokenSlice: tokenSlice,
	}
}

func computeSimilarity(a, b preparedProduct) (float64, string) {
	if a.canonical != "" && a.canonical == b.canonical {
		return 1.0, "تطابق کامل نام نرمال‌شده و مفهوم پزشکی"
	}

	sharedTokens := make([]string, 0, 4)
	for tok := range a.tokens {
		if _, ok := b.tokens[tok]; ok {
			sharedTokens = append(sharedTokens, tok)
		}
	}
	if len(sharedTokens) == 0 {
		return 0, ""
	}

	unionCount := len(a.tokens) + len(b.tokens) - len(sharedTokens)
	jaccard := float64(len(sharedTokens)) / float64(unionCount)

	minLen := len(a.tokens)
	if len(b.tokens) < minLen {
		minLen = len(b.tokens)
	}
	overlap := float64(len(sharedTokens)) / float64(minLen)
	dice := diceSimilarity(a.bigrams, b.bigrams)

	score := 0.45*jaccard + 0.25*overlap + 0.30*dice

	brandNote := ""
	if a.brandNorm != "" && b.brandNorm != "" {
		if a.brandNorm == b.brandNorm {
			score = math.Min(1.0, score+0.07)
			brandNote = " + برند یکسان"
		} else {
			score = math.Max(0.0, score-0.08)
		}
	}

	sort.Strings(sharedTokens)
	if len(sharedTokens) > 4 {
		sharedTokens = sharedTokens[:4]
	}

	reason := fmt.Sprintf("اشتراک مفهومی/واژگانی: «%s»%s", strings.Join(sharedTokens, "، "), brandNote)
	return score, reason
}

func charBigrams(s string) map[string]struct{} {
	runes := []rune(strings.ReplaceAll(s, " ", ""))
	out := make(map[string]struct{}, len(runes))
	if len(runes) < 2 {
		if len(runes) == 1 {
			out[string(runes)] = struct{}{}
		}
		return out
	}
	for i := 0; i < len(runes)-1; i++ {
		out[string(runes[i:i+2])] = struct{}{}
	}
	return out
}

func diceSimilarity(a, b map[string]struct{}) float64 {
	if len(a) == 0 || len(b) == 0 {
		return 0
	}
	inter := 0
	for k := range a {
		if _, ok := b[k]; ok {
			inter++
		}
	}
	return (2.0 * float64(inter)) / float64(len(a)+len(b))
}