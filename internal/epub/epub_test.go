package epub

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/zondaf12/daily-newspaper/internal/paper"
)

func TestBuildMakesAnEPUBWithAChapterPerArticle(t *testing.T) {
	todaysPaper := paper.Paper{
		Day:        time.Date(2026, 12, 16, 0, 0, 0, 0, time.UTC),
		EditorNote: "Good morning.",
		Briefing:   "A quiet day.",
		Articles: []paper.Article{
			{Position: 1, Title: "One", Site: "a.dev", Section: "Software", Sources: []string{"Hacker News"}, Body: "<p>one</p>", Words: 500, Gist: "One & done."},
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
		if file.Name == "EPUB/xhtml/front.xhtml" {
			frontPage := readZipFile(t, file)
			for _, want := range []string{"In brief", "A quiet day.", "One &amp; done."} {
				if !strings.Contains(frontPage, want) {
					t.Errorf("front page is missing %q", want)
				}
			}
		}
	}
	for _, want := range []string{"mimetype", "EPUB/xhtml/front.xhtml", "EPUB/xhtml/article-1.xhtml", "EPUB/xhtml/article-2.xhtml"} {
		if !files[want] {
			t.Errorf("EPUB is missing %s; has %v", want, files)
		}
	}
}

func readZipFile(t *testing.T, file *zip.File) string {
	t.Helper()
	reader, err := file.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	content, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	return string(content)
}
