package heartbeat

// SpanBuilder works out spans from heartbeats handed to it one at a time, in
// time order, so a long history needn't sit in memory. The rule is the one
// ComputeSpans documents. Neighbouring spans that match in every way are
// joined, but never past a quarter of an hour, so each one still belongs to
// the hour and day it started in, in every time zone.
type SpanBuilder struct {
	// Files keeps each span's file and branch. Without them far more spans
	// join up, so leave it off unless those are shown.
	Files   bool
	timeout float64
	prev    Span
	any     bool
	spans   []Span
	seen    map[string]string
}

const joinWithin = 15 * 60

func NewSpanBuilder(timeout float64) *SpanBuilder {
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	return &SpanBuilder{timeout: timeout, seen: map[string]string{}}
}

func (b *SpanBuilder) Add(h Heartbeat) {
	if b.any {
		if d := min(h.Time-b.prev.Start, b.timeout); d > 0 {
			b.prev.Duration = d
			b.put(b.prev)
		}
	}
	b.any = true
	if !b.Files {
		h.Entity, h.Branch = "", ""
	}
	b.prev = Span{Start: h.Time, Project: b.same(h.Project), Branch: b.same(h.Branch), Language: b.same(h.Language),
		Editor: b.same(h.Editor), OS: b.same(h.OS), Category: b.same(h.Category), Machine: b.same(h.Machine), Entity: b.same(h.Entity)}
}

func (b *SpanBuilder) put(sp Span) {
	if n := len(b.spans); n > 0 {
		last := &b.spans[n-1]
		x := sp
		x.Start, x.Duration = last.Start, last.Duration
		if x == *last && last.Start+last.Duration >= sp.Start-1e-6 && int64(last.Start)/joinWithin == int64(sp.Start)/joinWithin {
			last.Duration = sp.Start + sp.Duration - last.Start
			return
		}
	}
	b.spans = append(b.spans, sp)
}

// same returns one shared copy of equal strings: a history names the same few
// projects and files over and over.
func (b *SpanBuilder) same(s string) string {
	if s == "" {
		return ""
	}
	if v, ok := b.seen[s]; ok {
		return v
	}
	b.seen[s] = s
	return s
}

// Len is how many spans there are so far.
func (b *SpanBuilder) Len() int { return len(b.spans) }

// Spans returns them. The last heartbeat adds nothing: no other follows it.
func (b *SpanBuilder) Spans() []Span { return b.spans }
