package futuremail

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer example" {
			t.Error("missing authorization")
		}
		body, _ := io.ReadAll(r.Body)
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/emails":
			if string(body) != `{"from":"a@example.org","to":["b@example.org"],"text":"Hi"}` || r.Header.Get("Idempotency-Key") != "once" {
				t.Errorf("invalid send: %s", body)
			}
		case "GET /v1/emails":
			if r.URL.Query().Get("q") != "a+b" {
				t.Error("query encoding")
			}
			fmt.Fprint(w, `{"data":[{"id":"m"}],"nextCursor":"next"}`)
			return
		case "GET /v1/emails/m":
		case "POST /v1/emails/m/reply":
			if string(body) != `{"text":"ok"}` || r.Header.Get("Idempotency-Key") != "reply" {
				t.Error("invalid reply")
			}
		case "GET /v1/emails/wait":
			if r.URL.Query().Get("timeout") != "120" {
				t.Error("timeout")
			}
			w.WriteHeader(204)
			return
		case "POST /v1/agents":
			fmt.Fprint(w, `{"mailbox":{"id":"mb","name":"Bot"},"address":{"id":"addr","address":"bot@example.org"},"apiKey":{"id":"ak","key":"example"}}`)
			return
		case "GET /v1/emails/missing":
			w.WriteHeader(404)
			fmt.Fprint(w, `{"error":{"code":"not_found","message":"Missing"}}`)
			return
		case "GET /v1/emails/moved":
			http.Redirect(w, r, "/v1/emails/m", 302)
			return
		default:
			t.Errorf("unexpected %s", r.URL)
		}
		fmt.Fprint(w, `{"id":"m","threadId":"thread","extracted":{"otp":"012345","links":["https://example.org"]}}`)
	}))
	defer srv.Close()
	t.Setenv("FUTUREMAIL_API_URL", srv.URL+"/")
	c := NewClient("example")
	ctx := context.Background()
	m, err := c.Send(ctx, Email{From: "a@example.org", To: []string{"b@example.org"}, Text: "Hi", IdempotencyKey: "once"})
	if err != nil || m.ID != "m" {
		t.Fatal(err)
	}
	m, err = c.GetEmail(ctx, m.ID)
	if err != nil || m.ThreadID != "thread" || m.Extracted.OTP != "012345" || len(m.Extracted.Links) != 1 {
		t.Fatal(err)
	}
	if _, err = c.Reply(ctx, m.ID, Reply{Text: "ok", IdempotencyKey: "reply"}); err != nil {
		t.Fatal(err)
	}
	page, err := c.ListEmails(ctx, ListOptions{Q: "a+b"})
	if err != nil || len(page.Data) != 1 || page.NextCursor != "next" {
		t.Fatal(err)
	}
	if m, err = c.WaitForEmail(ctx, WaitOptions{Timeout: 120}); m != nil || err != nil {
		t.Fatal(err)
	}
	a, err := c.CreateAgent(ctx, AgentInput{Name: "Bot"})
	if err != nil || a.APIKey.Key != "example" {
		t.Fatal(err)
	}
	var e *APIError
	if _, err = c.GetEmail(ctx, "missing"); !errors.As(err, &e) || e.Status != 404 || e.Code != "not_found" {
		t.Fatal(err)
	}
	if _, err = c.GetEmail(ctx, "moved"); !errors.As(err, &e) || e.Status != 302 {
		t.Fatal(err)
	}
	if _, err = c.GetEmail(ctx, ".."); err == nil {
		t.Fatal("invalid ID")
	}
}
func TestServerSignature(t *testing.T) {
	const header = "t=1700000000,v1=87d3ed18b9b403e7da0fc3a3ae8b9394303805a049ea06f87c2ef4380b521fa9"
	if !verifyAt("test-secret", header, []byte("{}"), 1700000000) || verifyAt("test-secret", header, []byte("{ }"), 1700000000) || verifyAt("test-secret", header, []byte("{}"), 1700000301) || verifyAt("test-secret", "invalid", nil, 1700000000) {
		t.Fatal("unexpected signature result")
	}
}
