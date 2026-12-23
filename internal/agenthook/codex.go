package agenthook

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
)

// codexTokens is token use as Codex writes it. Input counts the cached and
// newly cached tokens too, and output counts the reasoning.
type codexTokens struct {
	Input      int64 `json:"input_tokens"`
	Cached     int64 `json:"cached_input_tokens"`
	CacheWrite int64 `json:"cache_write_input_tokens"`
	Output     int64 `json:"output_tokens"`
}

func (t codexTokens) minus(o codexTokens) codexTokens {
	return codexTokens{t.Input - o.Input, t.Cached - o.Cached, t.CacheWrite - o.CacheWrite, t.Output - o.Output}
}

type codexLine struct {
	Type    string `json:"type"`
	Payload struct {
		Type     string       `json:"type"`
		ID       string       `json:"id"`
		Forked   string       `json:"forked_from_id"`
		Model    string       `json:"model"`
		ThreadID string       `json:"thread_id"`
		Usage    *codexTokens `json:"usage"`
		Info     *struct {
			Total codexTokens `json:"total_token_usage"`
		} `json:"info"`
	} `json:"payload"`
}

// ReadCodexSession totals a Codex session file: tool calls, and tokens by
// model. Newer versions write one record per answer. Older ones write only a
// running total, so what it grew by goes to the model in use.
//
// A forked session starts with a copy of the one it came from, which was
// counted there. Its own part starts at the first record with its own id.
func ReadCodexSession(path string) (int64, map[string]Usage, error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil, err
	}
	defer f.Close()
	var (
		id, model       string
		forked, records bool
		tools           int64
		total           codexTokens
		usage           = map[string]Usage{}
	)
	add := func(model string, t codexTokens) {
		if model == "" || t == (codexTokens{}) {
			return
		}
		p := usage[model]
		usage[model] = Usage{p.Input + max(0, t.Input-t.Cached-t.CacheWrite), p.Output + t.Output, p.CacheWrite + t.CacheWrite, p.CacheRead + t.Cached}
	}
	r := bufio.NewReaderSize(f, 1<<16)
	for {
		b, err := r.ReadBytes('\n')
		var l codexLine
		if codexCounts(b) && json.Unmarshal(b, &l) == nil {
			p := l.Payload
			switch l.Type {
			case "session_meta":
				if id == "" {
					id, forked = p.ID, p.Forked != ""
				}
			case "turn_context":
				model = p.Model
			case "token_usage_record":
				if p.ThreadID == id && p.Usage != nil {
					records = true
					if p.Model == "" {
						p.Model = model
					}
					add(p.Model, *p.Usage)
				}
			case "event_msg":
				if p.Type == "token_count" && p.Info != nil && !records && !forked {
					grew := p.Info.Total.minus(total)
					if grew.Input < 0 || grew.Output < 0 {
						grew = p.Info.Total // it started again from zero
					}
					total = p.Info.Total
					add(model, grew)
				}
			case "response_item":
				if strings.HasSuffix(p.Type, "_call") && (records || !forked) {
					tools++
				}
			}
		}
		if err == io.EOF {
			return tools, usage, nil
		}
		if err != nil {
			return 0, nil, err
		}
	}
}

// codexCounts says whether a line may hold something to count, so that long
// messages and tool output are not parsed.
func codexCounts(line []byte) bool {
	for _, s := range []string{`"session_meta"`, `"turn_context"`, `"token_usage_record"`, `"token_count"`, `_call"`} {
		if bytes.Contains(line, []byte(s)) {
			return true
		}
	}
	return false
}
