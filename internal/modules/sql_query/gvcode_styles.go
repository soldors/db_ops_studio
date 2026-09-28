package sql_query

import (
	"strconv"
	"strings"

	gio "gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"

	gvEditor "github.com/oligo/gvcode/editor"

	"db_ops_studio/internal/diagnostics"
	"db_ops_studio/internal/ui/theme"
)

// gvcodeStyles converts the existing SQL lexer output into gvcode text styles.
// This keeps SQL-specific classification in the application while gvcode owns
// shaping, selection, caret painting, and scrolling.
func (v *View) gvcodeStyles(gtx gio.Context, th *theme.Theme, page *QueryPage) []*gvEditor.TextStyle {
	if page == nil || page.Editor.Len() == 0 {
		return nil
	}
	text := page.Editor.Text()
	prof := v.profileForPage(page)
	dialect := sqlDialectOf(prof)
	textChanged := false
	if text != v.hlText || dialect != v.hlDialect {
		textChanged = true
		diagnostics.Editorf("[gvcode] text or dialect changed len=%d lines=%d dialect=%q page=%s",
			len([]rune(text)), strings.Count(text, "\n")+1, dialect, page.Title)
	}
	tokens := v.hlTokensFor(text, dialect)

	cat := v.currentCompletionCatalog(page)
	catKey := completionCatalogKey(prof, page.Database, page.Schema) + "\x00" + strconv.FormatUint(cat.Version(), 10)
	categoryChanged := false
	if catKey != v.hlCatKey {
		v.hlCatKey = catKey
		v.hlTables = cat.EntitySet()
		categoryChanged = true
	}

	runs := buildDisplayRuns(text, tokens, v.hlTables)
	styles := make([]*gvEditor.TextStyle, 0, len(runs))
	for _, run := range runs {
		if run.start >= run.end || run.text == "" {
			continue
		}
		// Leave ordinary identifiers, whitespace and punctuation on gvcode's
		// default material. Recording a style for every run makes the text
		// painter replace the default material even when no highlighting is
		// needed, which can make newly typed text disappear on some Gio
		// backends. Only semantic SQL tokens need an explicit color.
		if run.class == hlIdent {
			continue
		}
		macro := op.Record(gtx.Ops)
		paint.ColorOp{Color: hlRunColor(run.class, th)}.Add(gtx.Ops)
		colorOp := macro.Stop()
		styles = append(styles, &gvEditor.TextStyle{
			TextRange: gvEditor.TextRange{Start: run.start, End: run.end},
			Color:     colorOp,
		})
	}
	if textChanged || categoryChanged {
		diagnostics.Editorf("[gvcode] styles.build page=%q text_len=%d tokens=%d runs=%d styled=%d default_runs=%d preview=%s",
			page.Title, len([]rune(text)), len(v.hlTokens), len(runs), len(styles), len(runs)-len(styles), editorTextPreview(text))
	}
	return styles
}

func editorTextPreview(text string) string {
	runes := []rune(text)
	if len(runes) > 48 {
		runes = runes[:48]
	}
	return strconv.Quote(string(runes))
}
