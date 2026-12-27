// Package futuremail provides a client for the FutureMail email API.
package futuremail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// Client is safe for concurrent use.
type Client struct {
	key, base string
	http      *http.Client
}

// NewClient reads FUTUREMAIL_API_URL, falling back to the hosted API.
// Use an empty key to read FUTUREMAIL_API_KEY.
func NewClient(key string) *Client {
	if key == "" {
		key = os.Getenv("FUTUREMAIL_API_KEY")
	}
	base := strings.TrimRight(os.Getenv("FUTUREMAIL_API_URL"), "/")
	if base == "" {
		base = "https://api.futuremail.dev"
	}
	return &Client{key, base, &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// APIError represents a non-success HTTP response.
type APIError struct {
	Status    int    `json:"-"`
	Code      string `json:"code"`
	Message   string `json:"message"`
	RequestID string `json:"requestId"`
	Fix       string `json:"fix"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("futuremail: HTTP %d (%s): %s", e.Status, e.Code, e.Message)
}

type Address struct {
	Address string
	Name    string
}

type Extracted struct {
	OTP   string
	Links []string
}

type Message struct {
	ID, ThreadID, MailboxID, MessageID        string
	Subject, Text, HTML, Snippet              string
	From                                      Address
	To, CC, BCC, ReplyTo                      []Address
	Direction, Status, CreatedAt, ScheduledAt string
	Read                                      bool
	Extracted                                 Extracted
}

type Page struct {
	Data       []Message
	NextCursor string
}

type Email struct {
	From           string            `json:"from,omitempty"`
	To             []string          `json:"to"`
	CC             []string          `json:"cc,omitempty"`
	BCC            []string          `json:"bcc,omitempty"`
	ReplyTo        []string          `json:"replyTo,omitempty"`
	Subject        string            `json:"subject,omitempty"`
	Text           string            `json:"text,omitempty"`
	HTML           string            `json:"html,omitempty"`
	Markdown       string            `json:"markdown,omitempty"`
	ScheduledAt    string            `json:"scheduledAt,omitempty"`
	Headers        map[string]string `json:"headers,omitempty"`
	IdempotencyKey string            `json:"-"`
}

type Reply struct {
	From           string `json:"from,omitempty"`
	ReplyAll       bool   `json:"replyAll,omitempty"`
	Text           string `json:"text,omitempty"`
	HTML           string `json:"html,omitempty"`
	Markdown       string `json:"markdown,omitempty"`
	IdempotencyKey string `json:"-"`
}

type AgentInput struct {
	Name    string   `json:"name"`
	Address string   `json:"address,omitempty"`
	Handle  string   `json:"handle,omitempty"`
	Scopes  []string `json:"scopes,omitempty"`
}

// Agent contains a one-time API key. Store it securely and never log it.
type Agent struct {
	Mailbox struct{ ID, Name string }
	Address struct{ ID, Address string }
	APIKey  struct{ ID, Key string }
}

type ListOptions struct {
	MailboxID, Q, Direction, Since, Until, Tag, Status, To, From, Cursor string
	Limit                                                                int
}

type WaitOptions struct {
	MailboxID, From, To, Subject, Since string
	Timeout                             int // Seconds, default 60, maximum 300.
}

func query(values map[string]string) string {
	v := url.Values{}
	for k, s := range values {
		if s != "" {
			v.Set(k, s)
		}
	}
	if len(v) == 0 {
		return ""
	}
	return "?" + v.Encode()
}

func request[T any](ctx context.Context, c *Client, path string, body any, key string, seconds int) (*T, error) {
	if strings.TrimSpace(c.key) == "" {
		return nil, errors.New("futuremail: missing API key")
	}
	ctx, cancel := context.WithTimeout(ctx, time.Duration(seconds)*time.Second)
	defer cancel()
	var reader io.Reader
	method := http.MethodGet
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		reader = bytes.NewReader(data)
		method = http.MethodPost
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+"/v1/"+path, reader)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "futuremail-go")
	if reader != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if key != "" {
		req.Header.Set("Idempotency-Key", key)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode == 204 && strings.HasPrefix(path, "emails/wait?") {
		return nil, nil
	}
	dec := json.NewDecoder(res.Body)
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var payload struct{ Error APIError }
		if dec.Decode(&payload) != nil || payload.Error.Code == "" {
			return nil, &APIError{Status: res.StatusCode, Code: "http_error", Message: res.Status}
		}
		payload.Error.Status = res.StatusCode
		return nil, &payload.Error
	}
	var result T
	if err := dec.Decode(&result); err != nil {
		return nil, err
	}
	return &result, nil
}

func (c *Client) Send(ctx context.Context, email Email) (*Message, error) {
	return request[Message](ctx, c, "emails", email, email.IdempotencyKey, 30)
}

func validID(id string) bool {
	return id != "" && id != "." && id != ".." && id != "wait" && !strings.ContainsAny(id, "/\\")
}

func (c *Client) GetEmail(ctx context.Context, id string) (*Message, error) {
	if !validID(id) {
		return nil, errors.New("futuremail: invalid email ID")
	}
	return request[Message](ctx, c, "emails/"+url.PathEscape(id), nil, "", 30)
}

func (c *Client) Reply(ctx context.Context, id string, r Reply) (*Message, error) {
	if !validID(id) {
		return nil, errors.New("futuremail: invalid email ID")
	}
	return request[Message](ctx, c, "emails/"+url.PathEscape(id)+"/reply", r, r.IdempotencyKey, 30)
}

func (c *Client) ListEmails(ctx context.Context, o ListOptions) (*Page, error) {
	params := map[string]string{"mailboxId": o.MailboxID, "q": o.Q, "direction": o.Direction, "since": o.Since, "until": o.Until, "tag": o.Tag, "status": o.Status, "from": o.From, "to": o.To, "cursor": o.Cursor}
	if o.Limit != 0 {
		params["limit"] = strconv.Itoa(o.Limit)
	}
	return request[Page](ctx, c, "emails"+query(params), nil, "", 30)
}

// WaitForEmail returns (nil, nil) if the server times out with no match.
func (c *Client) WaitForEmail(ctx context.Context, o WaitOptions) (*Message, error) {
	if o.Timeout == 0 {
		o.Timeout = 60
	}
	if o.Timeout < 1 || o.Timeout > 300 {
		return nil, errors.New("futuremail: timeout must be 1–300 seconds")
	}
	q := query(map[string]string{"mailboxId": o.MailboxID, "from": o.From, "to": o.To, "subject": o.Subject, "since": o.Since, "timeout": strconv.Itoa(o.Timeout)})
	return request[Message](ctx, c, "emails/wait"+q, nil, "", o.Timeout+10)
}

func (c *Client) CreateAgent(ctx context.Context, a AgentInput) (*Agent, error) {
	return request[Agent](ctx, c, "agents", a, "", 30)
}
