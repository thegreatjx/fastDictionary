package main

import (
	"bytes"
	"encoding/json"
	"fastDictionary/internal/offline"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

type DailyStudyStat struct {
	NewDone    int `json:"new_done"`
	ReviewDone int `json:"review_done"`
}

type StudyPlan struct {
	ActiveBookID     string                    `json:"active_book_id"`
	DailyNewLimit    int                       `json:"daily_new_limit"`
	DailyReviewLimit int                       `json:"daily_review_limit"`
	AutoSpeak        bool                      `json:"auto_speak"`
	MasteredWords    map[string]int64          `json:"mastered_words,omitempty"`
	TodayDate        string                    `json:"today_date,omitempty"`
	TodayNewDone     int                       `json:"today_new_done,omitempty"`
	TodayReviewDone  int                       `json:"today_review_done,omitempty"`
	StreakDays       int                       `json:"streak_days,omitempty"`
	LastCheckInDate  string                    `json:"last_checkin_date,omitempty"`
	History          map[string]DailyStudyStat `json:"history,omitempty"`
}

func DefaultStudyPlan() StudyPlan {
	return StudyPlan{
		ActiveBookID:     "freq-b",
		DailyNewLimit:    20,
		DailyReviewLimit: 60,
		AutoSpeak:        true,
		MasteredWords:    map[string]int64{},
		History:          map[string]DailyStudyStat{},
	}
}

type StudyBookInfo struct {
	ID       string
	Title    string
	Desc     string
	Kind     string // "freq", "tag", "saved"
	Tag      string
	Start    int
	End      int
	EstTotal int
}

var AllStudyBooks = []StudyBookInfo{
	{ID: "freq-b", Title: "B 档 · 2001–3500", Desc: "唤醒四级核心高频词（已跳过简单词）", Kind: "freq", Start: 2000, End: 3500, EstTotal: 1500},
	{ID: "freq-c", Title: "C 档 · 3501–5500", Desc: "突破英文阅读与技术文档瓶颈", Kind: "freq", Start: 3500, End: 5500, EstTotal: 2000},
	{ID: "freq-d", Title: "D 档 · 5501–8000", Desc: "外刊与原版内容流利", Kind: "freq", Start: 5500, End: 8000, EstTotal: 2500},
	{ID: "saved-only", Title: "仅背划词生词本", Desc: "只复习平时查词与划词收藏的生词", Kind: "saved", EstTotal: 0},
	{ID: "tag-cet4", Title: "四级核心词书", Desc: "大学英语四级考纲词汇", Kind: "tag", Tag: "cet4", EstTotal: 3500},
	{ID: "tag-cet6", Title: "六级核心词书", Desc: "大学英语六级考纲词汇", Kind: "tag", Tag: "cet6", EstTotal: 2500},
	{ID: "tag-ky", Title: "考研核心词书", Desc: "研究生入学英语高频词", Kind: "tag", Tag: "ky", EstTotal: 4500},
	{ID: "tag-ielts", Title: "雅思核心词书", Desc: "IELTS 学术与阅读核心词", Kind: "tag", Tag: "ielts", EstTotal: 3500},
	{ID: "tag-toefl", Title: "托福核心词书", Desc: "TOEFL 核心词汇", Kind: "tag", Tag: "toefl", EstTotal: 4000},
}

func FindStudyBook(id string) StudyBookInfo {
	for _, b := range AllStudyBooks {
		if b.ID == id {
			return b
		}
	}
	return AllStudyBooks[0]
}

type StudyPlanStore struct {
	mu      sync.RWMutex
	saveMu  sync.Mutex
	path    string
	plan    StudyPlan
	version atomic.Uint64

	summaryMu       sync.Mutex
	summaryVer      uint64
	summaryVocabVer uint64
	summaryStore    *VocabularyStore
	summaryReady    bool
	summaryMin      int64
	summaryCache    TodaySummary
}

var (
	globalPlanStore *StudyPlanStore
	globalPlanOnce  sync.Once
)

func GetStudyPlanStore() *StudyPlanStore {
	globalPlanOnce.Do(func() {
		globalPlanStore = newStudyPlanStore(defaultStudyPlanPath())
	})
	return globalPlanStore
}

func defaultStudyPlanPath() string {
	if dir, err := mygo.App.Path(mygo.PathUserData); err == nil && dir != "" {
		return filepath.Join(dir, "study_plan.json")
	}
	return "study_plan.json"
}

func newStudyPlanStore(path string) *StudyPlanStore {
	s := &StudyPlanStore{
		path: path,
		plan: DefaultStudyPlan(),
	}
	s.load()
	return s
}

func (s *StudyPlanStore) load() {
	if s.path == "" {
		return
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	p := DefaultStudyPlan()
	if err := json.Unmarshal(data, &p); err != nil {
		log.Printf("fastDictionary: study_plan parse failed: %v", err)
		corruptPath := s.path + ".corrupt"
		if _, statErr := os.Stat(corruptPath); os.IsNotExist(statErr) {
			_ = os.WriteFile(corruptPath, data, 0o644)
		}
		if bak, bakErr := os.ReadFile(s.path + ".bak"); bakErr == nil && len(bak) > 0 {
			bak = bytes.TrimPrefix(bak, []byte{0xEF, 0xBB, 0xBF})
			p = DefaultStudyPlan()
			if json.Unmarshal(bak, &p) != nil {
				return
			}
			log.Printf("fastDictionary: recovered study_plan from %s.bak", s.path)
		} else {
			return
		}
	}
	if p.ActiveBookID == "" {
		p.ActiveBookID = "freq-b"
	}
	if p.DailyNewLimit <= 0 {
		p.DailyNewLimit = 20
	}
	if p.DailyReviewLimit < 0 {
		p.DailyReviewLimit = 60
	}
	if p.MasteredWords == nil {
		p.MasteredWords = map[string]int64{}
	}
	if p.History == nil {
		p.History = map[string]DailyStudyStat{}
	}
	s.plan = p
}

func cloneStudyPlan(p StudyPlan) StudyPlan {
	cp := p
	if p.MasteredWords != nil {
		cp.MasteredWords = make(map[string]int64, len(p.MasteredWords))
		for k, v := range p.MasteredWords {
			cp.MasteredWords[k] = v
		}
	}
	if p.History != nil {
		cp.History = make(map[string]DailyStudyStat, len(p.History))
		for k, v := range p.History {
			cp.History[k] = v
		}
	}
	return cp
}

func (s *StudyPlanStore) save() {
	if s.path == "" {
		return
	}
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	s.mu.RLock()
	snap := cloneStudyPlan(s.plan)
	path := s.path
	s.mu.RUnlock()

	data, err := json.MarshalIndent(snap, "", "  ")
	if err != nil {
		return
	}
	if err := atomicWriteFile(path, data, atomicWriteOptions{retries: 3, backup: true}); err != nil {
		log.Printf("fastDictionary: study_plan save failed: %v", err)
	}
}

func (s *StudyPlanStore) Version() uint64 {
	return s.version.Load()
}

func (s *StudyPlanStore) rollDayLocked(now time.Time) {
	today := now.Format("2006-01-02")
	if s.plan.TodayDate == today {
		return
	}
	if s.plan.TodayDate != "" && (s.plan.TodayNewDone > 0 || s.plan.TodayReviewDone > 0) {
		if s.plan.History == nil {
			s.plan.History = map[string]DailyStudyStat{}
		}
		s.plan.History[s.plan.TodayDate] = DailyStudyStat{
			NewDone:    s.plan.TodayNewDone,
			ReviewDone: s.plan.TodayReviewDone,
		}
	}
	s.plan.TodayDate = today
	s.plan.TodayNewDone = 0
	s.plan.TodayReviewDone = 0
	s.version.Add(1)
}

func (s *StudyPlanStore) Get(now time.Time) StudyPlan {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rollDayLocked(now)
	cp := s.plan
	cp.MasteredWords = nil
	cp.History = nil
	return cp
}

func (s *StudyPlanStore) Update(now time.Time, fn func(*StudyPlan)) {
	s.mu.Lock()
	s.rollDayLocked(now)
	fn(&s.plan)
	if s.plan.MasteredWords == nil {
		s.plan.MasteredWords = map[string]int64{}
	}
	s.version.Add(1)
	s.mu.Unlock()
	s.save()
}

func (s *StudyPlanStore) IsMastered(word string) bool {
	key := strings.ToLower(strings.TrimSpace(word))
	if key == "" {
		return false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	_, ok := s.plan.MasteredWords[key]
	return ok
}

func (s *StudyPlanStore) MasteredCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.plan.MasteredWords)
}

func (s *StudyPlanStore) MarkMastered(word string, now time.Time) bool {
	key := strings.ToLower(strings.TrimSpace(word))
	if key == "" {
		return false
	}
	s.mu.Lock()
	s.rollDayLocked(now)
	if s.plan.MasteredWords == nil {
		s.plan.MasteredWords = map[string]int64{}
	}
	if _, exists := s.plan.MasteredWords[key]; exists {
		s.mu.Unlock()
		return false
	}
	s.plan.MasteredWords[key] = now.Unix()
	s.version.Add(1)
	s.mu.Unlock()
	s.save()
	return true
}

func (s *StudyPlanStore) UnmarkMastered(word string) bool {
	key := strings.ToLower(strings.TrimSpace(word))
	if key == "" {
		return false
	}
	s.mu.Lock()
	if _, exists := s.plan.MasteredWords[key]; !exists {
		s.mu.Unlock()
		return false
	}
	delete(s.plan.MasteredWords, key)
	s.version.Add(1)
	s.mu.Unlock()
	s.save()
	return true
}

type checkInSnapshot struct {
	StreakDays      int
	LastCheckInDate string
}

func (s *StudyPlanStore) RecordDone(isNew bool, now time.Time) checkInSnapshot {
	s.mu.Lock()
	s.rollDayLocked(now)
	prev := checkInSnapshot{
		StreakDays:      s.plan.StreakDays,
		LastCheckInDate: s.plan.LastCheckInDate,
	}
	if isNew {
		s.plan.TodayNewDone++
	} else {
		s.plan.TodayReviewDone++
	}
	today := now.Format("2006-01-02")
	if s.plan.LastCheckInDate != today {
		yesterday := now.AddDate(0, 0, -1).Format("2006-01-02")
		if s.plan.LastCheckInDate == yesterday {
			s.plan.StreakDays++
		} else {
			s.plan.StreakDays = 1
		}
		s.plan.LastCheckInDate = today
	}
	s.version.Add(1)
	s.mu.Unlock()
	s.save()
	return prev
}

func (s *StudyPlanStore) UndoRecordDone(isNew bool, now time.Time, prevCheckIn ...checkInSnapshot) {
	s.mu.Lock()
	s.rollDayLocked(now)
	if isNew && s.plan.TodayNewDone > 0 {
		s.plan.TodayNewDone--
	} else if !isNew && s.plan.TodayReviewDone > 0 {
		s.plan.TodayReviewDone--
	}
	if s.plan.TodayNewDone == 0 && s.plan.TodayReviewDone == 0 && len(prevCheckIn) > 0 {
		s.plan.StreakDays = prevCheckIn[0].StreakDays
		s.plan.LastCheckInDate = prevCheckIn[0].LastCheckInDate
	}
	s.version.Add(1)
	s.mu.Unlock()
	s.save()
}

type TodaySummary struct {
	Book             StudyBookInfo
	RemainingNew     int
	RemainingReview  int
	TodayNewDone     int
	TodayReviewDone  int
	DailyNewLimit    int
	DailyReviewLimit int
	StreakDays       int
	MasteredTotal    int
	BookLearnedCount int
	BookTotalCount   int
	EstDaysRemaining int
	VocabTotalCount  int
}

func (s *StudyPlanStore) TodaySummaryCached(store *VocabularyStore, now time.Time) TodaySummary {
	pVer := s.Version()
	vVer := store.Version()
	dictReady := offline.Ready()
	minBucket := now.Unix() / 60

	s.summaryMu.Lock()
	if s.summaryStore == store && s.summaryReady == dictReady &&
		s.summaryVer == pVer && s.summaryVocabVer == vVer && s.summaryMin == minBucket {
		out := s.summaryCache
		s.summaryMu.Unlock()
		return out
	}
	s.summaryMu.Unlock()

	out := s.computeTodaySummary(store, now)
	s.summaryMu.Lock()
	if s.Version() == pVer && store.Version() == vVer && offline.Ready() == dictReady {
		s.summaryStore = store
		s.summaryReady = dictReady
		s.summaryVer = pVer
		s.summaryVocabVer = vVer
		s.summaryMin = minBucket
		s.summaryCache = out
	}
	s.summaryMu.Unlock()
	return out
}

func (s *StudyPlanStore) computeTodaySummary(store *VocabularyStore, now time.Time) TodaySummary {
	s.mu.Lock()
	s.rollDayLocked(now)
	plan := s.plan
	mastered := make(map[string]struct{}, len(s.plan.MasteredWords))
	for k := range s.plan.MasteredWords {
		mastered[k] = struct{}{}
	}
	s.mu.Unlock()

	book := FindStudyBook(plan.ActiveBookID)
	entries := store.List()
	knownTerms := make(map[string]struct{}, len(entries))
	dueReview := 0
	unseenSaved := 0
	for _, e := range entries {
		key := strings.ToLower(strings.TrimSpace(e.Term))
		if key == "" {
			continue
		}
		knownTerms[key] = struct{}{}
		if _, isM := mastered[key]; isM {
			continue
		}
		if !reviewable(e) {
			continue
		}
		if e.ReviewCount == 0 {
			unseenSaved++
		} else if e.reviewDue(now) {
			dueReview++
		}
	}

	remReview := dueReview
	if plan.DailyReviewLimit > 0 {
		leftRevQuota := plan.DailyReviewLimit - plan.TodayReviewDone
		if leftRevQuota < 0 {
			leftRevQuota = 0
		}
		if remReview > leftRevQuota {
			remReview = leftRevQuota
		}
	}

	leftNewQuota := plan.DailyNewLimit - plan.TodayNewDone
	if leftNewQuota < 0 {
		leftNewQuota = 0
	}

	bookLearned := 0
	bookTotal := book.EstTotal
	bookAvailableNew := 0

	switch book.Kind {
	case "freq":
		words := offline.FreqBandWords(book.Start, book.End)
		bookTotal = len(words)
		for _, w := range words {
			_, inM := mastered[w]
			_, inK := knownTerms[w]
			if inM || inK {
				bookLearned++
			} else {
				bookAvailableNew++
			}
		}
	case "saved":
		bookTotal = len(entries)
		bookLearned = len(entries) - unseenSaved
		bookAvailableNew = 0
	case "tag":
		if offline.Ready() {
			total := 0
			learned := 0
			avail := 0
			offline.ScanWordsByTag(book.Tag, func(e offline.Entry) bool {
				key := strings.ToLower(strings.TrimSpace(e.Word))
				if key == "" {
					return true
				}
				total++
				_, inM := mastered[key]
				_, inK := knownTerms[key]
				if inM || inK {
					learned++
				} else {
					avail++
				}
				return true
			})
			if total > 0 {
				bookTotal = total
				bookLearned = learned
				bookAvailableNew = avail
			}
		} else {
			bookAvailableNew = leftNewQuota
		}
	}

	totalNewPool := unseenSaved + bookAvailableNew
	remNew := totalNewPool
	if remNew > leftNewQuota {
		remNew = leftNewQuota
	}

	estDays := 0
	if bookTotal > bookLearned && plan.DailyNewLimit > 0 {
		remBook := bookTotal - bookLearned
		estDays = (remBook + plan.DailyNewLimit - 1) / plan.DailyNewLimit
	}

	return TodaySummary{
		Book:             book,
		RemainingNew:     remNew,
		RemainingReview:  remReview,
		TodayNewDone:     plan.TodayNewDone,
		TodayReviewDone:  plan.TodayReviewDone,
		DailyNewLimit:    plan.DailyNewLimit,
		DailyReviewLimit: plan.DailyReviewLimit,
		StreakDays:       plan.StreakDays,
		MasteredTotal:    len(mastered),
		BookLearnedCount: bookLearned,
		BookTotalCount:   bookTotal,
		EstDaysRemaining: estDays,
		VocabTotalCount:  len(entries),
	}
}

type PlannedCard struct {
	Word       string
	Phonetic   string
	Definition string
	Context    string
	MemoryTips string
	EntryID    string // non-empty if already in VocabularyStore
	SourceTag  string // e.g. "划词收藏" or "B 档 · #2105"
	IsNew      bool
	Entry      VocabularyEntry
}

func (s *StudyPlanStore) BuildTodayQueue(store *VocabularyStore, now time.Time) []PlannedCard {
	s.mu.Lock()
	s.rollDayLocked(now)
	plan := s.plan
	mastered := make(map[string]struct{}, len(s.plan.MasteredWords))
	for k := range s.plan.MasteredWords {
		mastered[k] = struct{}{}
	}
	s.mu.Unlock()

	book := FindStudyBook(plan.ActiveBookID)
	dueEntries := store.DueEntries(now)
	allEntries := store.List()

	var reviewCards []PlannedCard
	var unseenSavedCards []PlannedCard
	knownTerms := make(map[string]struct{}, len(allEntries))
	for _, e := range allEntries {
		key := strings.ToLower(strings.TrimSpace(e.Term))
		if key == "" {
			continue
		}
		knownTerms[key] = struct{}{}
		if _, isM := mastered[key]; isM {
			continue
		}
		if e.ReviewCount == 0 && reviewable(e) {
			tag := e.Difficulty
			if tag == "" {
				tag = "划词收藏"
			}
			unseenSavedCards = append(unseenSavedCards, PlannedCard{
				Word:       e.Term,
				Phonetic:   e.Phonetic,
				Definition: e.Definition,
				Context:    e.Context,
				MemoryTips: e.MemoryTips,
				EntryID:    e.ID,
				SourceTag:  tag,
				IsNew:      true,
				Entry:      e,
			})
		}
	}

	for _, e := range dueEntries {
		if e.ReviewCount == 0 {
			continue
		}
		key := strings.ToLower(strings.TrimSpace(e.Term))
		if _, isM := mastered[key]; isM {
			continue
		}
		tag := e.Difficulty
		if tag == "" {
			tag = "生词本"
		}
		reviewCards = append(reviewCards, PlannedCard{
			Word:       e.Term,
			Phonetic:   e.Phonetic,
			Definition: e.Definition,
			Context:    e.Context,
			MemoryTips: e.MemoryTips,
			EntryID:    e.ID,
			SourceTag:  tag,
			IsNew:      false,
			Entry:      e,
		})
	}

	if plan.DailyReviewLimit > 0 {
		leftRev := plan.DailyReviewLimit - plan.TodayReviewDone
		if leftRev < 0 {
			leftRev = 0
		}
		if len(reviewCards) > leftRev {
			reviewCards = reviewCards[:leftRev]
		}
	}

	leftNew := plan.DailyNewLimit - plan.TodayNewDone
	if leftNew < 0 {
		leftNew = 0
	}

	newCards := make([]PlannedCard, 0, leftNew)
	for _, c := range unseenSavedCards {
		if len(newCards) >= leftNew {
			break
		}
		newCards = append(newCards, c)
	}

	if len(newCards) < leftNew && offline.Ready() {
		switch book.Kind {
		case "freq":
			words := offline.FreqBandWords(book.Start, book.End)
			for idx, w := range words {
				if len(newCards) >= leftNew {
					break
				}
				if _, isM := mastered[w]; isM {
					continue
				}
				if _, isK := knownTerms[w]; isK {
					continue
				}
				e, ok := offline.Lookup(w)
				if !ok {
					continue
				}
				newCards = append(newCards, PlannedCard{
					Word:       e.Word,
					Phonetic:   e.Phonetic,
					Definition: strings.Join(e.Explains(), "；"),
					SourceTag:  book.Title,
					IsNew:      true,
					Entry: VocabularyEntry{
						Term:       e.Word,
						Phonetic:   e.Phonetic,
						Definition: strings.Join(e.Explains(), "；"),
						Difficulty: book.Title,
						Source:     "book:" + book.ID,
					},
				})
				_ = idx
			}
		case "tag":
			offline.ScanWordsByTag(book.Tag, func(e offline.Entry) bool {
				if len(newCards) >= leftNew {
					return false
				}
				key := strings.ToLower(strings.TrimSpace(e.Word))
				if _, isM := mastered[key]; isM {
					return true
				}
				if _, isK := knownTerms[key]; isK {
					return true
				}
				newCards = append(newCards, PlannedCard{
					Word:       e.Word,
					Phonetic:   e.Phonetic,
					Definition: strings.Join(e.Explains(), "；"),
					SourceTag:  book.Title,
					IsNew:      true,
					Entry: VocabularyEntry{
						Term:       e.Word,
						Phonetic:   e.Phonetic,
						Definition: strings.Join(e.Explains(), "；"),
						Difficulty: book.Title,
						Source:     "book:" + book.ID,
					},
				})
				return true
			})
		}
	}

	// Reviews first (prevent backlog), then new words.
	out := make([]PlannedCard, 0, len(reviewCards)+len(newCards))
	out = append(out, reviewCards...)
	out = append(out, newCards...)
	return out
}

type ScreenWordItem struct {
	Word       string
	Phonetic   string
	Definition string
}

func (s *StudyPlanStore) NextScreenBatch(store *VocabularyStore, limit int, exclude ...map[string]struct{}) []ScreenWordItem {
	if limit <= 0 {
		limit = 30
	}
	var seen map[string]struct{}
	if len(exclude) > 0 {
		seen = exclude[0]
	}
	s.mu.RLock()
	book := FindStudyBook(s.plan.ActiveBookID)
	mastered := make(map[string]struct{}, len(s.plan.MasteredWords))
	for k := range s.plan.MasteredWords {
		mastered[k] = struct{}{}
	}
	s.mu.RUnlock()

	known := make(map[string]struct{})
	for _, e := range store.List() {
		known[strings.ToLower(strings.TrimSpace(e.Term))] = struct{}{}
	}

	out := make([]ScreenWordItem, 0, limit)
	if !offline.Ready() {
		return out
	}

	switch book.Kind {
	case "freq":
		for _, w := range offline.FreqBandWords(book.Start, book.End) {
			if len(out) >= limit {
				break
			}
			if _, ok := mastered[w]; ok {
				continue
			}
			if _, ok := known[w]; ok {
				continue
			}
			if _, ok := seen[w]; ok {
				continue
			}
			e, ok := offline.LookupIfReady(w)
			if !ok {
				continue
			}
			out = append(out, ScreenWordItem{
				Word:       e.Word,
				Phonetic:   e.Phonetic,
				Definition: strings.Join(e.Explains(), "；"),
			})
		}
	case "tag":
		offline.ScanWordsByTag(book.Tag, func(e offline.Entry) bool {
			if len(out) >= limit {
				return false
			}
			key := strings.ToLower(strings.TrimSpace(e.Word))
			if _, ok := mastered[key]; ok {
				return true
			}
			if _, ok := known[key]; ok {
				return true
			}
			if _, ok := seen[key]; ok {
				return true
			}
			out = append(out, ScreenWordItem{
				Word:       e.Word,
				Phonetic:   e.Phonetic,
				Definition: strings.Join(e.Explains(), "；"),
			})
			return true
		})
	}
	return out
}

func CountBookEntries(store *VocabularyStore) int {
	n := 0
	for _, e := range store.List() {
		if strings.HasPrefix(e.Source, "book:") ||
			strings.HasSuffix(e.Difficulty, "词书") ||
			strings.HasPrefix(e.Difficulty, "B 档") ||
			strings.HasPrefix(e.Difficulty, "C 档") ||
			strings.HasPrefix(e.Difficulty, "D 档") {
			n++
		}
	}
	return n
}

func ClearBookEntriesKeepManual(store *VocabularyStore) int {
	entries := store.List()
	var removeIDs []string
	for _, e := range entries {
		isBook := strings.HasPrefix(e.Source, "book:") ||
			strings.HasSuffix(e.Difficulty, "词书") ||
			strings.HasPrefix(e.Difficulty, "B 档") ||
			strings.HasPrefix(e.Difficulty, "C 档") ||
			strings.HasPrefix(e.Difficulty, "D 档")
		if isBook {
			removeIDs = append(removeIDs, e.ID)
		}
	}
	if len(removeIDs) == 0 {
		return 0
	}
	return store.RemoveIDs(removeIDs)
}
