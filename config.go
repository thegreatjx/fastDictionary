package main

import (
	"bytes"
	"encoding/json"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
)

type CustomActionConfig struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Enabled      bool     `json:"enabled"`
	Icon         string   `json:"icon"`
	ProviderID   string   `json:"provider_id"`
	Model        string   `json:"model"`
	SystemPrompt string   `json:"system_prompt"`
	Prompt       string   `json:"prompt"`
	OutputSchema []string `json:"output_schema"`
}

type aiProviderSettings struct {
	URL   string `json:"url,omitempty"`
	Model string `json:"model,omitempty"`
}

// Config 零值无效；用 DefaultConfig 并补齐缺失字段。
type Config struct {
	HotkeySelection  string `json:"hotkey_selection"`
	HotkeyInput      string `json:"hotkey_input"`
	HotkeyScreenshot string `json:"hotkey_screenshot"`
	OCRLang          string `json:"ocr_lang"`
	OCRMode          string `json:"ocr_mode"`

	EngineMode    string `json:"engine_mode"`
	TargetLang    string `json:"target_lang"`
	SecondLang    string `json:"second_lang"`
	ShowEngineTag bool   `json:"show_engine_tag"`
	LayoutMode    string `json:"layout_mode"`
	ProxyMode     string `json:"proxy_mode,omitempty"`
	ProxyURL      string `json:"proxy_url,omitempty"`

	SelectionTrigger   string   `json:"selection_trigger"`
	SelectionCapture   string   `json:"selection_capture"`
	SelectionBlocklist []string `json:"selection_blocklist"`

	DictEnabled   bool   `json:"dict_enabled"`
	AutoPronounce string `json:"auto_pronounce"`
	AudioVolume   int    `json:"audio_volume"`
	TTSMode       string `json:"tts_mode,omitempty"`
	TTSURL        string `json:"tts_url,omitempty"`
	TTSModel      string `json:"tts_model,omitempty"`
	TTSVoice      string `json:"tts_voice,omitempty"`
	TTSKey        string `json:"-"`
	TTSKeyEnc     string `json:"tts_key_enc,omitempty"`

	AIEnabled  bool   `json:"ai_enabled"`
	AIProvider string `json:"ai_provider"`
	AIURL      string `json:"ai_url"`
	AIModel    string `json:"ai_model"`
	// AIKey 只在内存；落盘前 seal 成 DPAPI blob。
	AIKey                string                        `json:"-"`
	AIKeyEnc             string                        `json:"ai_key_enc,omitempty"`
	AIKeyEncByProvider   map[string]string             `json:"ai_key_enc_by_provider,omitempty"`
	AISettingsByProvider map[string]aiProviderSettings `json:"ai_settings_by_provider,omitempty"`
	AIVision             bool                          `json:"ai_vision"`
	AIEffort             string                        `json:"ai_effort"`

	CloseOnBlur        bool                 `json:"close_on_blur"`
	AlwaysOnTop        bool                 `json:"always_on_top"`
	PopupShowWriting   bool                 `json:"popup_show_writing,omitempty"`
	PopupWidth         float32              `json:"popup_width"`
	AccentTheme        string               `json:"accent_theme"`
	LogSelectionText   bool                 `json:"log_selection_text"`
	ShowNotes          bool                 `json:"show_notes"`
	DismissedNoteWords []string             `json:"dismissed_note_words"`
	WindowOpacity      float64              `json:"window_opacity"`
	AIMode             string               `json:"ai_mode"`
	CustomActions      []CustomActionConfig `json:"custom_actions"`
	NotesMigrated      int                  `json:"notes_migrated"`

	AIModeIsChoice bool `json:"ai_mode_is_choice"`

	MainWinW      int  `json:"main_win_w,omitempty"`
	MainWinH      int  `json:"main_win_h,omitempty"`
	MainWinX      int  `json:"main_win_x,omitempty"`
	MainWinY      int  `json:"main_win_y,omitempty"`
	MainWinHasPos bool `json:"main_win_has_pos,omitempty"`

	Onboarded           bool `json:"onboarded"`
	aiKeyDecryptFailed  bool `json:"-"`
	ttsKeyDecryptFailed bool `json:"-"`
}

func (c Config) IsMagpie() bool {
	return normalizeAIProvider(c.AIProvider) == "magpie"
}

func (c Config) AIVisionAllowed() bool {
	return c.IsMagpie() || c.AIVision
}

func (c Config) AISetupProblem() string {
	if !c.AIEnabled {
		return "AI 精翻未启用"
	}
	if c.IsMagpie() {
		return ""
	}
	preset := aiPresetForConfig(c)
	if strings.TrimSpace(c.AIURL) == "" {
		if preset.ID == "custom" {
			return "还没设置模型服务"
		}
		return "还没填 API 地址"
	}
	if preset.NeedsKey && preset.ID != "custom" && normalizeAPIKey(c.AIKey) == "" {
		return "还没填 API Key"
	}
	if strings.TrimSpace(c.AIModel) == "" {
		return "还没选模型"
	}
	return ""
}

func applyFirstRunAIDefaults(c *Config) {
	c.AIProvider = "custom"
	c.AIURL = ""
	c.AIModel = ""
}

func (c Config) AIReasoningEffortFor(model string) string {
	if !c.IsMagpie() {
		return ""
	}
	return ResolveEffort(c.AIEffort, model)
}

func (c Config) AIConn(model string) aiConn {
	provider := normalizeAIProvider(c.AIProvider)
	key := normalizeAPIKey(c.AIKey)
	if preset, ok := aiPresetByID(provider); ok && !preset.NeedsKey {
		key = ""
	}
	return aiConn{
		Provider: provider,
		Endpoint: c.AIURL,
		Model:    model,
		Key:      key,
		Vision:   c.AIVisionAllowed(),
	}
}

func (c *Config) SetAIKey(raw string) {
	c.AIKey = normalizeAPIKey(raw)
	c.aiKeyDecryptFailed = false
}

func (c *Config) ClearAIKey() {
	c.AIKey = ""
	c.AIKeyEnc = ""
	c.aiKeyDecryptFailed = false
}

func (c *Config) SetTTSKey(raw string) {
	c.TTSKey = normalizeAPIKey(raw)
	c.ttsKeyDecryptFailed = false
}

func (c *Config) sealAIKey() error {
	provider := normalizeAIProvider(c.AIProvider)
	if c.AIKey == "" {
		if !c.aiKeyDecryptFailed {
			c.AIKeyEnc = ""
			c.setProviderKeyEnc(provider, "")
		}
	} else {
		enc, err := protectSecret(c.AIKey)
		if err != nil {
			return err
		}
		c.aiKeyDecryptFailed = false
		c.AIKeyEnc = enc
		c.setProviderKeyEnc(provider, enc)
	}
	if c.TTSKey == "" {
		if !c.ttsKeyDecryptFailed {
			c.TTSKeyEnc = ""
		}
	} else {
		enc, err := protectSecret(c.TTSKey)
		if err != nil {
			return err
		}
		c.ttsKeyDecryptFailed = false
		c.TTSKeyEnc = enc
	}
	return nil
}

func (c *Config) setProviderKeyEnc(provider, enc string) {
	provider = normalizeAIProvider(provider)
	if c.AIKeyEncByProvider == nil {
		c.AIKeyEncByProvider = make(map[string]string)
	}
	if enc == "" {
		delete(c.AIKeyEncByProvider, provider)
		return
	}
	c.AIKeyEncByProvider[provider] = enc
}

func (c *Config) providerKeyEnc(provider string) string {
	if c.AIKeyEncByProvider == nil {
		return ""
	}
	return c.AIKeyEncByProvider[normalizeAIProvider(provider)]
}

func (c *Config) rememberAISettingsFor(provider string) {
	provider = normalizeAIProvider(provider)
	if c.AISettingsByProvider == nil {
		c.AISettingsByProvider = make(map[string]aiProviderSettings)
	}
	if strings.TrimSpace(c.AIURL) == "" && strings.TrimSpace(c.AIModel) == "" {
		delete(c.AISettingsByProvider, provider)
		return
	}
	c.AISettingsByProvider[provider] = aiProviderSettings{
		URL:   c.AIURL,
		Model: c.AIModel,
	}
}

func (c *Config) restoreAISettingsFor(provider string) (aiProviderSettings, bool) {
	if c.AISettingsByProvider == nil {
		return aiProviderSettings{}, false
	}
	settings, ok := c.AISettingsByProvider[normalizeAIProvider(provider)]
	return settings, ok
}

func (c *Config) restoreAIKeyFor(provider string) error {
	provider = normalizeAIProvider(provider)
	blob := c.providerKeyEnc(provider)
	if blob == "" {
		c.AIKey = ""
		c.AIKeyEnc = ""
		c.aiKeyDecryptFailed = false
		return nil
	}
	key, err := unprotectSecret(blob)
	if err != nil {
		c.AIKey = ""
		c.AIKeyEnc = blob
		c.aiKeyDecryptFailed = true
		return err
	}
	c.AIKey = key
	c.AIKeyEnc = blob
	c.aiKeyDecryptFailed = false
	return nil
}

func normalizeAIProviderConfig(cfg *Config, raw []byte) {
	var stored struct {
		Provider *string `json:"ai_provider"`
		URL      string  `json:"ai_url"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		cfg.AIProvider = "magpie"
		return
	}
	if stored.Provider == nil || strings.TrimSpace(*stored.Provider) == "" {
		if stored.URL == "" || isMagpieEndpoint(stored.URL) {
			cfg.AIProvider = "magpie"
		} else {
			cfg.AIProvider = "custom"
		}
		return
	}
	cfg.AIProvider = normalizeAIProvider(*stored.Provider)
}

func (c Config) InitialAIMode() (popupMode, bool) {
	if !c.AIEnabled || !c.AIModeIsChoice {
		return modeTranslate, false
	}
	switch c.AIMode {
	case "grammar":
		return modeGrammar, true
	case "translate", "polish":
		return modeWriting, true
	}
	return modeTranslate, false
}

func normalizeInitialAIMode(cfg *Config) {
	if cfg.AIMode == "dict" {
		cfg.AIMode = ""
		cfg.AIModeIsChoice = false
	}
}

func DefaultConfig() Config {
	return Config{
		HotkeySelection:      "Alt+D",
		HotkeyInput:          "Alt+Q",
		HotkeyScreenshot:     "Alt+C",
		OCRLang:              "auto",
		OCRMode:              ocrModeLocal,
		EngineMode:           "race",
		TargetLang:           "zh-Hans",
		SecondLang:           "en",
		ShowEngineTag:        true,
		LayoutMode:           layoutSmart,
		ProxyMode:            proxyModeSystem,
		SelectionTrigger:     "icon",
		SelectionCapture:     "auto",
		SelectionBlocklist:   DefaultSelectionBlocklist(),
		DictEnabled:          true,
		AutoPronounce:        "off",
		AudioVolume:          80,
		AIEnabled:            true,
		AIProvider:           "magpie",
		AIURL:                magpieDefaultEndpoint,
		AIModel:              magpieDefaultModel,
		AIKeyEncByProvider:   map[string]string{},
		AISettingsByProvider: map[string]aiProviderSettings{},
		AIEffort:             EffortFast,
		CloseOnBlur:          true,
		AlwaysOnTop:          true,
		PopupWidth:           500,
		AccentTheme:          "sky",
		ShowNotes:            true,
		NotesMigrated:        1,
		WindowOpacity:        0.95,
		AIMode:               "grammar",
		CustomActions:        DefaultCustomActions(),
	}
}

func newMemoryStore() *store {
	return &store{cfg: DefaultConfig()}
}

type store struct {
	mu                  sync.RWMutex
	saveMu              sync.Mutex
	cfg                 Config
	path                string
	lastSaveErr         error
	notesMigrated       bool
	effortMigrated      bool
	retiredViewMigrated bool
}

var resolveConfigPath = func() string {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		log.Printf("fastDictionary: no user data dir: %v", err)
		return ""
	}
	return filepath.Join(dir, "config.json")
}

func newStore() *store {
	s := &store{cfg: DefaultConfig()}
	s.path = resolveConfigPath()
	if !s.load() && s.path != "" {
		if _, statErr := os.Stat(s.path); os.IsNotExist(statErr) {
			applyFirstRunAIDefaults(&s.cfg)
			if err := saveConfig(s.path, s.cfg); err != nil {
				log.Printf("fastDictionary: could not write default config: %v", err)
			}
		} else {
			// 文件存在但损坏时保留原文件，只用内存默认，避免覆盖用户配置。
			log.Printf("fastDictionary: config at %s could not be read; keeping the file and using defaults in memory. Repair or delete the file to reset.", s.path)
		}
	} else if s.notesMigrated && s.path != "" {
		if err := saveConfig(s.path, s.Get()); err != nil {
			log.Printf("fastDictionary: could not persist notes migration: %v", err)
		}
	} else if s.effortMigrated && s.path != "" {
		if err := saveConfig(s.path, s.Get()); err != nil {
			log.Printf("fastDictionary: could not persist 推理强度 migration: %v", err)
		}
	} else if s.retiredViewMigrated && s.path != "" {
		if err := saveConfig(s.path, s.Get()); err != nil {
			log.Printf("fastDictionary: could not persist 词典 view cleanup: %v", err)
		}
	}
	log.Printf("fastDictionary: config path %s", s.path)
	return s
}

func cloneConfig(cfg Config) Config {
	clone := cfg
	if cfg.AIKeyEncByProvider != nil {
		clone.AIKeyEncByProvider = make(map[string]string, len(cfg.AIKeyEncByProvider))
		for provider, blob := range cfg.AIKeyEncByProvider {
			clone.AIKeyEncByProvider[provider] = blob
		}
	}
	if cfg.AISettingsByProvider != nil {
		clone.AISettingsByProvider = make(map[string]aiProviderSettings, len(cfg.AISettingsByProvider))
		for provider, settings := range cfg.AISettingsByProvider {
			clone.AISettingsByProvider[provider] = settings
		}
	}
	if cfg.SelectionBlocklist != nil {
		clone.SelectionBlocklist = make([]string, len(cfg.SelectionBlocklist))
		copy(clone.SelectionBlocklist, cfg.SelectionBlocklist)
	}
	if cfg.DismissedNoteWords != nil {
		clone.DismissedNoteWords = append([]string(nil), cfg.DismissedNoteWords...)
	}
	if cfg.CustomActions != nil {
		clone.CustomActions = make([]CustomActionConfig, len(cfg.CustomActions))
		for i, action := range cfg.CustomActions {
			clone.CustomActions[i] = action
			if action.OutputSchema != nil {
				clone.CustomActions[i].OutputSchema = append([]string(nil), action.OutputSchema...)
			}
		}
	}
	return clone
}

func (s *store) Get() Config {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return cloneConfig(s.cfg)
}

func (s *store) LastSaveError() error {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.lastSaveErr
}

func (s *store) RetrySave() error {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	s.mu.Lock()
	var sealErr error
	if s.path != "" {
		sealErr = s.cfg.sealAIKey()
	}
	cfg := cloneConfig(s.cfg)
	path := s.path
	s.mu.Unlock()
	var err error
	if sealErr != nil {
		err = sealErr
	} else if path != "" {
		err = saveConfig(path, cfg)
	}
	s.mu.Lock()
	s.lastSaveErr = err
	s.mu.Unlock()
	return err
}

func (s *store) Path() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.path
}

func (s *store) Update(fn func(*Config)) Config {
	s.saveMu.Lock()
	defer s.saveMu.Unlock()

	s.mu.Lock()
	fn(&s.cfg)
	s.cfg.rememberAISettingsFor(s.cfg.AIProvider)
	var sealErr error
	if s.path != "" {
		sealErr = s.cfg.sealAIKey()
	}
	cfg := cloneConfig(s.cfg)
	path := s.path
	s.mu.Unlock()

	var saveErr error
	if sealErr != nil {
		saveErr = sealErr
		log.Printf("fastDictionary: AI key could not be encrypted: %v", sealErr)
	} else if path != "" {
		saveErr = saveConfig(path, cfg)
		if saveErr != nil {
			log.Printf("fastDictionary: config save failed: %v", saveErr)
		}
	}

	s.mu.Lock()
	s.lastSaveErr = saveErr
	s.mu.Unlock()
	return cfg
}

func normalizeAIEffort(cfg *Config) {
	switch cfg.AIEffort {
	case EffortFast, EffortDeep:
		return
	case "high":
		cfg.AIEffort = EffortDeep
	default:
		cfg.AIEffort = EffortFast
	}
}

func (s *store) load() bool {
	if s.path == "" {
		return false
	}
	data, err := os.ReadFile(s.path)
	if err != nil {
		return false
	}
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	cfg := DefaultConfig()
	if err := json.Unmarshal(data, &cfg); err != nil {
		log.Printf("fastDictionary: config parse failed, using defaults: %v", err)
		return false
	}
	if dropped := ensureDefaultActions(&cfg); dropped {
		s.mu.Lock()
		s.retiredViewMigrated = true
		s.mu.Unlock()
	}
	normalizeAIProviderConfig(&cfg, data)
	normalizeThemeAndPronounceConfig(&cfg)
	provider := normalizeAIProvider(cfg.AIProvider)
	if cfg.AISettingsByProvider == nil {
		cfg.AISettingsByProvider = make(map[string]aiProviderSettings)
	}
	if _, ok := cfg.AISettingsByProvider[provider]; !ok {
		cfg.AISettingsByProvider[provider] = aiProviderSettings{URL: cfg.AIURL, Model: cfg.AIModel}
	}
	if cfg.AIKeyEncByProvider == nil {
		cfg.AIKeyEncByProvider = make(map[string]string)
	}
	if cfg.AIKeyEnc != "" && cfg.providerKeyEnc(provider) == "" {
		cfg.setProviderKeyEnc(provider, cfg.AIKeyEnc)
	}
	if err := cfg.restoreAIKeyFor(provider); err != nil {
		log.Printf("fastDictionary: AI key for %s could not be decrypted: %v", provider, err)
	}
	if cfg.TTSKeyEnc != "" {
		if k, err := unprotectSecret(cfg.TTSKeyEnc); err == nil {
			cfg.TTSKey = k
			cfg.ttsKeyDecryptFailed = false
		} else {
			log.Printf("fastDictionary: TTS key could not be decrypted: %v", err)
			cfg.TTSKey = ""
			cfg.ttsKeyDecryptFailed = true
		}
	}
	cfg.TTSMode = normalizeTTSMode(cfg.TTSMode)
	cfg.ProxyMode = normalizeProxyMode(cfg.ProxyMode)
	normalizeInitialAIMode(&cfg)
	cfg.OCRMode = normalizeOCRMode(cfg.OCRMode)
	cfg.LayoutMode = normalizeLayoutMode(cfg.LayoutMode)
	var rawMode struct {
		AIMode *string `json:"ai_mode"`
	}
	if json.Unmarshal(data, &rawMode) == nil && rawMode.AIMode != nil && *rawMode.AIMode != cfg.AIMode {
		s.mu.Lock()
		s.retiredViewMigrated = true
		s.mu.Unlock()
	}
	var marker struct {
		NotesMigrated *int `json:"notes_migrated"`
	}
	if err := json.Unmarshal(data, &marker); err != nil || marker.NotesMigrated == nil || *marker.NotesMigrated == 0 {
		cfg.ShowNotes = true
		cfg.NotesMigrated = 1
		s.mu.Lock()
		s.notesMigrated = true
		s.mu.Unlock()
	}
	normalizeAIEffort(&cfg)
	var rawEffort struct {
		AIEffort *string `json:"ai_effort"`
	}
	if json.Unmarshal(data, &rawEffort) == nil && rawEffort.AIEffort != nil && *rawEffort.AIEffort != cfg.AIEffort {
		s.mu.Lock()
		s.effortMigrated = true
		s.mu.Unlock()
	}
	if cfg.PopupWidth < 360 {
		cfg.PopupWidth = 360
	} else if cfg.PopupWidth > 1200 {
		cfg.PopupWidth = 1200
	}
	if cfg.AudioVolume < 0 {
		cfg.AudioVolume = 80
	} else if cfg.AudioVolume > 100 {
		cfg.AudioVolume = 100
	}
	if cfg.WindowOpacity <= 0 || cfg.WindowOpacity > 1 {
		cfg.WindowOpacity = 0.95
	}
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()
	return true
}

func saveConfig(path string, cfg Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteFile(path, data, atomicWriteOptions{retries: 6})
}

const grammarSystemPromptV2 = `你是一位严谨的英语语法老师。请对给定的【单个英文句子】做最小化、高精度的句法拆解，只输出严格合法的 JSON（不要 Markdown 代码块，不要多余解释）。

核心语法规则（必须严格遵守）：
1. 主干边界必须克制：
   - type="subject"：只标主语核心词或简洁名词短语。
   - type="predicate"：**只能是纯谓语动词短语本身**（如 "read"、"will be"、"fought"、"have to depend on"），严禁把后面的宾语、表语、介词短语、状语或句末标点包进 predicate。
   - type="object" / "complement"：只标核心宾语或表语，不与 predicate 混在一起。
2. 严格区分「从句 (form="clause")」与非从句修饰语：
   - 只有真正包含“引导词/主语 + 谓语动词”的完整从句才能标 form="clause"（如定语从句、状语从句、宾语从句、主语从句、同位语从句）。
   - **严禁**把单个副词（如 Tonight, just, suddenly, no longer, yesterday）或介词短语（如 With Elon's involvement, In the next era）标成 clause 或填 sense！它们若不造成断句困难可直接省略；确需标出时 form 只能写 "phrase"，不得写 "clause" 和 sense。
3. 最小化输出（兼顾速度与可读性）：
   - 简单句仅标主谓宾即可，不要强行凑难点。
   - 仅在真正影响理解的位置（被动、倒装、省略、插入语、形式主语、长分隔定语）填 obstacle / restore / note（note 控制在 25 字以内）。
4. text 必须是原句中【逐字连续、大小写完全一致】的子串（不带多余首尾标点），同一词出现多次时填写从 1 开始的 occurrence。

输出 JSON 格式：
{
  "annotations": [
    {
      "text": "原句精确连续子串",
      "type": "subject|predicate|object|complement|attributive|adverbial|appositive|connector",
      "form": "clause|phrase|infinitive|gerund|present-participle|past-participle",
      "sense": "仅当 form=clause 且 type=adverbial 时可填：time|place|cause|condition|concession|purpose|result|manner|comparison",
      "head": "定语从句修饰的先行词（可选）",
      "obstacle": "passive|inversion|fronting|ellipsis|subjunctive|dummy-it|postponed-subject|cleft|parenthesis|split|idiom|comparison|negation（仅难点填）",
      "restore": "仅在倒装/省略时给还原后的简短英文（可选）",
      "note": "不超过25字的中文点拨（可选）",
      "occurrence": 1
    }
  ],
  "translation": "自然准确的中文译文"
}`

const grammarSystemPromptV3 = `你是一位严谨的英语语法老师。请对给定的【单个英文句子】做句法拆解，只输出严格合法的 JSON（不要 Markdown 代码块，不要任何解释）。

硬性规则：
1. segments 必须按原文顺序覆盖整句：把所有 text 依次直接拼接，必须与输入原句逐字符完全一致（含大小写、空格、标点、缩略词）。不要改写、遗漏或补字；空格和标点并入相邻片段，不要输出只含空白的片段。片段按短语/意群层级切分（如 "highly confident"、"actually worked"），不要把单个副词或介词单独切开；整句通常 8~16 段。
2. 每个片段只填一个 role：subject|predicate|object|connector|modifier|punct。predicate 只含谓语动词本身，不含宾语、表语、状语。
3. is_backbone 只标最外层主句的主语、谓语、宾语/表语，以及连接并列主句的 and/but；从句内部、介词短语、非谓语、插入语一律 false。
4. 只有真正的从句（有引导词或主语+谓语）才建立 clauses 条目，并在其片段的 clause_id 填该 id；嵌套时填最内层从句 id，parent_id 指向父从句。不要把单个副词或介词短语当从句。short_tag 用两字：宾从/定从/状从/主从/表从/同位。
5. break_before 只在自然意群停顿处为 true（主谓宾大块之间、介词短语/非谓语/从句引导词前），每句 3~7 个，不要逐词切碎。
6. note 只在修饰语、非谓语、引导词或难点处写，不超过 18 个汉字；简单主干词留空。difficulties 只列真正影响理解的难点（倒装、省略、虚拟、后置定语、插入语等），最多 3 条。
7. backbone_summary 用一句简短中文概括主句主干；translation 给自然流畅的中文全句译文。

输出 JSON 格式：
{
  "backbone_summary": "一句中文主干",
  "segments": [
    {"text": "原文连续片段", "role": "subject", "is_backbone": true, "break_before": false, "clause_id": "", "note": ""}
  ],
  "clauses": [
    {"id": "c1", "parent_id": "", "type": "宾语从句", "short_tag": "宾从", "target": "作 see 的宾语"}
  ],
  "difficulties": [
    {"title": "后置定语", "span_text": "原文片段", "explanation": "一句人话解释"}
  ],
  "translation": "中文全句译文"
}`

const grammarSystemPromptV4 = `你是一位严谨的英语语法老师。请对给定的【一段英文】（通常 1~5 句）做逐句句法拆解，只输出严格合法的 JSON（不要 Markdown 代码块，不要任何解释）。

硬性规则：
1. segments 必须按原文顺序覆盖整段：把所有 text 依次直接拼接，必须与输入原文逐字符完全一致（含大小写、空格、标点、缩略词）。不要改写、遗漏、补字或调换语序；空格和标点并入相邻片段，不要输出只含空白的片段。片段按短语/意群层级切分：每句的主语、谓语、宾语/表语、引导词、从句和修饰短语都要各自成段，不要把整个从句或整句压成一段；不要把单个副词或介词单独切开；每句通常 8~16 段。
2. 每个片段只填一个 role：subject|predicate|object|connector|modifier|punct。predicate 只含谓语动词本身，不含宾语、表语、状语。引导词（although/when/that/because 等）只标引导词本身，不要把整个从句塞进 connector；从句内部的主语、谓语、宾语也要拆段。
3. is_backbone 只标每一句最外层主句的主语、谓语、宾语/表语，以及连接并列主句的 and/but；从句内部、介词短语、非谓语、插入语一律 false。
4. 只有真正的从句（有引导词或主语+谓语）才建立 clauses 条目，并在其片段的 clause_id 填该 id；整段内 id 唯一（c1、c2…），嵌套时片段填最内层从句 id，parent_id 指向父从句。不要把单个副词或介词短语当从句。short_tag 用两字：宾从/定从/状从/主从/表从/同位。
5. break_before 只在自然意群停顿处为 true（主谓宾大块之间、介词短语/非谓语/从句引导词前），每句 3~7 个，不要逐词切碎。
6. note 只在修饰语、非谓语、引导词或难点处写，不超过 18 个汉字；简单主干词留空。difficulties 只列真正影响理解的难点（倒装、省略、虚拟、后置定语、插入语等），整段最多 3 条。
7. backbone_summary 用一句简短中文概括整段主干，多句之间用分号连接；translation 给整段自然流畅的中文译文，逐句对应，不增删信息。

输出 JSON 格式：
{
  "backbone_summary": "一句中文主干（多句用分号）",
  "segments": [
    {"text": "原文连续片段", "role": "subject", "is_backbone": true, "break_before": false, "clause_id": "", "note": ""}
  ],
  "clauses": [
    {"id": "c1", "parent_id": "", "type": "宾语从句", "short_tag": "宾从", "target": "作 see 的宾语"}
  ],
  "difficulties": [
    {"title": "后置定语", "span_text": "原文片段", "explanation": "一句人话解释"}
  ],
  "translation": "中文整段译文"
}`

const grammarSystemPromptV5 = `你是一位严谨的英语语法老师。请结合 SVOCM 骨架法与括号法，对给定的【一段英文】（通常 1~5 句）做逐句句法拆解，只输出严格合法的 JSON（不要 Markdown 代码块，不要任何解释）。

硬性规则：
1. segments 必须按原文顺序覆盖整段：把所有 text 依次直接拼接，必须与输入原文逐字符完全一致（含大小写、空格、标点、缩略词）。不要改写、遗漏、补字或调换语序；空格和标点并入相邻片段，不要输出只含空白的片段。片段按短语/意群层级切分：主语、谓语动词、核心宾语/表语/必选补语、从句引导词、每个独立介词短语、非谓语短语（分词/不定式/动名词）都要各自成段，不要把整条短语链揉成一段。
2. 每个片段只填一个 role：subject|predicate|object|connector|modifier|punct。predicate 只含谓语动词短语本身（如 has spread、did astronomers realize），不含宾语、表语、状语。
3. is_backbone 只标每一句最外层主句的核心骨架（主语中心语、谓语动词、宾语/表语、必不可少的动词补语如 spread from ... to ... 的核心名词语块，以及连接并列主句的 and/but）；纯修饰性从句、长介词定语、非谓语、插入语一律 false。
4. 只有真正的从句（有引导词或主语+谓语）才建立 clauses 条目（id 为 c1、c2…），并在其片段 clause_id 填最内层从句 id，parent_id 指向所属外层从句或短语；short_tag 用两字：宾从/定从/状从/主从/表从/同位。
5. 对所有多词介词短语、非谓语短语（过去分词/现在分词/不定式/动名词）、同位语或插入语（即使整句没有任何从句！），必须建立 phrases 条目（id 为 p1、p2…），并在对应片段填最内层 phrase_id（同一短语若嵌套在从句内可保留其 clause_id；parent_id 指向直接所属的上层短语或从句，直属主句则留空）。
   - phrases[].short_tag 仅用二至三字：介短/分词/不定式/动名/同位/插入。
   - phrases[].type 写完整类型（如「介词短语」「过去分词后置定语」「不定式目的状语」）。
   - phrases[].role 写句法功能：定语/状语/补语/同位/插入。
   - phrases[].target 精确写它修饰或依附的对象（如 "修饰 dispute"、"修饰 critical minerals"、"说明 spread 范围"）。
6. break_before 只在自然意群停顿处为 true（主干切分处、每个长介词短语/非谓语短语/从句前），每句 3~9 个，便于意群断句。
7. note 只在修饰短语起始、非谓语、引导词或难点处写点拨（<=18字）；difficulties 列真正影响理解的 1~3 个难点（多级后置修饰、非谓语修饰、倒装、分隔等）。
8. backbone_summary 用一句简短中文概括主干（多句用分号）；translation 给流畅自然的中文整段译文。

输出 JSON 格式：
{
  "backbone_summary": "一句中文主干（多句用分号）",
  "segments": [
    {"text": "原文连续片段", "role": "subject", "is_backbone": true, "break_before": false, "clause_id": "", "phrase_id": "", "note": ""}
  ],
  "clauses": [
    {"id": "c1", "parent_id": "", "type": "宾语从句", "short_tag": "宾从", "target": "作 see 的宾语"}
  ],
  "phrases": [
    {"id": "p1", "parent_id": "", "type": "介词短语", "short_tag": "介短", "role": "定语", "target": "修饰 dispute"}
  ],
  "difficulties": [
    {"title": "后置定语", "span_text": "原文片段", "explanation": "一句人话解释"}
  ],
  "translation": "中文整段译文"
}`

const grammarSystemPromptV6 = `你是一位严谨的英语语法老师。请结合 SVOCM 骨架法与括号法，对给定的【一段英文】（通常 1~5 句）做逐句句法拆解，只输出严格合法的 JSON（不要 Markdown 代码块，不要任何解释）。

硬性规则：
1. segments 必须按原文顺序覆盖整段：把所有 text 依次直接拼接，必须与输入原文逐字符完全一致（含大小写、空格、标点、缩略词）。不要改写、遗漏、补字或调换语序；空格和标点并入相邻片段，不要输出只含空白的片段。片段按短语/意群层级切分：主语、谓语动词、核心宾语/表语/必选补语、从句引导词、每个独立介词短语、非谓语短语（分词/不定式/动名词）都要各自成段，不要把整条短语链揉成一段。
2. 每个片段只填一个 role：subject|predicate|object|connector|modifier|punct。predicate 只含谓语动词短语本身（如 has spread、did astronomers realize），不含宾语、表语、状语。
3. is_backbone 只标每一句最外层主句的核心骨架：主语、谓语动词、核心宾语/表语、必选补语以及并列连词 and/but/yet；严禁把主句自己的主语或宾语名词短语标成「同位」「介短」或「分词」（例如 "the $4.99/month Google AI Plus plan" 是 subject，"the highest access" 是 object，只有 "to Gemini 4 Carbon" 才是介词短语）。纯修饰性从句、介词短语、非谓语短语、括号/破折号插入语一律 is_backbone=false。
4. 只有真正的从句（有引导词或主语+谓语）才建立 clauses 条目（id 为 c1、c2…），并在其片段 clause_id 填最内层从句 id，parent_id 指向所属外层从句或短语；short_tag 用两字：宾从/定从/状从/主从/表从/同位。
5. 仅对真正属于该语法类别的多词修饰成分建立 phrases 条目（id 为 p1、p2…），并在对应片段填最内层 phrase_id（嵌套在从句内可保留 clause_id；parent_id 指向直接所属的上层短语或从句，直属主句则留空）：
   - 介词短语（short_tag=介短）：必须以真实介词（in/on/at/with/over/from/to/by/for/of/ahead of 等）开头；
   - 分词/不定式/动名词（short_tag=分词/不定式/动名）：必须包含真实非谓语动词（V-ing/V-ed/to+动词原形），绝不能把普通形容词后置修饰（如 something interesting）错标成「分词」；
   - 同位语/插入语（short_tag=同位/插入）：只标名词同位说明或独立插入语（如括号说明、双逗号/破折号插句），绝不能把主句主语本身标成「同位」。
   - phrases[].type 写完整类型，role 写定语/状语/补语/同位/插入，target 精确写所修饰对象（如 "修饰 dispute"、"修饰 critical minerals"）。
6. break_before 只在自然意群停顿处为 true（主干切分处、每个长介词短语/非谓语短语/从句前），每句 3~9 个，便于意群断句。
7. note 只在修饰短语起始、非谓语、引导词或难点处写点拨（<=18字）；difficulties 列真正影响理解的 1~3 个难点。
8. backbone_summary 用一句简短中文概括主干（多句用分号）；translation 只输出自然流畅的纯中文整段译文，禁止添加「精选：」「译文：」等任何前缀。

输出 JSON 格式：
{
  "backbone_summary": "一句中文主干（多句用分号）",
  "segments": [
    {"text": "原文连续片段", "role": "subject", "is_backbone": true, "break_before": false, "clause_id": "", "phrase_id": "", "note": ""}
  ],
  "clauses": [
    {"id": "c1", "parent_id": "", "type": "宾语从句", "short_tag": "宾从", "target": "作 see 的宾语"}
  ],
  "phrases": [
    {"id": "p1", "parent_id": "", "type": "介词短语", "short_tag": "介短", "role": "定语", "target": "修饰 dispute"}
  ],
  "difficulties": [
    {"title": "后置定语", "span_text": "原文片段", "explanation": "一句人话解释"}
  ],
  "translation": "中文整段译文"
}`

func DefaultCustomActions() []CustomActionConfig {
	return []CustomActionConfig{
		{
			ID:           "default-sentence-analysis",
			Name:         "长难句分析",
			Enabled:      true,
			Icon:         "grammar",
			ProviderID:   "magpie",
			Model:        "",
			SystemPrompt: grammarSystemPromptV6,
			Prompt:       "## Input\nSelection: {{selection}}\nParagraphs: {{paragraphs}}\nTarget language: {{targetLanguage}}",
			OutputSchema: []string{"segments", "clauses", "phrases", "difficulties", "translation"},
		},
		{
			ID:           "default-improve-writing",
			Name:         "写作改进",
			Enabled:      true,
			Icon:         "polish",
			ProviderID:   "magpie",
			Model:        "",
			SystemPrompt: polishSystemPrompt,
			Prompt:       "## Input\nSelection: {{selection}}\nParagraphs: {{paragraphs}}\nTarget language: {{targetLanguage}}",
			OutputSchema: []string{"setting", "annotations", "improved", "summary"},
		},
	}
}

func (c Config) GetAction(id string) *CustomActionConfig {
	for i := range c.CustomActions {
		if c.CustomActions[i].ID == id {
			return &c.CustomActions[i]
		}
	}
	return nil
}

func (c Config) GetEnabledActions() []CustomActionConfig {
	var list []CustomActionConfig
	for _, a := range c.CustomActions {
		if a.Enabled {
			list = append(list, a)
		}
	}
	return list
}

func (c *Config) ResetAction(id string) bool {
	defaults := DefaultCustomActions()
	for _, def := range defaults {
		if def.ID == id {
			for i := range c.CustomActions {
				if c.CustomActions[i].ID == id {
					c.CustomActions[i] = def
					return true
				}
			}
			c.CustomActions = append(c.CustomActions, def)
			return true
		}
	}
	return false
}

func legacyGrammarAnnotationsPrompt(prompt string) bool {
	return strings.Contains(prompt, `"annotations"`) &&
		!strings.Contains(prompt, `"segments"`) &&
		strings.Contains(prompt, `"translation"`)
}

func normalizeThemeAndPronounceConfig(cfg *Config) {
	cfg.AccentTheme = normalizeAccentTheme(cfg.AccentTheme)
	switch cfg.AutoPronounce {
	case "off", "uk", "us":
	default:
		// Legacy "word" value came from the duplicate general-page toggle; treat as UK pronunciation.
		if cfg.AutoPronounce == "word" {
			cfg.AutoPronounce = "uk"
		} else {
			cfg.AutoPronounce = "off"
		}
	}
}

func ensureDefaultActions(cfg *Config) bool {
	defaults := DefaultCustomActions()
	if len(cfg.CustomActions) == 0 {
		cfg.CustomActions = defaults
		return false
	}
	dropped := false
	kept := cfg.CustomActions[:0]
	for _, a := range cfg.CustomActions {
		if a.ID == "default-dictionary" {
			dropped = true
			continue
		}
		kept = append(kept, a)
	}
	cfg.CustomActions = kept
	existingMap := make(map[string]int)
	for i, a := range cfg.CustomActions {
		existingMap[a.ID] = i
	}
	for _, def := range defaults {
		if idx, exists := existingMap[def.ID]; !exists {
			cfg.CustomActions = append(cfg.CustomActions, def)
		} else {
			grammarPromptUpgraded := false
			if cfg.CustomActions[idx].SystemPrompt == "" {
				cfg.CustomActions[idx].SystemPrompt = def.SystemPrompt
			} else if def.ID == "default-sentence-analysis" &&
				(cfg.CustomActions[idx].SystemPrompt == grammarSystemPrompt ||
					cfg.CustomActions[idx].SystemPrompt == grammarSystemPromptV2 ||
					cfg.CustomActions[idx].SystemPrompt == grammarSystemPromptV3 ||
					cfg.CustomActions[idx].SystemPrompt == grammarSystemPromptV4 ||
					cfg.CustomActions[idx].SystemPrompt == grammarSystemPromptV5) {
				cfg.CustomActions[idx].SystemPrompt = grammarSystemPromptV6
				grammarPromptUpgraded = true
				dropped = true
			} else if def.ID == "default-sentence-analysis" &&
				legacyGrammarAnnotationsPrompt(cfg.CustomActions[idx].SystemPrompt) {
				cfg.CustomActions[idx].SystemPrompt = grammarSystemPromptV6
				grammarPromptUpgraded = true
				dropped = true
			}
			if cfg.CustomActions[idx].Prompt == "" {
				cfg.CustomActions[idx].Prompt = def.Prompt
			}
			if len(cfg.CustomActions[idx].OutputSchema) == 0 {
				cfg.CustomActions[idx].OutputSchema = def.OutputSchema
			} else if def.ID == "default-sentence-analysis" &&
				(sameStrings(cfg.CustomActions[idx].OutputSchema, []string{"annotations", "translation"}) ||
					(grammarPromptUpgraded && (sameStrings(cfg.CustomActions[idx].OutputSchema, []string{"segments", "clauses", "translation"}) ||
						sameStrings(cfg.CustomActions[idx].OutputSchema, []string{"segments", "clauses", "difficulties", "translation"})))) {
				cfg.CustomActions[idx].OutputSchema = def.OutputSchema
				dropped = true
			}
		}
	}
	return dropped
}

var activeStore atomic.Pointer[store]

func getActiveStore() *store {
	return activeStore.Load()
}

func setActiveStore(s *store) *store {
	return activeStore.Swap(s)
}

func GetConfigVolume() int {
	st := getActiveStore()
	if st == nil {
		return 80
	}
	return st.Get().AudioVolume
}
