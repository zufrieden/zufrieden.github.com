package mastodon

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"
)

// boostPageSize is how many of the account's latest statuses are searched for
// boosts. 40 is the most the API returns in one page; own posts count towards
// it too. With a daily run that is far more than enough.
const boostPageSize = 40

type apiAccount struct {
	ID   string `json:"id"`
	Acct string `json:"acct"`
}

type apiStatus struct {
	ID          string     `json:"id"`
	CreatedAt   time.Time  `json:"created_at"`
	URL         string     `json:"url"`
	Content     string     `json:"content"`
	SpoilerText string     `json:"spoiler_text"`
	Account     apiAccount `json:"account"`
	Media       []struct {
		URL  string `json:"url"`
		Type string `json:"type"`
	} `json:"media_attachments"`
	Reblog *apiStatus `json:"reblog"`
}

// boosts returns the account's recent boosts, newest first.
//
// Mastodon leaves boosts out of the RSS feed, so they come from the public REST
// API instead, which needs no credentials either.
func (c *Client) boosts(ctx context.Context) ([]Post, error) {
	feed, err := url.Parse(c.feedURL)
	if err != nil {
		return nil, err
	}
	username, ok := strings.CutPrefix(strings.TrimSuffix(path.Base(feed.Path), ".rss"), "@")
	if !ok || username == "" {
		return nil, fmt.Errorf("mastodon: cannot tell the account from feed URL %q (want https://instance/@user.rss)", c.feedURL)
	}
	api := url.URL{Scheme: feed.Scheme, Host: feed.Host, Path: "/api/v1/accounts/"}

	var account apiAccount
	if err := c.getJSON(ctx, api.String()+"lookup?acct="+url.QueryEscape(username), &account); err != nil {
		return nil, err
	}
	if account.ID == "" {
		return nil, fmt.Errorf("mastodon: no account id for %q", username)
	}

	var statuses []apiStatus
	target := api.String() + url.PathEscape(account.ID) + "/statuses?exclude_replies=true&limit=" + strconv.Itoa(boostPageSize)
	if err := c.getJSON(ctx, target, &statuses); err != nil {
		return nil, err
	}

	var posts []Post
	for _, status := range statuses {
		// A boost of one's own post is already published as that post.
		if status.Reblog == nil || status.Reblog.Account.ID == account.ID {
			continue
		}
		if post, ok := status.toBoost(feed.Host); ok {
			posts = append(posts, post)
		}
	}
	return posts, nil
}

func (c *Client) getJSON(ctx context.Context, target string, into any) error {
	raw, err := c.get(ctx, target)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("mastodon: parsing %s: %w", target, err)
	}
	return nil
}

// toBoost converts the wrapper status of a boost, reporting false for one that
// cannot be published.
//
// The id is that of the boosted post, not of the boost: undoing a boost and
// boosting again issues a new id for the latter. The date is the boost's, which
// is when the post was shared here.
func (s apiStatus) toBoost(host string) (Post, bool) {
	original := s.Reblog
	id := statusID(original.ID)
	// The permalink is written into the page as is, hence the character check.
	if id == "" || !isWebURL(original.URL) || strings.ContainsAny(original.URL, "<>{}\\ ") || original.Account.Acct == "" {
		return Post{}, false
	}

	handle := "@" + original.Account.Acct
	if !strings.Contains(original.Account.Acct, "@") {
		handle += "@" + host // the API leaves the host off local accounts
	}
	post := Post{
		ID:        id,
		URL:       original.URL,
		Published: s.CreatedAt,
		HTML:      strings.TrimSpace(original.Content),
		BoostOf:   handle,
	}
	// The author chose to put the text behind a warning, so only the warning is
	// republished; the text stays one click away.
	if warning := strings.TrimSpace(original.SpoilerText); warning != "" {
		post.HTML = "<p>CW: " + html.EscapeString(warning) + "</p>"
	}
	for _, media := range original.Media {
		medium := media.Type
		if medium == "gifv" {
			medium = "video"
		}
		post.Media = append(post.Media, Media{URL: media.URL, Medium: medium})
	}
	return post, true
}

// newestFirst restores the feed's order once boosts have been added to it.
func newestFirst(posts []Post) {
	slices.SortStableFunc(posts, func(a, b Post) int {
		return cmp.Compare(b.Published.UnixNano(), a.Published.UnixNano())
	})
}

func isWebURL(raw string) bool {
	parsed, err := url.Parse(raw)
	return err == nil && parsed.Host != "" && (parsed.Scheme == "https" || parsed.Scheme == "http")
}
