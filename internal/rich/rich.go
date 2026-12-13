package rich

import (
	"fmt"
	"strconv"
	"strings"

	formathtml "github.com/i-execute/GTG/html"
	"github.com/i-execute/GTG/tl"
)

type CustomEmoji struct {
	ID       int64
	Fallback string
}

func (e CustomEmoji) HTML() string {
	return fmt.Sprintf(`<tg-emoji emoji-id="%d">%s</tg-emoji>`, e.ID, e.Fallback)
}

func (e CustomEmoji) RichText() tl.Dynamic {
	return tl.Dynamic{
		Name: "textCustomEmoji",
		Fields: map[string]any{
			"document_id": e.ID,
			"alt":         e.Fallback,
		},
	}
}

var Icons = struct {
	Sparkle  CustomEmoji
	Rocket   CustomEmoji
	Shield   CustomEmoji
	Terminal CustomEmoji
	Group    CustomEmoji
	Check    CustomEmoji
	Warning  CustomEmoji
	Account  CustomEmoji
}{
	Sparkle:  CustomEmoji{ID: 5368324170671202286, Fallback: "✨"},
	Rocket:   CustomEmoji{ID: 5372917041193828849, Fallback: "🚀"},
	Shield:   CustomEmoji{ID: 5373107480043724304, Fallback: "🛡️"},
	Terminal: CustomEmoji{ID: 5208968969750330825, Fallback: "⚡"},
	Group:    CustomEmoji{ID: 6032594876506312598, Fallback: "👥"},
	Check:    CustomEmoji{ID: 6138879610386912023, Fallback: "✅"},
	Warning:  CustomEmoji{ID: 5416032847783799335, Fallback: "⚠️"},
	Account:  CustomEmoji{ID: 5415968693857298117, Fallback: "👤"},
}

func NormalizeTGEmoji(source string) string {
	const openTag = "<tg-emoji"
	const closeTag = "</tg-emoji>"
	if strings.Index(source, openTag) < 0 {
		return source
	}
	var out strings.Builder
	out.Grow(len(source) + 16)
	pos := 0
	for {
		idx := strings.Index(source[pos:], openTag)
		if idx < 0 {
			out.WriteString(source[pos:])
			break
		}
		idx += pos
		out.WriteString(source[pos:idx])

		gt := strings.IndexByte(source[idx:], '>')
		if gt < 0 {
			out.WriteString(source[idx:])
			break
		}
		gt += idx
		end := strings.Index(source[gt+1:], closeTag)
		if end < 0 {
			out.WriteString(source[idx:])
			break
		}
		end += gt + 1

		id, ok := extractEmojiID(source[idx+len(openTag) : gt])
		if !ok {
			out.WriteString(source[idx : end+len(closeTag)])
		} else {
			out.WriteString(`<a href="tg://emoji?id=`)
			out.WriteString(id)
			out.WriteString(`">`)
			out.WriteString(source[gt+1 : end])
			out.WriteString(`</a>`)
		}
		pos = end + len(closeTag)
	}
	return out.String()
}

func extractEmojiID(attrs string) (string, bool) {
	const key = "emoji-id="
	i := strings.Index(attrs, key)
	if i < 0 {
		return "", false
	}
	s := attrs[i+len(key):]
	if len(s) < 3 || (s[0] != '"' && s[0] != '\'') {
		return "", false
	}
	q := s[0]
	end := strings.IndexByte(s[1:], q)
	if end <= 0 {
		return "", false
	}
	id := s[1 : 1+end]
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return "", false
	}
	return id, true
}

func ParseHTML(source string) (string, []any, error) {
	doc, err := formathtml.Parse(NormalizeTGEmoji(source))
	if err != nil {
		return "", nil, err
	}
	ents := make([]any, 0, len(doc.Entities))
	for _, ent := range doc.Entities {
		ents = append(ents, ent)
	}
	return doc.Text, ents, nil
}

func Plain(s string) tl.Dynamic {
	return tl.Dynamic{Name: "textPlain", Fields: map[string]any{"text": s}}
}

func Bold(inner tl.Dynamic) tl.Dynamic {
	return tl.Dynamic{Name: "textBold", Fields: map[string]any{"text": inner}}
}

func Code(inner tl.Dynamic) tl.Dynamic {
	return tl.Dynamic{Name: "textFixed", Fields: map[string]any{"text": inner}}
}

func Emoji(e CustomEmoji) tl.Dynamic { return e.RichText() }

// Mention builds a Layer 236 textMention#cd24cf44 node (e.g. "@username").
func Mention(username string) tl.Dynamic {
	u := strings.TrimPrefix(strings.TrimSpace(username), "@")
	return tl.Dynamic{Name: "textMention", Fields: map[string]any{"text": Plain("@" + u)}}
}

// MentionName builds a Layer 236 textMentionName#1a9fbfc clickable mention by user_id.
func MentionName(label string, userID int64) tl.Dynamic {
	return tl.Dynamic{Name: "textMentionName", Fields: map[string]any{"text": Plain(label), "user_id": userID}}
}

// URL builds a Layer 236 textUrl#3c2884c1 clickable link node (supports https:// and tg:// URLs).
func URL(inner tl.Dynamic, url string) tl.Dynamic {
	return tl.Dynamic{
		Name: "textUrl",
		Fields: map[string]any{
			"text":       inner,
			"url":        url,
			"webpage_id": int64(0),
		},
	}
}

// Date builds a Bot API 9.5+ textDate#a5b45e2b RichText node.
func Date(unixSec int32, label string, relative, shortDate, shortTime bool) tl.Dynamic {
	flags := int32(0)
	fields := map[string]any{
		"text": Plain(label),
		"date": unixSec,
	}
	if relative {
		flags |= 1 << 0
		fields["relative"] = true
	}
	if shortTime {
		flags |= 1 << 1
		fields["short_time"] = true
	}
	if shortDate {
		flags |= 1 << 3
		fields["short_date"] = true
	}
	fields["flags"] = flags
	return tl.Dynamic{Name: "textDate", Fields: fields}
}

// TonAddress builds a Bot API 10.4 textTonAddress#3cd2a36a RichText node.
func TonAddress(address string) tl.Dynamic {
	return tl.Dynamic{Name: "textTonAddress", Fields: map[string]any{"text": Plain(address)}}
}

func Concat(parts ...tl.Dynamic) tl.Dynamic {
	items := make([]any, 0, len(parts))
	for _, p := range parts {
		items = append(items, p)
	}
	return tl.Dynamic{Name: "textConcat", Fields: map[string]any{"texts": items}}
}

// Message builds a Layer 236 InputRichMessage with optional HTML fallback.
type Message struct {
	blocks   []any
	fallback string
}

func NewMessage() *Message { return &Message{} }

func (m *Message) FallbackHTML(html string) *Message {
	m.fallback = html
	return m
}

func (m *Message) Title(parts ...tl.Dynamic) *Message {
	m.blocks = append(m.blocks, tl.Dynamic{Name: "pageBlockHeading1", Fields: map[string]any{"text": wrap(parts...)}})
	return m
}

func (m *Message) Paragraph(parts ...tl.Dynamic) *Message {
	m.blocks = append(m.blocks, tl.Dynamic{Name: "pageBlockParagraph", Fields: map[string]any{"text": wrap(parts...)}})
	return m
}

func (m *Message) Blockquote(collapsed bool, caption tl.Dynamic, parts ...tl.Dynamic) *Message {
	flags := int32(0)
	fields := map[string]any{"text": wrap(parts...), "caption": caption}
	if collapsed {
		flags |= 1 << 0
		fields["collapsed"] = true
	}
	fields["flags"] = flags
	m.blocks = append(m.blocks, tl.Dynamic{Name: "pageBlockBlockquote", Fields: fields})
	return m
}

func (m *Message) CodeBlock(lang, code string) *Message {
	m.blocks = append(m.blocks, tl.Dynamic{
		Name:   "pageBlockPreformatted",
		Fields: map[string]any{"text": Plain(code), "language": lang},
	})
	return m
}

// Thinking appends a Bot API 10.2+ AI reasoning block (pageBlockThinking#3c29a3e2).
func (m *Message) Thinking(parts ...tl.Dynamic) *Message {
	m.blocks = append(m.blocks, tl.Dynamic{
		Name:   "pageBlockThinking",
		Fields: map[string]any{"text": wrap(parts...)},
	})
	return m
}

// TableCell represents one cell inside a Layer 236 RichMessage pageBlockTable.
type TableCell struct {
	Text   tl.Dynamic
	Header bool
	Center bool
	Right  bool
}

// Table appends a Bot API 10.2/10.3 structured table (pageBlockTable#bf4dea82).
func (m *Message) Table(title string, bordered, striped, compact bool, rows [][]TableCell) *Message {
	flags := int32(0)
	fields := map[string]any{
		"title": Plain(title),
	}
	if bordered {
		flags |= 1 << 0
		fields["bordered"] = true
	}
	if striped {
		flags |= 1 << 1
		fields["striped"] = true
	}
	if compact {
		flags |= 1 << 2
		fields["compact"] = true
	}
	tlRows := make([]any, 0, len(rows))
	for _, row := range rows {
		tlCells := make([]any, 0, len(row))
		for _, cell := range row {
			cf := int32(1 << 7) // text present
			cFields := map[string]any{"text": cell.Text}
			if cell.Header {
				cf |= 1 << 0
				cFields["header"] = true
			}
			if cell.Center {
				cf |= 1 << 3
				cFields["align_center"] = true
			}
			if cell.Right {
				cf |= 1 << 4
				cFields["align_right"] = true
			}
			cFields["flags"] = cf
			tlCells = append(tlCells, tl.Dynamic{Name: "pageTableCell", Fields: cFields})
		}
		tlRows = append(tlRows, tl.Dynamic{Name: "pageTableRow", Fields: map[string]any{"cells": tlCells}})
	}
	fields["flags"] = flags
	fields["rows"] = tlRows
	m.blocks = append(m.blocks, tl.Dynamic{Name: "pageBlockTable", Fields: fields})
	return m
}

func (m *Message) List(items ...tl.Dynamic) *Message {
	list := make([]any, 0, len(items))
	for _, it := range items {
		list = append(list, tl.Dynamic{
			Name:   "pageListItemText",
			Fields: map[string]any{"flags": int32(0), "text": it},
		})
	}
	m.blocks = append(m.blocks, tl.Dynamic{Name: "pageBlockList", Fields: map[string]any{"items": list}})
	return m
}

// CheckItem describes one Layer 236 checkbox item inside pageBlockList.
type CheckItem struct {
	Text    tl.Dynamic
	Checked bool
}

// Checklist appends a Layer 236 native checkbox list (pageListItemText#2f58683c
// with checkbox:flags.0?true and optional checked:flags.1?true).
func (m *Message) Checklist(items ...CheckItem) *Message {
	list := make([]any, 0, len(items))
	for _, it := range items {
		flags := int32(1 << 0) // checkbox
		fields := map[string]any{"checkbox": true, "text": it.Text}
		if it.Checked {
			flags |= 1 << 1 // checked
			fields["checked"] = true
		}
		fields["flags"] = flags
		list = append(list, tl.Dynamic{Name: "pageListItemText", Fields: fields})
	}
	m.blocks = append(m.blocks, tl.Dynamic{Name: "pageBlockList", Fields: map[string]any{"items": list}})
	return m
}

func (m *Message) BuildTL() tl.Dynamic {
	return tl.Dynamic{
		Name:   "inputRichMessage",
		Fields: map[string]any{"flags": int32(0), "blocks": m.blocks},
	}
}

func (m *Message) RawFallbackHTML() string {
	return m.fallback
}

func (m *Message) FallbackText() (string, []any, error) {
	if m.fallback == "" {
		return "", nil, nil
	}
	return ParseHTML(m.fallback)
}

func wrap(parts ...tl.Dynamic) tl.Dynamic {
	if len(parts) == 0 {
		return tl.Dynamic{Name: "textEmpty", Fields: map[string]any{}}
	}
	if len(parts) == 1 {
		return parts[0]
	}
	return Concat(parts...)
}
