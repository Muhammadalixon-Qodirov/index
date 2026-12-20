package ask

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// Model — OpenAI formatidagi /chat/completions manzili va vosita chaqirish (tools) imkoniga ega til modeli.
// Bulutdagi xizmat ham, o'z serverimizdagi vLLM yoki llama.cpp ham mos keladi.
type Model struct {
	url, key string
	names    []string // birinchisi reja tuzadi, qolganlari u javob bermaganda ishlaydi
	http     *http.Client

	mu   sync.Mutex
	memo map[[32]byte]message // savol matni emas, so'rov xeshi bo'yicha: takror savol limitni sarflamaydi
}

const maxMemo = 500

// NewModel name vergul bilan ajratilgan bir nechta model nomi bo'lishi mumkin.
func NewModel(baseURL, name, key string, timeout time.Duration) *Model {
	var names []string
	for n := range strings.SplitSeq(name, ",") {
		if n = strings.TrimSpace(n); n != "" {
			names = append(names, n)
		}
	}
	return &Model{url: strings.TrimRight(baseURL, "/") + "/chat/completions", names: names, key: key, http: &http.Client{Timeout: timeout},
		memo: map[[32]byte]message{}}
}

// step — rejaning bitta qadami: vosita va uning argumentlari.
type step struct {
	Tool string `json:"tool"`
	args
}

type message struct {
	Content   string `json:"content"`
	ToolCalls []struct {
		Function struct {
			Name      string `json:"name"`
			Arguments string `json:"arguments"`
		} `json:"function"`
	} `json:"tool_calls"`
}

// Plan savol uchun qadamlar rejasini oladi. Vositalar shu tizimda bajariladi. accept rad etgan reja o'rniga
// keyingi modeldan so'raladi.
func (m *Model) Plan(ctx context.Context, system, question string, tool json.RawMessage, accept func([]step) error) ([]step, error) {
	var out []step
	err := m.try(ctx, m.names, system, question, func(x message) error {
		if len(x.ToolCalls) == 0 {
			return errors.New("reja yo'q")
		}
		var in struct {
			Steps []step `json:"steps"`
		}
		if err := json.Unmarshal([]byte(x.ToolCalls[0].Function.Arguments), &in); err != nil {
			return fmt.Errorf("reja argumentlari: %w", err)
		}
		if len(in.Steps) == 0 {
			return errors.New("reja bo'sh")
		}
		out = in.Steps
		return accept(out)
	}, map[string]any{"tools": tool, "tool_choice": "required", "max_tokens": 1200})
	return out, err
}

// Conclude tayyor natijalardan qisqa xulosa yozdiradi. accept raqamlarni tekshiradi: o'tmasa xulosa olinmaydi.
func (m *Model) Conclude(ctx context.Context, system, results string, accept func(string) error) (string, error) {
	names := slices.Clone(m.names)
	slices.Reverse(names) // reja tuzadigan modelning limiti band qilinmaydi
	out := ""
	err := m.try(ctx, names, system, results, func(x message) error {
		out = strings.Join(strings.Fields(strings.ReplaceAll(x.Content, "**", "")), " ")
		if out == "" {
			return errors.New("xulosa bo'sh")
		}
		return accept(out)
	}, map[string]any{"max_tokens": 900})
	if err != nil {
		return "", err
	}
	return out, nil
}

// try modellarni navbat bilan sinaydi: birinchi yaroqli javob olinadi.
func (m *Model) try(ctx context.Context, names []string, system, user string, use func(message) error, more map[string]any) error {
	var errs []error
	id := sha256.Sum256([]byte(system + "\x00" + user))
	m.mu.Lock()
	x, ok := m.memo[id]
	m.mu.Unlock()
	if ok && use(x) == nil {
		return nil
	}
	for _, name := range names {
		x, err := m.send(ctx, name, system, user, more)
		if err == nil {
			err = use(x)
		}
		if err == nil {
			m.mu.Lock()
			if len(m.memo) >= maxMemo {
				clear(m.memo)
			}
			m.memo[id] = x
			m.mu.Unlock()
			return nil
		}
		errs = append(errs, fmt.Errorf("%s: %w", name, err))
	}
	return errors.Join(errs...)
}

func (m *Model) send(ctx context.Context, name, system, user string, more map[string]any) (message, error) {
	in := map[string]any{"model": name, "temperature": 0,
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": user}}}
	if strings.Contains(name, "gpt-oss") {
		in["reasoning_effort"] = "low"
	}
	maps.Copy(in, more)
	body, err := json.Marshal(in)
	if err != nil {
		return message{}, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.url, bytes.NewReader(body))
	if err != nil {
		return message{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	if m.key != "" {
		req.Header.Set("Authorization", "Bearer "+m.key)
	}
	res, err := m.http.Do(req)
	if err != nil {
		return message{}, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return message{}, err
	}
	if res.StatusCode != http.StatusOK {
		return message{}, fmt.Errorf("HTTP %d", res.StatusCode)
	}
	var reply struct {
		Choices []struct {
			Message message `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil {
		return message{}, err
	}
	if len(reply.Choices) == 0 {
		return message{}, errors.New("javob bo'sh")
	}
	return reply.Choices[0].Message, nil
}
