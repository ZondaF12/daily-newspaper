package articles

import (
	"net/url"
	"strings"
	"testing"
)

func TestCleanKeepsTheArticleAndDropsScripts(t *testing.T) {
	paragraph := "<p>" + strings.Repeat("Readable words about Go and databases. ", 20) + "</p>"
	page := `<html><head><title>T</title><script>alert(1)</script></head><body>
		<nav>Home About</nav><article><h1>Title</h1>` + strings.Repeat(paragraph, 4) + `<script>track()</script></article></body></html>`
	pageURL, _ := url.Parse("https://example.com/post")

	body, wordCount, err := Clean([]byte(page), pageURL)
	if err != nil {
		t.Fatal(err)
	}
	if wordCount < minWords {
		t.Errorf("word count = %d", wordCount)
	}
	if strings.Contains(body, "script") || strings.Contains(body, "track()") {
		t.Errorf("body still has scripts: %s", body)
	}
	if !strings.Contains(body, "<p>Readable words") {
		t.Errorf("body lost the article: %.200s", body)
	}
}

func TestCleanRejectsShortPages(t *testing.T) {
	pageURL, _ := url.Parse("https://example.com/teaser")
	if _, _, err := Clean([]byte(`<html><body><article><p>Subscribe to keep reading.</p></article></body></html>`), pageURL); err == nil {
		t.Error("want an error for a teaser page")
	}
}

func TestToXHTMLClosesVoidTags(t *testing.T) {
	xhtml, err := toXHTML("<p>one<br>two</p>")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(xhtml, "<br/>") {
		t.Errorf("got %q", xhtml)
	}
}
