// Package stannp is a minimal client for the Stannp direct mail API
// (https://www.stannp.com/us/direct-mail-api/letters), used to post a campaign to subscribers
// as a physical letter.
package stannp

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	baseURLUS = "https://api-us1.stannp.com/v1"
	baseURLEU = "https://api-eu1.stannp.com/v1"

	// DefaultRateLimit is the free plan's limit: 10 requests a minute.
	DefaultRateLimit = 10
)

// Backoff for rate-limited (429), server (5xx) and network errors. Each wait is random between
// half and all of the base (jitter), unless Stannp says how long to wait. A retry resends the
// identical request with the same X-Idempotency-Key, so it can't post a letter twice.
var retryDelays = []time.Duration{10 * time.Second, 20 * time.Second, 40 * time.Second, 60 * time.Second, 60 * time.Second, 60 * time.Second}

// limiter spaces out every request made by this process, across all sends and API keys, and
// holds everything back when Stannp reports the minute's allowance is used up.
var limiter = struct {
	sync.Mutex
	next time.Time
}{}

// wait blocks until the next request may go out, spacing requests 60s/perMinute apart.
func wait(ctx context.Context, perMinute int) error {
	if perMinute < 1 {
		perMinute = DefaultRateLimit
	}
	gap := time.Minute / time.Duration(perMinute)

	limiter.Lock()
	now := time.Now()
	at := limiter.next
	if at.Before(now) {
		at = now
	}
	limiter.next = at.Add(gap)
	limiter.Unlock()

	return sleep(ctx, time.Until(at))
}

// holdUntil pushes every later request back to at least t.
func holdUntil(t time.Time) {
	limiter.Lock()
	if t.After(limiter.next) {
		limiter.next = t
	}
	limiter.Unlock()
}

func sleep(ctx context.Context, d time.Duration) error {
	if d <= 0 {
		return ctx.Err()
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Client talks to Stannp.
type Client struct {
	apiKey    string
	baseURL   string
	perMinute int
	http      *http.Client
}

// Recipient is the mailing address a letter is posted to.
type Recipient struct {
	FirstName string
	LastName  string
	Company   string
	Address1  string
	Address2  string
	City      string
	State     string
	Zipcode   string
	Country   string
}

// LetterOpts are the per-send options for a letter.
type LetterOpts struct {
	// Test renders a sample PDF without printing, posting or charging.
	Test bool
	// Duplex prints double-sided (Stannp's default).
	Duplex bool
	// Size is "US-LETTER" / "US-LETTER-XL-WINDOW" (US) or "A4" (EU). Empty uses the account default.
	Size string
	// Tags is a comma-separated list of reporting tags.
	Tags string
	// FirstClass posts the letter First Class (the FIRST_CLASS addon). Without it the letter
	// goes at the account's default, cheaper postage class.
	FirstClass bool
}

// Letter is the subset of Stannp's letter response that's useful to show.
type Letter struct {
	ID     json.Number `json:"id"`
	PDF    string      `json:"pdf"`
	Cost   json.Number `json:"cost"`
	Status string      `json:"status"`
	Format string      `json:"format"`
}

// Error is an API error.
type Error struct {
	HTTPStatus int
	Message    string
	// RetryAfter is how long Stannp asked us to wait, if it said.
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	return fmt.Sprintf("stannp: %s (HTTP %d)", e.Message, e.HTTPStatus)
}

func (e *Error) retryable() bool {
	return e.HTTPStatus == http.StatusTooManyRequests || e.HTTPStatus >= 500
}

// New returns a client for the given region ("us" or "eu") that makes at most perMinute
// requests a minute.
func New(apiKey, region string, perMinute int) *Client {
	base := baseURLUS
	if region == "eu" {
		base = baseURLEU
	}

	return &Client{
		apiKey:    apiKey,
		baseURL:   base,
		perMinute: perMinute,
		http:      &http.Client{Timeout: 90 * time.Second},
	}
}

// CreateLetter mail-merges the PDF with the recipient's address and (unless opts.Test) posts it.
// It waits its turn on the shared rate limiter and retries rate-limit, server and network
// errors with exponential backoff.
func (c *Client) CreateLetter(ctx context.Context, pdf []byte, fileName string, r Recipient, opts LetterOpts) (Letter, error) {
	body, contentType, idemKey, err := letterForm(pdf, fileName, r, opts)
	if err != nil {
		return Letter{}, err
	}

	for attempt := 0; ; attempt++ {
		if err := wait(ctx, c.perMinute); err != nil {
			return Letter{}, err
		}

		l, err := c.createLetter(ctx, body, contentType, idemKey)
		if err == nil {
			return l, nil
		}
		if ctx.Err() != nil {
			return Letter{}, ctx.Err()
		}

		var apiErr *Error
		isAPI := errors.As(err, &apiErr)
		if (isAPI && !apiErr.retryable()) || attempt >= len(retryDelays) {
			return Letter{}, err
		}

		base := retryDelays[attempt]
		d := base/2 + time.Duration(rand.Int64N(int64(base/2)+1))
		if isAPI && apiErr.RetryAfter > d {
			d = apiErr.RetryAfter
		}
		holdUntil(time.Now().Add(d))
	}
}

func (c *Client) createLetter(ctx context.Context, body []byte, contentType, idemKey string) (Letter, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/letters/create", bytes.NewReader(body))
	if err != nil {
		return Letter{}, err
	}
	// The API guide documents a `Key` header; the letters reference uses basic auth with the key
	// as the username. Send both.
	req.Header.Set("Key", c.apiKey)
	req.SetBasicAuth(c.apiKey, "")
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("X-Idempotency-Key", idemKey)

	resp, err := c.http.Do(req)
	if err != nil {
		return Letter{}, fmt.Errorf("error calling stannp: %w", err)
	}
	defer resp.Body.Close()

	// When the minute's allowance is used up, hold every request back until it resets.
	retryAfter := rateLimitWait(resp.Header)
	if retryAfter > 0 {
		holdUntil(time.Now().Add(retryAfter))
	}

	b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return Letter{}, fmt.Errorf("error reading stannp response: %w", err)
	}

	var r struct {
		Success bool            `json:"success"`
		Error   string          `json:"error"`
		Data    json.RawMessage `json:"data"`
	}
	jsonErr := json.Unmarshal(b, &r)

	// 409 is Stannp returning the original response to a repeated idempotency key: the letter
	// was already created by an earlier attempt.
	ok := resp.StatusCode < 300 || resp.StatusCode == http.StatusConflict
	if !ok || jsonErr != nil || !r.Success {
		msg := r.Error
		if msg == "" {
			msg = truncate(string(b), 300)
		}
		if resp.StatusCode == http.StatusTooManyRequests && retryAfter == 0 {
			retryAfter = time.Minute
		}
		return Letter{}, &Error{HTTPStatus: resp.StatusCode, Message: msg, RetryAfter: retryAfter}
	}

	var out Letter
	if len(r.Data) > 0 {
		if err := json.Unmarshal(r.Data, &out); err != nil {
			return Letter{}, fmt.Errorf("error decoding stannp data: %w", err)
		}
	}
	return out, nil
}

// rateLimitWait reads Retry-After, or X-RateLimit-Remaining/-Reset when nothing is left in the
// current window. Reset is taken as seconds until the window resets (or a Unix time, if it's
// that large), capped at two minutes.
func rateLimitWait(h http.Header) time.Duration {
	if s, err := strconv.Atoi(strings.TrimSpace(h.Get("Retry-After"))); err == nil && s > 0 {
		return min(time.Duration(s)*time.Second, 2*time.Minute)
	}
	if strings.TrimSpace(h.Get("X-RateLimit-Remaining")) != "0" {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimSpace(h.Get("X-RateLimit-Reset")), 10, 64)
	if err != nil || n <= 0 {
		return time.Minute
	}
	d := time.Duration(n) * time.Second
	if n > 1_000_000_000 {
		d = time.Until(time.Unix(n, 0))
	}
	return max(time.Second, min(d, 2*time.Minute))
}

// letterForm builds the multipart body once with a boundary derived from its content, so the
// same letter always produces the same bytes. Stannp only honours an idempotency key for an
// identical request, so this makes retries and accidental re-sends of the same PDF to the same
// person return the original letter instead of a new one.
func letterForm(pdf []byte, fileName string, r Recipient, opts LetterOpts) ([]byte, string, string, error) {
	fields := [][2]string{
		{"test", boolStr(opts.Test)},
		{"duplex", boolStr(opts.Duplex)},
		{"recipient[firstname]", r.FirstName},
		{"recipient[lastname]", r.LastName},
		{"recipient[company]", r.Company},
		{"recipient[address1]", r.Address1},
		{"recipient[address2]", r.Address2},
		{"recipient[city]", r.City},
		// Stannp calls the state "county" (it documents "state" only as an alias on recipients).
		{"recipient[county]", r.State},
		{"recipient[zipcode]", r.Zipcode},
		{"recipient[country]", r.Country},
		{"size", opts.Size},
		{"tags", opts.Tags},
	}
	if opts.FirstClass {
		fields = append(fields, [2]string{"addons", "FIRST_CLASS"})
	}

	h := sha256.New()
	for _, f := range fields {
		fmt.Fprintf(h, "%s=%s\n", f[0], f[1])
	}
	h.Write(pdf)
	sum := hex.EncodeToString(h.Sum(nil))

	var (
		buf bytes.Buffer
		w   = multipart.NewWriter(&buf)
	)
	if err := w.SetBoundary("listmonk-" + sum[:40]); err != nil {
		return nil, "", "", err
	}
	for _, f := range fields {
		if f[1] == "" {
			continue
		}
		if err := w.WriteField(f[0], f[1]); err != nil {
			return nil, "", "", err
		}
	}
	fw, err := w.CreateFormFile("file", fileName)
	if err != nil {
		return nil, "", "", err
	}
	if _, err := fw.Write(pdf); err != nil {
		return nil, "", "", err
	}
	if err := w.Close(); err != nil {
		return nil, "", "", err
	}

	return buf.Bytes(), w.FormDataContentType(), "listmonk-" + sum[:48], nil
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}
