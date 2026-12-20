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

// Model — OpenAI formatidagi /chat/completions manzili va vosita chaqirish (tools) imkoniga ega til modeli.
// Bulutdagi xizmat ham, o'z serverimizdagi vLLM yoki llama.cpp ham mos keladi.
type Model struct {
	url, name, key string
	http           *http.Client
}

func NewModel(baseURL, name, key string, timeout time.Duration) *Model {
	return &Model{url: strings.TrimRight(baseURL, "/") + "/chat/completions", name: name, key: key, http: &http.Client{Timeout: timeout}}
}

// call — model tanlagan vosita va uning argumentlari.
type call struct {
	Tool string
	Args args
}

// Choose savol uchun vositalarni tanlatadi. Vositalar shu tizimda bajariladi, natijasi modelga qaytarilmaydi.
func (m *Model) Choose(ctx context.Context, system, question string, tools json.RawMessage) ([]call, error) {
	body, err := json.Marshal(map[string]any{
		"model": m.name, "temperature": 0, "max_tokens": 1000,
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": question}},
		"tools":    tools, "tool_choice": "required",
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if m.key != "" {
		req.Header.Set("Authorization", "Bearer "+m.key)
	}
	res, err := m.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("til modeli: HTTP %d", res.StatusCode)
	}
	var reply struct {
		Choices []struct {
			Message struct {
				ToolCalls []struct {
					Function struct {
						Name      string `json:"name"`
						Arguments string `json:"arguments"`
					} `json:"function"`
				} `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return nil, fmt.Errorf("til modeli javobi: %w", err)
	}
	if len(reply.Choices) == 0 || len(reply.Choices[0].Message.ToolCalls) == 0 {
		return nil, fmt.Errorf("til modeli vosita tanlamadi")
	}
	var out []call
	for _, t := range reply.Choices[0].Message.ToolCalls {
		c := call{Tool: t.Function.Name}
		if s := strings.TrimSpace(t.Function.Arguments); s != "" {
			if err := json.Unmarshal([]byte(s), &c.Args); err != nil {
				return nil, fmt.Errorf("vosita argumentlari: %w", err)
			}
		}
		out = append(out, c)
	}
	return out, nil
}
