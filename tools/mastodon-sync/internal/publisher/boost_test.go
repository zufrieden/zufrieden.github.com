package publisher

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/zufrieden/zufrieden.github.com/tools/mastodon-sync/internal/mastodon"
)

func TestBoostIsQuotedAndCredited(t *testing.T) {
	site := newTestSite(t)
	client := &fakeClient{posts: []mastodon.Post{{
		ID:        "801",
		URL:       "https://mastodon.social/@camille/55",
		Published: published(t, "2026-12-28T02:05:43Z"),
		HTML:      `<p>Ohm &lt;b&gt;</p><p>- one<br>two</p>`,
		Media:     []mastodon.Media{{URL: "https://cdn.example/a.png"}, {URL: "https://cdn.example/b.png"}},
		BoostOf:   "@camille@mastodon.social",
	}}}

	for i, want := range []Status{StatusCreated, StatusSkipped} {
		results, err := Run(context.Background(), client, site, Options{Now: testTime(t)})
		if err != nil {
			t.Fatal(err)
		}
		if len(results) != 1 || results[0].Status != want {
			t.Fatalf("run %d: %+v, want %s", i+1, results, want)
		}
	}
	if len(client.downloaded) != 0 {
		t.Errorf("downloaded somebody else's attachments: %v", client.downloaded)
	}

	got, err := os.ReadFile(filepath.Join(site.Root, "content/sharing/20261228_ohm_b.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := `---
title: "Ohm <b>"
date: 2026-12-28T04:05:43+02:00
showDate: true
draft: false
description: "Ohm <b> - one two"
mastodon_id: "801"
mastodon_url: "https://mastodon.social/@camille/55"
mastodon_boost_of: "@camille@mastodon.social"
---
> Ohm \<b\>
>
> \- one\
> two

📎 [2 attachments on the original post](<https://mastodon.social/@camille/55>)
`
	if string(got) != want {
		t.Errorf("page mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestBoostWithoutTextIsNamedAfterItsAuthor(t *testing.T) {
	post := mastodon.Post{BoostOf: "@a@b.c", Media: []mastodon.Media{{Medium: "image"}}}
	if got, want := titleFor(post), "Photo by @a@b.c"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
	post.HTML = `<p>RE: <a href="https://e.com/1">https://e.com/1</a></p><p>So true</p>`
	if got, want := titleFor(post), "So true"; got != want {
		t.Errorf("title = %q, want %q", got, want)
	}
}
