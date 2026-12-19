package ask

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Model — tizim infratuzilmasida ishlaydigan ochiq litsenziyali til modeli. OpenAI formatidagi
// /v1/chat/completions manzili: llama.cpp, vLLM va Ollama serverlari shu formatni qo'llaydi.
type Model struct {
	url, name, key string
	http           *http.Client
}

func NewModel(baseURL, name, key string, timeout time.Duration) *Model {
	return &Model{url: strings.TrimRight(baseURL, "/") + "/chat/completions", name: name, key: key, http: &http.Client{Timeout: timeout}}
}

// prompt modelga beriladigan o'zgarmas qism. Server uni keshlaydi, shuning uchun savol alohida xabarda boradi.
func prompt(f *facts, c Catalog) string {
	var b strings.Builder
	b.WriteString(`You convert a user's question (Uzbek, Russian or English) into a JSON query for a statistics system about the 14 regions of Uzbekistan. You never answer the question yourself.
Topics:
region: how one region is doing, its score or rank (needs regions; direction optional)
ranking: which regions are highest or lowest (direction or indicator optional; order high or low)
value: the value of one indicator in a region (needs indicator and regions)
compare: two or more regions (needs regions)
inequality: the gap between regions, ITI index
weak / strong: weak or strong sides of one region, problems, causes of a low score
change: change over the years (regions optional; order high for growth, low for decline)
forecast: the future
risk: risk zones
documents: laws, decrees, resolutions, assignments (words: Uzbek Latin keywords)
about: what a term means, or who you are (term: assistant, hithi, iti, clusters, goalposts, method, sources, compass, directions)
none: anything the system has no data on, such as weather, people, prices, other countries, or an indicator that is not in the list
If you are not sure, choose none. Use only codes from the lists.
Regions:
`)
	for _, r := range f.regions {
		fmt.Fprintf(&b, "%d %s\n", r.code, r.name[0])
	}
	b.WriteString("Directions:\n")
	for _, d := range f.directions {
		fmt.Fprintf(&b, "%s %s\n", d.code, d.name[0])
	}
	b.WriteString("Indicators:\n")
	for _, i := range c.Indicators {
		fmt.Fprintf(&b, "%s %s\n", i.Code, i.Names[0])
	}
	return b.String()
}

var querySchema = func() json.RawMessage {
	topics := make([]string, len(Topics))
	for i, t := range Topics {
		topics[i] = string(t)
	}
	text := map[string]any{"type": "string"}
	b, _ := json.Marshal(map[string]any{
		"type": "object", "additionalProperties": false,
		"required": []string{"topic", "regions", "direction", "indicator", "year", "order", "term", "words"},
		"properties": map[string]any{
			"topic":     map[string]any{"type": "string", "enum": topics},
			"regions":   map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "maxItems": 5},
			"direction": text, "indicator": text, "year": map[string]any{"type": "integer"},
			"order": map[string]any{"type": "string", "enum": []string{"", "high", "low"}},
			"term":  text, "words": map[string]any{"type": "string", "maxLength": 80},
		},
	})
	return b
}()

// Understand savolni Query ga o'giradi. Natija chaqiruvchi tomonda reyestr bilan tekshiriladi.
func (m *Model) Understand(ctx context.Context, question, system string) (Query, error) {
	body, err := json.Marshal(map[string]any{
		"model": m.name, "temperature": 0, "max_tokens": 200,
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": question}},
		"response_format": map[string]any{"type": "json_schema",
			"json_schema": map[string]any{"name": "query", "strict": true, "schema": querySchema}},
	})
	if err != nil {
		return Query{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.url, bytes.NewReader(body))
	if err != nil {
		return Query{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if m.key != "" {
		req.Header.Set("Authorization", "Bearer "+m.key)
	}
	res, err := m.http.Do(req)
	if err != nil {
		return Query{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return Query{}, err
	}
	if res.StatusCode != http.StatusOK {
		return Query{}, fmt.Errorf("til modeli: HTTP %d", res.StatusCode)
	}
	var reply struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return Query{}, fmt.Errorf("til modeli javobi: %w", err)
	}
	if len(reply.Choices) == 0 {
		return Query{}, fmt.Errorf("til modeli bo'sh javob qaytardi")
	}
	var q Query
	if err := json.Unmarshal([]byte(reply.Choices[0].Message.Content), &q); err != nil {
		return Query{}, fmt.Errorf("til modeli so'rovi: %w", err)
	}
	return q, nil
}
