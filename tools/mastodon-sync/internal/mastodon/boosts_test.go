package mastodon

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const sampleStatuses = `[
  {"id":"900","created_at":"2026-12-28T02:05:43.849Z","content":"","account":{"id":"7","acct":"zufrieden"},
   "reblog":{"id":"801","created_at":"2025-01-01T00:00:00.000Z","url":"https://mastodon.social/@camille/55","content":"<p>Ohm</p>","spoiler_text":"",
     "account":{"id":"8","acct":"camille@mastodon.social"},"media_attachments":[{"type":"gifv","url":"https://cdn.example/a.mp4"}]}},
  {"id":"899","created_at":"2026-08-10T00:00:00.000Z","account":{"id":"7","acct":"zufrieden"},
   "reblog":{"id":"117066375180847363","url":"https://social.coop/@zufrieden/117066375180847363","content":"<p>mine</p>","account":{"id":"7","acct":"zufrieden"}}},
  {"id":"898","created_at":"2026-08-09T20:00:00.000Z","content":"<p>own</p>","account":{"id":"7","acct":"zufrieden"},"reblog":null},
  {"id":"897","created_at":"2026-08-01T00:00:00.000Z","account":{"id":"7","acct":"zufrieden"},
   "reblog":{"id":"802","url":"https://social.coop/@local/802","content":"<p>the ending</p>","spoiler_text":"Spoilers & <more>","account":{"id":"9","acct":"local"}}}
]`

func boostServer(t *testing.T, statuses int) *Client {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/@zufrieden.rss":
			fmt.Fprint(w, sampleFeed)
		case "/api/v1/accounts/lookup":
			if got := r.URL.Query().Get("acct"); got != "zufrieden" {
				t.Errorf("acct = %q", got)
			}
			fmt.Fprint(w, `{"id":"7","acct":"zufrieden"}`)
		case "/api/v1/accounts/7/statuses":
			w.WriteHeader(statuses)
			fmt.Fprint(w, sampleStatuses)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(server.Close)
	client, err := New(server.URL+"/@zufrieden.rss", WithHTTPClient(server.Client()), WithBoosts(true))
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestPostsIncludesBoosts(t *testing.T) {
	client := boostServer(t, http.StatusOK)
	posts, err := client.Posts(context.Background(), 0)
	if err != nil {
		t.Fatal(err)
	}

	var ids []string
	for _, p := range posts {
		ids = append(ids, p.ID)
	}
	// Merged by date; the self-boost and the own post in the API page are not
	// added a second time.
	want := "801 117066375180847363 802 116380224548967393 115401564163879776"
	if got := strings.Join(ids, " "); got != want {
		t.Fatalf("ids = %s\nwant  %s", got, want)
	}

	boost := posts[0]
	if boost.BoostOf != "@camille@mastodon.social" || boost.URL != "https://mastodon.social/@camille/55" {
		t.Errorf("BoostOf/URL = %q/%q", boost.BoostOf, boost.URL)
	}
	if boost.Published.Year() != 2026 {
		t.Errorf("Published = %s, want the date of the boost", boost.Published)
	}
	if len(boost.Media) != 1 || boost.Media[0].Medium != "video" {
		t.Errorf("Media = %+v", boost.Media)
	}
	if posts[1].BoostOf != "" {
		t.Errorf("own post marked as a boost of %q", posts[1].BoostOf)
	}

	warned := posts[2]
	if got, want := warned.Text(), "CW: Spoilers & <more>"; got != want {
		t.Errorf("Text = %q, want %q", got, want)
	}
	if !strings.HasPrefix(warned.BoostOf, "@local@127.0.0.1") {
		t.Errorf("local handle = %q, want the instance host added", warned.BoostOf)
	}

	limited, err := client.Posts(context.Background(), 1)
	if err != nil || len(limited) != 1 || limited[0].ID != "801" {
		t.Errorf("limited = %+v, %v", limited, err)
	}
}

func TestBoostErrorsAreReported(t *testing.T) {
	if _, err := boostServer(t, http.StatusUnauthorized).Posts(context.Background(), 0); err == nil {
		t.Error("expected an error for HTTP 401")
	}
}

func TestBoostMarkdownIsEscaped(t *testing.T) {
	cases := map[string]string{
		`<p>&lt;script&gt;x&lt;/script&gt;</p>`:              `\<script\>x\</script\>`,
		`<p>{{&lt; youtube id &gt;}} {{% x %}}</p>`:          `\{\{\< youtube id \>\}\} \{\{% x %\}\}`,
		"<p>use `&lt;div&gt;` *now*</p>":                     "use \\`\\<div\\>\\` \\*now\\*",
		`<p><a href="https://e.com/a_b">e.com/[a_b]</a></p>`: `[e.com/\[a\_b\]](https://e.com/a_b)`,
		`<a href="https://e.com/{{&lt;x&gt;}}">x</a>`:        `[x](<https://e.com/%7B%7B%3Cx%3E%7D%7D>)`,
		`<a href="javascript:alert(1)">x</a>`:                `x`,
		`<p>a<br>b</p>`:                                      "a\\\nb",
		`<ul><li>a</li><li>b</li></ul>c`:                     "a\n\nb\n\nc",
	}
	for in, want := range cases {
		if got := (Post{HTML: in, BoostOf: "@a@b"}).Markdown(); got != want {
			t.Errorf("Markdown(%s)\n got %s\nwant %s", in, got, want)
		}
	}
}
