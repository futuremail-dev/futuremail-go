# FutureMail for Go

The [FutureMail API](https://futuremail.dev/developers) client for Go 1.22+ uses only the standard library.

```sh
go get github.com/futuremail-dev/futuremail-go
```

Set `FUTUREMAIL_API_KEY` on your server. Replace the sender with an address you own. The test recipient simulates delivery.

```go
package main

import (
    "context"
    "fmt"
    "log"

    "github.com/futuremail-dev/futuremail-go"
)

func main() {
    client := futuremail.NewClient("")
    msg, err := client.Send(context.Background(), futuremail.Email{
        From: "hello@yourdomain.com",
        To: []string{"delivered@test.futuremail.dev"},
        Subject: "Hello", Text: "It works.",
    })
    if err != nil { log.Fatal(err) }
    fmt.Println(msg.ID)
}
```

## Inbox and delivery

- Search with `client.ListEmails(ctx, futuremail.ListOptions{Q: "from:alice@example.org"})`. Pass the returned `NextCursor` as `Cursor` to fetch the next page.
- Fetch with `client.GetEmail(ctx, id)` and reply with `client.Reply(ctx, id, futuremail.Reply{Text: "Thanks!"})`. Set `IdempotencyKey` on sends and replies. Reuse the same key when retrying the same operation.
- Use `client.CreateAgent(ctx, futuremail.AgentInput{Name: "Bot"})` with a full key. Store the returned `agent.APIKey.Key` securely. It is shown once.
- Call `client.WaitForEmail(ctx, futuremail.WaitOptions{From: "example.org", Timeout: 120})`. A timeout returns `nil, nil`. On a match, read `msg.Extracted.OTP` and `msg.Extracted.Links`.
- Check `futuremail.VerifyWebhook(secret, header, body)` before parsing the original bytes. Pass the endpoint secret and the exact `FutureMail-Signature` header. The allowed clock skew is five minutes. Deduplicate events separately.

Use `errors.As` with `*futuremail.APIError` to inspect HTTP status and error code. Set `FUTUREMAIL_API_URL` to override the hosted API. Run `go test -race ./...` locally without credentials.

[Source](https://durango.sh/source/complexia/futuremail-go) · [MIT license](LICENSE)
