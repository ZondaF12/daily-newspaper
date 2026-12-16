package epub

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"html/template"
	"strings"

	goepub "github.com/go-shiori/go-epub"
	"github.com/zondaf12/daily-newspaper/internal/paper"
)

// Build binds the paper into an EPUB: a front page, then one chapter per article.
func Build(todaysPaper paper.Paper) ([]byte, error) {
	book, err := goepub.NewEpub(paper.Title(todaysPaper.Day))
	if err != nil {
		return nil, err
	}
	book.SetAuthor(paper.Name())
	book.SetLang("en")

	stylesheetPath, err := book.AddCSS(dataURL("text/css", stylesheet), "paper.css")
	if err != nil {
		return nil, err
	}

	frontPage, err := renderPage("front", frontPageData{PaperName: paper.Name(), Paper: todaysPaper})
	if err != nil {
		return nil, err
	}
	if _, err := book.AddSection(frontPage, "Front page", "front.xhtml", stylesheetPath); err != nil {
		return nil, err
	}

	for _, article := range todaysPaper.Articles {
		articlePage, err := renderPage("article", article)
		if err != nil {
			return nil, err
		}
		if _, err := book.AddSection(articlePage, article.Title, chapterFile(article), stylesheetPath); err != nil {
			return nil, err
		}
	}

	var epubBytes bytes.Buffer
	if _, err := book.WriteTo(&epubBytes); err != nil {
		return nil, err
	}
	return epubBytes.Bytes(), nil
}

type frontPageData struct {
	PaperName string
	Paper     paper.Paper
}

func renderPage(name string, data any) (string, error) {
	var rendered strings.Builder
	err := pages.ExecuteTemplate(&rendered, name, data)
	return rendered.String(), err
}

func chapterFile(article paper.Article) string {
	return fmt.Sprintf("article-%d.xhtml", article.Position)
}

var pages = template.Must(template.New("").Funcs(template.FuncMap{
	"trusted":     func(body string) template.HTML { return template.HTML(body) },
	"chapterFile": chapterFile,
	"join":        strings.Join,
}).Parse(`
{{define "front"}}
<div class="nameplate">
<p class="ears">{{len .Paper.Articles}} stories · {{.Paper.Minutes}} minutes of reading</p>
<p class="paper-name">{{.PaperName}}</p>
<p class="dateline">{{.Paper.Day.Format "Monday, January 2, 2006"}} · Morning edition</p>
</div>
{{if .Paper.HasBriefing}}
<div class="in-brief">
<p class="label">In brief</p>
{{with .Paper.Briefing}}<p class="overview">{{.}}</p>{{end}}
{{range .Paper.Articles}}{{if .Gist}}<p class="gist"><a href="{{chapterFile .}}"><strong>{{.Title}}</strong></a> · {{.Minutes}} min. {{.Gist}}</p>
{{end}}{{end}}
</div>
{{end}}
{{with index .Paper.Articles 0}}
<p class="kicker">{{.Section}}</p>
<h1 class="lead"><a href="{{chapterFile .}}">{{.Title}}</a></h1>
<p class="deck">{{.Why}}</p>
<p class="byline">From {{.Site}} · {{.Minutes}} min read</p>
{{end}}
<div class="editor">
<p class="label">From the editor</p>
<p>{{.Paper.EditorNote}}</p>
</div>
<p class="label">Also in today's paper</p>
{{range slice .Paper.Articles 1}}<div class="brief">
<p class="kicker">{{.Section}} · {{.Minutes}} min</p>
<h2><a href="{{chapterFile .}}">{{.Title}}</a></h2>
</div>
{{end}}
{{end}}

{{define "article"}}
<p class="kicker">{{.Section}}</p>
<h1>{{.Title}}</h1>
<p class="deck">{{.Why}}</p>
<p class="byline">From {{.Site}} · {{.Minutes}} min read · Found on {{join .Sources ", "}}</p>
<hr/>
{{trusted .Body}}
<p class="end">Read it online: <a href="{{.URL}}">{{.Site}}</a></p>
{{end}}
`))

// E-readers honour simple CSS only: rules, sizes and alignment, no web fonts or grids.
const stylesheet = `
body { font-family: Georgia, serif; line-height: 1.45; }
a { color: inherit; text-decoration: none; }
.nameplate { text-align: center; margin-bottom: 1.4em; }
.paper-name { font-size: 2.4em; font-weight: bold; line-height: 1.1; margin: 0.25em 0; }
.ears, .dateline, .kicker, .byline, .label, .end { font-family: sans-serif; font-size: 0.7em; text-transform: uppercase; letter-spacing: 0.08em; }
.ears { border-bottom: 1px solid #000; padding-bottom: 0.3em; margin: 0; }
.dateline { border-top: 1px solid #000; border-bottom: 3px double #000; padding: 0.35em 0; margin: 0; }
.kicker { font-weight: bold; margin: 0; }
h1 { font-size: 1.6em; line-height: 1.15; margin: 0.2em 0 0.4em; }
h1.lead { font-size: 1.9em; }
h2 { font-size: 1.15em; line-height: 1.2; margin: 0.15em 0 0; }
.deck { font-style: italic; font-size: 1.1em; margin: 0 0 0.4em; }
.byline { margin: 0 0 0.6em; }
.editor { border-top: 1px solid #000; border-bottom: 1px solid #000; padding: 0.5em 0; margin: 1.2em 0; font-style: italic; }
.editor p { margin: 0.2em 0; }
.label { font-weight: bold; font-style: normal; border-bottom: 1px solid #000; padding-bottom: 0.2em; margin: 0.8em 0 0.4em; }
.brief { border-bottom: 1px solid #999; padding: 0.4em 0; }
.in-brief { border-bottom: 3px double #000; padding-bottom: 0.6em; margin-bottom: 1.2em; }
.overview { font-size: 1.05em; }
.gist { margin: 0.5em 0; }
hr { border: 0; border-top: 3px double #000; margin: 0.6em 0 1em; }
pre { white-space: pre-wrap; font-size: 0.85em; }
.end { text-align: center; margin-top: 2em; }
`

// go-epub reads CSS from a URL, so the stylesheet travels inline as a data URL.
func dataURL(mediaType, content string) string {
	return "data:" + mediaType + ";base64," + base64.StdEncoding.EncodeToString([]byte(content))
}
