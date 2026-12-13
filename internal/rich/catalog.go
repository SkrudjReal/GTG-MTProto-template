package rich

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"unicode"
)

//go:embed emoji_catalog.json.gz
var embeddedEmojiCatalogGZ []byte

// EmojiEntry describes one verified Telegram Premium Custom Emoji from the
// embedded UI / Dev / Icon catalog (1,748 described icons across 18 packs,
// including 399 adaptive white Telegram iOS icons in `tgiosicons`).
type EmojiEntry struct {
	ID          int64  `json:"id"`
	Alt         string `json:"a"`
	Pack        string `json:"p"`
	PackTitle   string `json:"t"`
	Description string `json:"d"`
	TextColor   bool   `json:"tc,omitempty"`
	White       bool   `json:"w,omitempty"`
}

func (e EmojiEntry) CustomEmoji() CustomEmoji {
	alt := e.Alt
	if alt == "" {
		alt = "✨"
	}
	return CustomEmoji{ID: e.ID, Fallback: alt}
}

func (e EmojiEntry) HTML() string { return e.CustomEmoji().HTML() }

// SearchOptions controls semantic emoji selection.
type SearchOptions struct {
	// PreferWhite boosts adaptive white iOS icons (tgiosicons / text_color / white).
	// Default helper PickWhite sets PreferWhite=true for a clean white minimalist UI.
	PreferWhite bool
	// WhiteOnly restricts matches exclusively to white/adaptive icons.
	WhiteOnly bool
	// Packs optionally boosts or filters to specific pack short names.
	Packs []string
	// Limit caps returned results (default 5).
	Limit int
}

type EmojiMatch struct {
	Entry EmojiEntry `json:"entry"`
	Score float64    `json:"score"`
}

type indexedEntry struct {
	entry      EmojiEntry
	descLower  string
	packLower  string
	titleLower string
	tokens     []string
}

// EmojiCatalog holds the in-memory searchable index of described Premium Emojis.
type EmojiCatalog struct {
	items []indexedEntry
	byID  map[int64]EmojiEntry
}

var (
	catalogOnce sync.Once
	catalogInst *EmojiCatalog
)

// DefaultCatalog lazily unpacks and indexes the embedded 1,748-emoji catalog.
func DefaultCatalog() *EmojiCatalog {
	catalogOnce.Do(func() {
		catalogInst = loadEmbeddedCatalog()
	})
	return catalogInst
}

func loadEmbeddedCatalog() *EmojiCatalog {
	cat := &EmojiCatalog{byID: make(map[int64]EmojiEntry, 1800)}
	zr, err := gzip.NewReader(bytes.NewReader(embeddedEmojiCatalogGZ))
	if err != nil {
		return cat
	}
	defer zr.Close()

	var raw []EmojiEntry
	if err := json.NewDecoder(zr).Decode(&raw); err != nil {
		return cat
	}
	cat.items = make([]indexedEntry, 0, len(raw))
	for _, e := range raw {
		dl := strings.ToLower(e.Description)
		pl := strings.ToLower(e.Pack)
		tl := strings.ToLower(e.PackTitle)
		cat.items = append(cat.items, indexedEntry{
			entry:      e,
			descLower:  dl,
			packLower:  pl,
			titleLower: tl,
			tokens:     tokenize(dl + " " + tl + " " + pl),
		})
		cat.byID[e.ID] = e
	}
	return cat
}

func (c *EmojiCatalog) Len() int { return len(c.items) }

func (c *EmojiCatalog) ByID(id int64) (EmojiEntry, bool) {
	e, ok := c.byID[id]
	return e, ok
}

// Search ranks catalog emojis by semantic match against Description, Alt, Pack,
// and RU/EN UI synonym expansions.
func (c *EmojiCatalog) Search(query string, opts SearchOptions) []EmojiMatch {
	limit := opts.Limit
	if limit <= 0 {
		limit = 5
	}
	rawQuery := strings.TrimSpace(query)
	if rawQuery == "" {
		return nil
	}
	baseTokens := tokenize(strings.ToLower(rawQuery))
	expanded := expandSynonyms(baseTokens)

	packFilter := make(map[string]struct{}, len(opts.Packs))
	for _, p := range opts.Packs {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" {
			packFilter[p] = struct{}{}
		}
	}

	scored := make([]EmojiMatch, 0, 32)
	for i := range c.items {
		it := &c.items[i]
		if opts.WhiteOnly && !it.entry.White {
			continue
		}
		if len(packFilter) > 0 {
			if _, ok := packFilter[it.packLower]; !ok {
				continue
			}
		}

		score := 0.0
		// Direct Unicode fallback match (e.g. searching "⚙️" or "✅")
		if it.entry.Alt != "" && strings.Contains(rawQuery, it.entry.Alt) {
			score += 8.0
		}

		// Primary user tokens (high weight)
		matchedPrimary := 0
		for _, qt := range baseTokens {
			if tokenScore := matchToken(qt, it); tokenScore > 0 {
				score += tokenScore * 3.0
				matchedPrimary++
			}
		}
		// Expanded RU/EN UI synonym tokens (secondary weight)
		for _, st := range expanded {
			if tokenScore := matchToken(st, it); tokenScore > 0 {
				score += tokenScore * 1.4
			}
		}
		if score <= 0 {
			continue
		}
		if matchedPrimary > 1 {
			score += float64(matchedPrimary) * 1.5
		}

		// White minimalist aesthetic preference (default UI theme)
		if opts.PreferWhite {
			if it.entry.TextColor {
				score += 4.5
			} else if it.entry.White {
				score += 2.5
			}
			if it.packLower == "tgiosicons" {
				score += 2.0
			}
		}

		scored = append(scored, EmojiMatch{Entry: it.entry, Score: score})
	}

	sort.Slice(scored, func(i, j int) bool {
		if scored[i].Score != scored[j].Score {
			return scored[i].Score > scored[j].Score
		}
		if scored[i].Entry.TextColor != scored[j].Entry.TextColor {
			return scored[i].Entry.TextColor
		}
		return scored[i].Entry.ID < scored[j].Entry.ID
	})
	if len(scored) > limit {
		scored = scored[:limit]
	}
	return scored
}

// Pick returns the single highest-scoring emoji for query.
func (c *EmojiCatalog) Pick(query string, opts SearchOptions) (EmojiEntry, bool) {
	opts.Limit = 1
	hits := c.Search(query, opts)
	if len(hits) == 0 {
		return EmojiEntry{}, false
	}
	return hits[0].Entry, true
}

// SearchEmoji searches the default embedded catalog.
func SearchEmoji(query string, opts SearchOptions) []EmojiMatch {
	return DefaultCatalog().Search(query, opts)
}

// PickWhite selects the best white / adaptive iOS emoji matching query by its
// visual description, falling back to DefaultWhiteIcon() if nothing matches.
func PickWhite(query string) CustomEmoji {
	if e, ok := DefaultCatalog().Pick(query, SearchOptions{PreferWhite: true, WhiteOnly: true}); ok {
		return e.CustomEmoji()
	}
	if e, ok := DefaultCatalog().Pick(query, SearchOptions{PreferWhite: true}); ok {
		return e.CustomEmoji()
	}
	return CustomEmoji{ID: 6028338546736107668, Fallback: "⭐️"}
}

// PickSemantic selects the best emoji across all 18 packs (preferring white
// icons unless specific themed packs like "Crypto_Emoji" or "SocialEmojis" are passed).
func PickSemantic(query string, packs ...string) CustomEmoji {
	opts := SearchOptions{
		PreferWhite: len(packs) == 0,
		Packs:       packs,
	}
	if e, ok := DefaultCatalog().Pick(query, opts); ok {
		return e.CustomEmoji()
	}
	return PickWhite(query)
}

func matchToken(qt string, it *indexedEntry) float64 {
	if len([]rune(qt)) < 2 {
		return 0
	}
	stem := stemWord(qt)
	best := 0.0
	for _, tok := range it.tokens {
		if tok == qt {
			return 2.5
		}
		if len(stem) >= 4 && strings.HasPrefix(tok, stem) {
			if best < 1.8 {
				best = 1.8
			}
		} else if len(qt) >= 4 && strings.Contains(tok, qt) {
			if best < 1.2 {
				best = 1.2
			}
		}
	}
	if best == 0 && strings.Contains(it.packLower, qt) {
		return 1.5
	}
	return best
}

func tokenize(s string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			w := cur.String()
			if len([]rune(w)) >= 2 {
				out = append(out, w)
			}
			cur.Reset()
		}
	}
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '+' {
			cur.WriteRune(unicode.ToLower(r))
		} else {
			flush()
		}
	}
	flush()
	return out
}

func stemWord(w string) string {
	r := []rune(w)
	switch {
	case len(r) >= 8:
		return string(r[:len(r)-3])
	case len(r) >= 6:
		return string(r[:len(r)-2])
	case len(r) >= 5:
		return string(r[:len(r)-1])
	default:
		return w
	}
}

// uiSynonyms bridges Russian & English Telegram bot UX concepts to the visual
// descriptions inside the embedded emoji catalog.
var uiSynonyms = map[string][]string{
	"оплата":       {"доллар", "монет", "чек", "банкомат", "ton"},
	"оплатить":     {"доллар", "монет", "чек", "ton"},
	"сбп":          {"доллар", "монет", "чек", "молн"},
	"баланс":       {"монет", "доллар", "ton", "чек"},
	"кошелек":      {"монет", "доллар", "ton"},
	"кошелёк":      {"монет", "доллар", "ton"},
	"деньги":       {"доллар", "монет", "ton"},
	"pay":          {"доллар", "монет", "чек", "ton"},
	"payment":      {"доллар", "монет", "чек", "ton"},
	"wallet":       {"монет", "доллар", "ton"},
	"balance":      {"монет", "доллар", "ton"},
	"buy":          {"подар", "монет", "доллар", "звезд"},
	"купить":       {"подар", "монет", "доллар", "звезд"},
	"настройки":    {"шестеренк", "ползун", "настройк"},
	"settings":     {"шестеренк", "ползун", "настройк"},
	"config":       {"шестеренк", "ползун"},
	"обновить":     {"кругов", "повтор", "обнов"},
	"refresh":      {"кругов", "повтор", "обнов"},
	"reload":       {"кругов", "повтор", "обнов"},
	"удалить":      {"корзин", "мусор", "крестик", "удал"},
	"delete":       {"корзин", "мусор", "крестик", "удал"},
	"remove":       {"корзин", "мусор", "крестик"},
	"отмена":       {"крестик", "закрыт"},
	"cancel":       {"крестик", "закрыт"},
	"close":        {"крестик", "закрыт"},
	"закрыть":      {"крестик", "закрыт"},
	"назад":        {"влево", "назад", "ответ"},
	"back":         {"влево", "назад", "ответ"},
	"поиск":        {"лупа", "поиск"},
	"search":       {"лупа", "поиск"},
	"заказы":       {"список", "документ", "папк", "чек"},
	"orders":       {"список", "документ", "папк", "чек"},
	"список":       {"список", "пункт", "папк"},
	"list":         {"список", "пункт", "папк"},
	"каталог":      {"список", "папк", "карточк"},
	"catalog":      {"список", "папк", "карточк"},
	"безопасность": {"щит", "замок"},
	"shield":       {"щит", "галоч"},
	"guard":        {"щит", "замок"},
	"security":     {"щит", "замок"},
	"lock":         {"замок"},
	"ссылка":       {"цеп", "ссылк"},
	"link":         {"цеп", "ссылк"},
	"url":          {"цеп", "ссылк"},
	"копировать":   {"копир", "наложен", "документ"},
	"copy":         {"копир", "наложен", "документ"},
	"помощь":       {"вопрос", "помощ", "информ"},
	"help":         {"вопрос", "помощ", "информ"},
	"поддержка":    {"вопрос", "облачк", "диалог"},
	"support":      {"вопрос", "облачк", "диалог"},
	"инфо":         {"информ", "буква"},
	"info":         {"информ", "буква"},
	"бот":          {"робот", "бот"},
	"bot":          {"робот", "бот"},
	"ai":           {"робот", "искр", "звезд"},
	"ии":           {"робот", "искр", "звезд"},
	"подарок":      {"подар", "коробк"},
	"gift":         {"подар", "коробк"},
	"звезды":       {"звезд", "premium"},
	"звёзды":       {"звезд", "premium"},
	"stars":        {"звезд", "premium"},
	"premium":      {"звезд", "premium"},
	"успех":        {"галоч", "готов", "верифик"},
	"готово":       {"галоч", "готов"},
	"подтвердить":  {"галоч", "готов"},
	"ok":           {"галоч", "готов"},
	"check":        {"галоч", "готов"},
	"success":      {"галоч", "готов"},
	"ошибка":       {"восклиц", "крестик"},
	"предупрежд":   {"восклиц", "щит"},
	"warning":      {"восклиц", "щит"},
	"error":        {"восклиц", "крестик"},
	"профиль":      {"силуэт", "человек", "профил"},
	"аккаунт":      {"силуэт", "человек", "профил"},
	"profile":      {"силуэт", "человек", "профил"},
	"account":      {"силуэт", "человек", "профил"},
	"user":         {"силуэт", "человек", "профил"},
	"группа":       {"силуэт", "люд", "диалог"},
	"group":        {"силуэт", "люд", "диалог"},
	"чаты":         {"облачк", "диалог", "чат"},
	"chat":         {"облачк", "диалог", "чат"},
	"добавить":     {"плюс", "знаком"},
	"add":          {"плюс", "знаком"},
	"создать":      {"плюс", "карандаш"},
	"редактир":     {"карандаш", "редактир"},
	"edit":         {"карандаш", "редактир"},
	"код":          {"код", "скобк", "слэш"},
	"code":         {"код", "скобк", "слэш"},
	"terminal":     {"код", "слэш", "команд", "терминал"},
	"команда":      {"слэш", "команд"},
	"запуск":       {"молн", "самолётик"},
	"старт":        {"молн", "самолётик", "звезд"},
	"start":        {"молн", "самолётик", "звезд"},
	"rocket":       {"молн", "самолётик"},
	"webapp":       {"экран", "окн", "ссылк"},
	"miniapp":      {"экран", "окн", "ссылк"},
	"домой":        {"дом", "окн"},
	"home":         {"дом", "окн"},
	"скачать":      {"скачат", "вниз", "лоток"},
	"download":     {"скачат", "вниз", "лоток"},
	"выход":        {"выход", "двер"},
	"logout":       {"выход"},
	"история":      {"час", "истор"},
	"history":      {"час", "истор"},
	"папка":        {"папк"},
	"folder":       {"папк"},
	"уведомл":      {"колокольчик"},
	"notify":       {"колокольчик"},
	"язык":         {"цеп", "глобус", "настройк"},
	"lang":         {"глобус", "настройк"},
}

func expandSynonyms(tokens []string) []string {
	var out []string
	seen := make(map[string]struct{}, len(tokens)*2)
	for _, t := range tokens {
		seen[t] = struct{}{}
	}
	for _, t := range tokens {
		if syns, ok := uiSynonyms[t]; ok {
			for _, s := range syns {
				if _, dup := seen[s]; !dup {
					seen[s] = struct{}{}
					out = append(out, s)
				}
			}
			continue
		}
		stem := stemWord(t)
		for k, syns := range uiSynonyms {
			if len(stem) >= 4 && strings.HasPrefix(k, stem) {
				for _, s := range syns {
					if _, dup := seen[s]; !dup {
						seen[s] = struct{}{}
						out = append(out, s)
					}
				}
			}
		}
	}
	return out
}
