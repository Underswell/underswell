package termobs

import (
	"bytes"
	"encoding/json"
)

// The bounds of the type print.
const (
	MaxTypes    = 64 // distinct types kept per list; later ones are only counted
	maxTypeText = 64 // bytes of a type kept, its start
)

// Types counts, in memory, the distinct event types and item types of one Codex attempt's stdout
// lines, each with its count, in first-seen order. An event type counts once per line; an item type
// counts once per item id, or once per line for an item with no id. It keeps types and counts only:
// no payload, argument, file content or token. It makes no judgment; nothing it produces reaches
// the ledger, the evidence, a gate or a verdict.
type Types struct {
	events, items typeList
	itemIDs       map[string]bool
	malformed     int
}

type typeList struct {
	order   []string
	count   map[string]int
	omitted int
}

// NewTypes returns an empty type counter.
func NewTypes() *Types {
	return &Types{events: typeList{count: map[string]int{}}, items: typeList{count: map[string]int{}}, itemIDs: map[string]bool{}}
}

// typeEvent holds the only fields Types reads.
type typeEvent struct {
	Type string `json:"type"`
	Item *struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	} `json:"item"`
}

// Line counts one stdout line; a line that is not JSON is counted as malformed.
func (t *Types) Line(line []byte) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return
	}
	var ev typeEvent
	if err := json.Unmarshal(line, &ev); err != nil {
		t.malformed++
		return
	}
	t.events.add(shown(ev.Type, maxTypeText))
	if ev.Item == nil {
		return
	}
	if ev.Item.ID != "" {
		if t.itemIDs[ev.Item.ID] {
			return
		}
		t.itemIDs[ev.Item.ID] = true
	}
	t.items.add(shown(ev.Item.Type, maxTypeText))
}

// add counts a type; a new type past MaxTypes is only counted as omitted, once per line.
func (l *typeList) add(typ string) {
	if _, seen := l.count[typ]; !seen {
		if len(l.order) >= MaxTypes {
			l.omitted++
			return
		}
		l.order = append(l.order, typ)
	}
	l.count[typ]++
}

// Counts are the distinct event types and item types kept, the lines of types only counted past
// MaxTypes in both lists, and the lines that were not JSON.
func (t *Types) Counts() (events, items, omitted, malformed int) {
	return len(t.events.order), len(t.items.order), t.events.omitted + t.items.omitted, t.malformed
}

// Encode is one JSON line per event type, then one per item type, each list in first-seen order.
func (t *Types) Encode() []byte {
	var b bytes.Buffer
	for _, typ := range t.events.order {
		line, _ := json.Marshal(struct {
			Event string `json:"event"`
			Count int    `json:"count"`
		}{typ, t.events.count[typ]})
		b.Write(line)
		b.WriteByte('\n')
	}
	for _, typ := range t.items.order {
		line, _ := json.Marshal(struct {
			Item  string `json:"item"`
			Count int    `json:"count"`
		}{typ, t.items.count[typ]})
		b.Write(line)
		b.WriteByte('\n')
	}
	return b.Bytes()
}
