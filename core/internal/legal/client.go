package legal

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

const (
	maxPageBytes = 12 << 20
	userAgent    = "open-data-client/1.0"
)

var (
	// ErrUpstream — lex.uz javob bermadi yoki javobi kutilgan shaklda emas.
	ErrUpstream = errors.New("lex.uz dan olib bo'lmadi")
	// ErrNoDocument — lex.uz da bunday hujjat yo'q.
	ErrNoDocument = errors.New("lex.uz da bunday hujjat topilmadi")
)

// Client — lex.uz ochiq sahifalarining mijozi. So'rovlar orasida tanaffus qilinadi.
type Client struct {
	base  string
	http  *http.Client
	pause time.Duration
}

func NewClient(baseURL string, pause time.Duration) *Client {
	return &Client{
		base:  strings.TrimRight(baseURL, "/"),
		pause: pause,
		http: &http.Client{
			Timeout: 45 * time.Second,
			CheckRedirect: func(r *http.Request, via []*http.Request) error {
				if len(via) > 3 || r.URL.Host != via[0].URL.Host {
					return errors.New("boshqa manzilga yo'naltirish rad etildi")
				}
				return nil
			},
		},
	}
}

func (c *Client) get(ctx context.Context, path string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.base+path, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", userAgent)
	res, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return "", ctx.Err()
		}
		return "", fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	defer res.Body.Close()
	switch {
	case res.StatusCode == http.StatusNotFound:
		return "", ErrNoDocument
	case res.StatusCode != http.StatusOK:
		return "", fmt.Errorf("%w: HTTP %d", ErrUpstream, res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxPageBytes+1))
	if err != nil {
		return "", fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	if len(b) > maxPageBytes {
		return "", fmt.Errorf("%w: sahifa juda katta", ErrUpstream)
	}
	return string(b), nil
}

// Feed yangi hujjatlar lentasi.
func (c *Client) Feed(ctx context.Context) ([]Announcement, error) {
	body, err := c.get(ctx, "/uz/rss")
	if err != nil {
		return nil, err
	}
	out, err := ParseFeed(body)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	return out, nil
}

// Document hujjat sahifasini o'qiydi.
func (c *Client) Document(ctx context.Context, lexID int64) (*Document, error) {
	body, err := c.get(ctx, "/uz/docs/"+strconv.FormatInt(lexID, 10))
	if err != nil {
		return nil, err
	}
	d, err := ParseDocument(lexID, body)
	if err != nil && !errors.Is(err, ErrUnsupported) {
		return nil, fmt.Errorf("%w: %v", ErrUpstream, err)
	}
	return d, err
}

// wait so'rovlar orasidagi tanaffus.
func (c *Client) wait(ctx context.Context) error {
	if c.pause == 0 {
		return ctx.Err()
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(c.pause):
		return nil
	}
}
