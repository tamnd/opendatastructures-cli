// Package opendatastructures is the library behind the opendatastructures command line:
// the HTTP client, request shaping, and the typed data models for the Open Data
// Structures book at opendatastructures.org.
//
// The Client here is the spine every command shares. It sets a real
// User-Agent, paces requests so a busy session stays polite, and retries the
// transient failures (429 and 5xx) that any public site throws under load.
package opendatastructures

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// DefaultUserAgent identifies the client to opendatastructures.org.
const DefaultUserAgent = "opendatastructures/dev (+https://github.com/tamnd/opendatastructures-cli)"

// Host is the site this client talks to.
const Host = "opendatastructures.org"

// BaseURL is the root every request is built from.
const BaseURL = "https://" + Host

// Client talks to opendatastructures.org over HTTP.
type Client struct {
	HTTP      *http.Client
	UserAgent string
	// Rate is the minimum gap between requests. Zero means no pacing.
	Rate    time.Duration
	Retries int

	last time.Time
}

// NewClient returns a Client with sensible defaults: a 30s timeout, a 500ms
// minimum gap between requests, and three retries on transient errors.
func NewClient() *Client {
	return &Client{
		HTTP:      &http.Client{Timeout: 30 * time.Second},
		UserAgent: DefaultUserAgent,
		Rate:      500 * time.Millisecond,
		Retries:   3,
	}
}

// Get fetches url and returns the response body. It paces and retries according
// to the client's settings.
func (c *Client) Get(ctx context.Context, url string) ([]byte, error) {
	var lastErr error
	for attempt := 0; attempt <= c.Retries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(backoff(attempt)):
			}
		}
		body, retry, err := c.do(ctx, url)
		if err == nil {
			return body, nil
		}
		lastErr = err
		if !retry {
			return nil, err
		}
	}
	return nil, fmt.Errorf("get %s: %w", url, lastErr)
}

func (c *Client) do(ctx context.Context, url string) (body []byte, retry bool, err error) {
	c.pace()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, false, err
	}
	req.Header.Set("User-Agent", c.UserAgent)

	resp, err := c.HTTP.Do(req)
	if err != nil {
		return nil, true, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
		return nil, true, fmt.Errorf("http %d", resp.StatusCode)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("http %d", resp.StatusCode)
	}

	b, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, true, err
	}
	return b, false, nil
}

// pace blocks until at least Rate has passed since the previous request.
func (c *Client) pace() {
	if c.Rate <= 0 {
		return
	}
	if wait := c.Rate - time.Since(c.last); wait > 0 {
		time.Sleep(wait)
	}
	c.last = time.Now()
}

func backoff(attempt int) time.Duration {
	d := time.Duration(attempt) * 500 * time.Millisecond
	if d > 5*time.Second {
		d = 5 * time.Second
	}
	return d
}

// Page is a scaffold stub kept for URI driver compatibility (domain.go).
type Page struct {
	ID    string `json:"id" kit:"id"`
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty" kit:"body"`
}

// GetPage fetches one page by its path and returns it as a record.
func (c *Client) GetPage(ctx context.Context, path string) (*Page, error) {
	path = strings.Trim(path, "/")
	url := BaseURL + "/" + path
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	return &Page{ID: path, URL: url, Title: path, Body: pageText(body)}, nil
}

// PageLinks fetches a page and returns the same-host pages it links to.
func (c *Client) PageLinks(ctx context.Context, path string, limit int) ([]*Page, error) {
	path = strings.Trim(path, "/")
	body, err := c.Get(ctx, BaseURL+"/"+path)
	if err != nil {
		return nil, err
	}
	var out []*Page
	seen := map[string]bool{}
	for _, p := range linkPaths(body) {
		if seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, &Page{ID: p, URL: BaseURL + "/" + p})
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

var (
	hrefRE = regexp.MustCompile(`href="(/[^":#?]+)"`)
	tagRE  = regexp.MustCompile(`<[^>]+>`)

	// linkRe matches uppercase <A HREF="...">text</A> as used in opendatastructures.org HTML.
	linkRe = regexp.MustCompile(`(?i)<A[^>]+HREF="([^"]+)"[^>]*>([^<]+)</A>`)
	numRe  = regexp.MustCompile(`^(\d+)\.\s+(.+)$`)
)

// linkPaths pulls the relative link targets out of an HTML response.
func linkPaths(body []byte) []string {
	var out []string
	for _, m := range hrefRE.FindAllSubmatch(body, -1) {
		if p := strings.Trim(string(m[1]), "/"); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// pageText reduces an HTML response to a short plain-text preview.
func pageText(body []byte) string {
	s := strings.Join(strings.Fields(tagRE.ReplaceAllString(string(body), " ")), " ")
	if len(s) > 500 {
		s = s[:500]
	}
	return s
}

// Chapters fetches the chapter list for the given language edition.
// lang must be one of "python", "java", "cpp". Defaults to "python".
func (c *Client) Chapters(ctx context.Context, lang string) ([]*Chapter, error) {
	if lang == "" {
		lang = "python"
	}
	url := fmt.Sprintf("%s/ods-%s/Contents.html", BaseURL, lang)
	return chaptersFromURL(ctx, c, url, lang)
}

// chaptersFromURL fetches the given Contents.html URL and parses numbered chapters.
// It is extracted so tests can point it at a local test server.
func chaptersFromURL(ctx context.Context, c *Client, url, lang string) ([]*Chapter, error) {
	body, err := c.Get(ctx, url)
	if err != nil {
		return nil, err
	}
	html := string(body)
	matches := linkRe.FindAllStringSubmatch(html, -1)
	seen := map[int]bool{}
	var chapters []*Chapter
	rank := 1
	for _, m := range matches {
		href := m[1]
		title := strings.TrimSpace(m[2])
		nm := numRe.FindStringSubmatch(title)
		if nm == nil {
			continue
		}
		num, _ := strconv.Atoi(nm[1])
		if seen[num] {
			continue
		}
		seen[num] = true
		base := BaseURL
		// When testing against a local server the URL carries the base already.
		if strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://") {
			// Extract base from url prefix up to /ods-.
			if idx := strings.Index(url, "/ods-"); idx >= 0 {
				base = url[:idx]
			}
		}
		fullURL := fmt.Sprintf("%s/ods-%s/%s", base, lang, href)
		chapters = append(chapters, &Chapter{
			Rank:   rank,
			Number: num,
			Title:  nm[2],
			Lang:   lang,
			URL:    fullURL,
		})
		rank++
	}
	if len(chapters) == 0 {
		return nil, fmt.Errorf("no chapters found")
	}
	return chapters, nil
}
