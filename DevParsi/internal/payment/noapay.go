package payment

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const maxTimestampSkew = 300 * time.Second

type Client struct {
	mu         sync.RWMutex
	baseURL    string
	apiKey     string
	secret     string
	httpClient *http.Client
}

type InvoiceRequest struct {
	Amount      int64
	Description string
	CallbackURL string
	Metadata    map[string]string
}

type Invoice struct {
	Token string
	URL   string
}

type Event struct {
	Name       string
	Token      string
	PaymentID  int64
	DeliveryID string
	Amount     int64
}

func New(baseURL string) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		httpClient: &http.Client{Timeout: 20 * time.Second},
	}
}

func (c *Client) Configure(apiKey, secret string) {
	c.mu.Lock()
	c.apiKey = strings.TrimSpace(apiKey)
	c.secret = strings.TrimSpace(secret)
	c.mu.Unlock()
}

func (c *Client) Configured() (bool, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.apiKey != "", c.secret != ""
}

func (c *Client) CreateInvoice(ctx context.Context, req InvoiceRequest) (*Invoice, error) {
	c.mu.RLock()
	baseURL, apiKey := c.baseURL, c.apiKey
	c.mu.RUnlock()

	if apiKey == "" {
		return nil, errors.New("noapay api key is not configured")
	}
	if req.Amount <= 0 {
		return nil, errors.New("amount must be positive")
	}

	payload := map[string]any{
		"amount":          req.Amount,
		"payment_channel": "web",
		"reuse":           false,
	}
	if req.Description != "" {
		payload["description"] = req.Description
	}
	if req.CallbackURL != "" {
		payload["callback_url"] = req.CallbackURL
	}
	if len(req.Metadata) > 0 {
		payload["metadata"] = req.Metadata
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/api/v1/invoice/create", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("X-API-Key", apiKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("noapay: status %d: %s", resp.StatusCode, truncate(string(raw), 300))
	}

	var root map[string]any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("noapay: invalid response: %w", err)
	}

	link := searchString(root, "payment_url", "payment_link", "link", "url", "redirect_url")
	token := searchString(root, "token", "invoice_token", "invoice_id")
	if link == "" {
		if message := searchString(root, "message", "error"); message != "" {
			return nil, fmt.Errorf("noapay: %s", message)
		}
		return nil, errors.New("noapay: payment url not found in response")
	}

	return &Invoice{Token: token, URL: link}, nil
}

func (c *Client) Verify(body []byte, signature, timestampHeader string) error {
	c.mu.RLock()
	secret := c.secret
	c.mu.RUnlock()

	if secret == "" {
		return errors.New("noapay webhook secret is not configured")
	}

	timestamp, signatures := parseSignature(signature)
	if timestamp == "" {
		timestamp = strings.TrimSpace(timestampHeader)
	}
	if timestamp == "" {
		return errors.New("noapay: signature timestamp is missing")
	}
	if len(signatures) == 0 {
		return errors.New("noapay: signature is missing")
	}

	unix, err := strconv.ParseInt(timestamp, 10, 64)
	if err != nil {
		return errors.New("noapay: invalid signature timestamp")
	}
	if unix > 1_000_000_000_000 {
		unix /= 1000
	}
	skew := time.Since(time.Unix(unix, 0))
	if skew > maxTimestampSkew || skew < -maxTimestampSkew {
		return errors.New("noapay: signature timestamp is expired")
	}

	candidates := [][]byte{body, []byte(timestamp + "." + string(body))}
	for _, candidate := range candidates {
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write(candidate)
		sum := mac.Sum(nil)
		hexSum := hex.EncodeToString(sum)
		for _, signatureValue := range signatures {
			if matchSignature(signatureValue, hexSum, sum) {
				return nil
			}
		}
	}

	return errors.New("noapay: invalid signature")
}

func (c *Client) ParseEvent(body []byte) (*Event, error) {
	var root map[string]any
	if err := json.Unmarshal(body, &root); err != nil {
		return nil, err
	}

	event := &Event{
		Name:       firstString(root, "event", "type", "name"),
		Token:      searchString(root, "token", "invoice_token", "invoice_id"),
		DeliveryID: firstString(root, "delivery_id", "delivery"),
	}
	if id := searchInt(root, "payment_id"); id != 0 {
		event.PaymentID = id
	}
	if amount := searchInt(root, "amount"); amount != 0 {
		event.Amount = amount
	}

	return event, nil
}

func IsPaidEvent(name string) bool {
	normalized := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(name)), "_", ".")
	return normalized == "invoice.confirmed" || normalized == "invoice.completed"
}

func parseSignature(header string) (string, []string) {
	var timestamp string
	signatures := make([]string, 0)

	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			if looksLikeSignature(part) {
				signatures = append(signatures, part)
			}
			continue
		}
		switch strings.ToLower(strings.TrimSpace(key)) {
		case "t", "ts", "timestamp":
			timestamp = strings.TrimSpace(value)
		case "v1", "v2", "sig", "signature", "hmac", "sha256":
			signatures = append(signatures, strings.TrimSpace(value))
		}
	}

	return timestamp, signatures
}

func matchSignature(signature, hexSum string, sum []byte) bool {
	if hmac.Equal([]byte(strings.ToLower(signature)), []byte(hexSum)) {
		return true
	}
	if decoded, err := hex.DecodeString(signature); err == nil && hmac.Equal(decoded, sum) {
		return true
	}
	if decoded, err := base64.StdEncoding.DecodeString(signature); err == nil && hmac.Equal(decoded, sum) {
		return true
	}
	return false
}

func looksLikeSignature(value string) bool {
	if len(value) < 16 {
		return false
	}
	if _, err := hex.DecodeString(value); err == nil {
		return true
	}
	return strings.ContainsAny(value, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/=")
}

func searchString(value any, keys ...string) string {
	root, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	for _, key := range keys {
		if inner, ok := root[key]; ok {
			if text, ok := inner.(string); ok && text != "" {
				return text
			}
		}
	}
	for _, container := range []string{"data", "result", "invoice", "payment"} {
		if inner, ok := root[container]; ok {
			if text := searchString(inner, keys...); text != "" {
				return text
			}
		}
	}
	for _, inner := range root {
		if text := searchString(inner, keys...); text != "" {
			return text
		}
	}
	return ""
}

func firstString(root map[string]any, keys ...string) string {
	for _, key := range keys {
		if inner, ok := root[key]; ok {
			if text, ok := inner.(string); ok && text != "" {
				return text
			}
		}
	}
	for _, container := range []string{"data", "result", "invoice", "payment"} {
		if inner, ok := root[container]; ok {
			if text := firstStringString(inner, keys...); text != "" {
				return text
			}
		}
	}
	return ""
}

func firstStringString(value any, keys ...string) string {
	root, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	return firstString(root, keys...)
}

func searchInt(value any, key string) int64 {
	root, ok := value.(map[string]any)
	if !ok {
		return 0
	}
	if inner, ok := root[key]; ok {
		switch typed := inner.(type) {
		case float64:
			return int64(typed)
		case string:
			parsed, err := strconv.ParseInt(typed, 10, 64)
			if err == nil {
				return parsed
			}
		case json.Number:
			parsed, err := typed.Int64()
			if err == nil {
				return parsed
			}
		}
	}
	for _, inner := range root {
		if found := searchInt(inner, key); found != 0 {
			return found
		}
	}
	return 0
}

func truncate(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	return value[:limit]
}
