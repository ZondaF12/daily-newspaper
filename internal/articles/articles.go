package articles

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"codeberg.org/readeck/go-readability/v2"
	"github.com/microcosm-cc/bluemonday"
	"github.com/zondaf12/daily-newspaper/internal/editor"
	"github.com/zondaf12/daily-newspaper/internal/paper"
	"github.com/zondaf12/daily-newspaper/internal/sources"
	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

const (
	// Anything shorter is almost always a paywall, a teaser or a cookie wall.
	minWords     = 300
	maxPageBytes = 5 << 20
	MinArticles  = 3
)

var httpClient = &http.Client{Timeout: 20 * time.Second}

// Only tags that read well on a page or an e-reader; everything else keeps its text.
var readingTags = func() *bluemonday.Policy {
	policy := bluemonday.NewPolicy()
	policy.AllowElements("p", "h1", "h2", "h3", "h4", "ul", "ol", "li", "blockquote", "pre", "code", "em", "strong", "i", "b", "br")
	policy.AllowAttrs("href").OnElements("a")
	policy.AllowStandardURLs()
	return policy
}()

// Download walks the picks in rank order until the paper is full. A pick that cannot be
// read is skipped with its reason logged, and the next one tried.
func Download(ctx context.Context, picks []editor.Pick, paperSize int) ([]paper.Article, error) {
	var downloaded []paper.Article
	for _, pick := range picks {
		if len(downloaded) == paperSize {
			break
		}
		article, err := downloadOne(ctx, pick)
		if err != nil {
			slog.Warn("skipped article", "title", pick.Story.Title, "url", pick.Story.URL, "reason", err.Error())
			continue
		}
		article.Position = len(downloaded) + 1
		downloaded = append(downloaded, article)
		slog.Info("downloaded article", "position", article.Position, "title", article.Title, "site", article.Site, "words", article.Words)
	}
	if len(downloaded) < MinArticles {
		return nil, fmt.Errorf("only %d articles could be downloaded, need at least %d", len(downloaded), MinArticles)
	}
	return downloaded, nil
}

func downloadOne(ctx context.Context, pick editor.Pick) (paper.Article, error) {
	pageURL, err := url.Parse(pick.Story.URL)
	if err != nil {
		return paper.Article{}, fmt.Errorf("bad URL: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, pick.Story.URL, nil)
	if err != nil {
		return paper.Article{}, err
	}
	request.Header.Set("User-Agent", sources.UserAgent)
	request.Header.Set("Accept", "text/html")

	response, err := httpClient.Do(request)
	if err != nil {
		return paper.Article{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return paper.Article{}, fmt.Errorf("status %d", response.StatusCode)
	}
	mediaType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if mediaType != "text/html" && mediaType != "application/xhtml+xml" {
		return paper.Article{}, fmt.Errorf("not HTML but %q", mediaType)
	}
	page, err := io.ReadAll(io.LimitReader(response.Body, maxPageBytes))
	if err != nil {
		return paper.Article{}, err
	}

	body, wordCount, err := Clean(page, pageURL)
	if err != nil {
		return paper.Article{}, err
	}
	return paper.Article{
		URL:     pick.Story.URL,
		Title:   pick.Story.Title,
		Site:    pick.Story.Site,
		Section: pick.Section,
		Why:     pick.Why,
		Sources: pick.Story.Sources,
		Body:    body,
		Words:   wordCount,
	}, nil
}

// Clean cuts a page down to its article and returns it as strict XHTML with its word count.
func Clean(page []byte, pageURL *url.URL) (string, int, error) {
	found, err := readability.FromReader(bytes.NewReader(page), pageURL)
	if err != nil || found.Node == nil {
		return "", 0, fmt.Errorf("no article found on the page")
	}
	var text strings.Builder
	if err := found.RenderText(&text); err != nil {
		return "", 0, err
	}
	wordCount := len(strings.Fields(text.String()))
	if wordCount < minWords {
		return "", 0, fmt.Errorf("only %d words", wordCount)
	}

	var rawHTML strings.Builder
	if err := found.RenderHTML(&rawHTML); err != nil {
		return "", 0, err
	}
	body, err := toXHTML(readingTags.Sanitize(rawHTML.String()))
	if err != nil {
		return "", 0, err
	}
	return body, wordCount, nil
}

// toXHTML re-renders cleaned HTML so every tag is closed; browsers forgive sloppy HTML, EPUB readers do not.
func toXHTML(fragment string) (string, error) {
	body := &html.Node{Type: html.ElementNode, Data: "body", DataAtom: atom.Body}
	nodes, err := html.ParseFragment(strings.NewReader(fragment), body)
	if err != nil {
		return "", fmt.Errorf("parse cleaned article: %w", err)
	}
	var rendered strings.Builder
	for _, node := range nodes {
		if err := html.Render(&rendered, node); err != nil {
			return "", fmt.Errorf("render cleaned article: %w", err)
		}
	}
	return strings.Map(dropXMLInvalid, rendered.String()), nil
}

// HTML tolerates control characters that XML forbids outright.
func dropXMLInvalid(r rune) rune {
	if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
		return -1
	}
	return r
}
