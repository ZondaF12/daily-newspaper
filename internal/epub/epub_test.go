package epub

import (
	"archive/zip"
	"bytes"
	"testing"
	"time"

	"github.com/zondaf12/daily-newspaper/internal/paper"
)

func TestBuildMakesAnEPUBWithAChapterPerArticle(t *testing.T) {
	todaysPaper := paper.Paper{
		Day:        time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC),
		EditorNote: "Good morning.",
		Articles: []paper.Article{
			{Position: 1, Title: "One", Site: "a.dev", Section: "Software", Sources: []string{"Hacker News"}, Body: "<p>one</p>", Words: 500},
			{Position: 2, Title: "Two", Site: "b.dev", Section: "AI", Sources: []string{"daily.dev"}, Body: "<p>two</p>", Words: 900},
		},
	}
	epubBytes, err := Build(todaysPaper)
	if err != nil {
		t.Fatal(err)
	}
	archive, err := zip.NewReader(bytes.NewReader(epubBytes), int64(len(epubBytes)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	files := map[string]bool{}
	for _, file := range archive.File {
		files[file.Name] = true
	}
	for _, want := range []string{"mimetype", "EPUB/xhtml/front.xhtml", "EPUB/xhtml/article-1.xhtml", "EPUB/xhtml/article-2.xhtml"} {
		if !files[want] {
			t.Errorf("EPUB is missing %s; has %v", want, files)
		}
	}
}
