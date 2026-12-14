package fetch

import (
	"strings"

	"golang.org/x/net/html"
)

// markdown 转换器的状态。
//
// 用流式 tokenizer 而不是建 DOM：省内存、不会遇到病态嵌套导致的超线性遍历，
// 也天然没有 "HTML 深度守卫" 的必要（DSH 为 turndown 加了 512 层上限，
// 因为它要先建 DOM 树；这里不存在这个问题）。

type mdWriter struct {
	b strings.Builder

	// preDepth > 0 时在代码块内，原样输出不转义。
	preDepth int
	// codeLang 是当前 <pre><code class="language-xxx"> 的语言。
	codeLang string
	// fenceWritten 表示当前代码块的 ``` 围栏已经写出。
	fenceWritten bool
	// listDepth 是当前嵌套列表层数；用于有序列表编号。
	listDepth int
	// ordered 当前列表是否有序。
	ordered bool
	// inTable 表示正在表格内；表格用 GFM 管道语法单独收集。
	inTable bool
	// tableRows 收集表格行。
	tableRows [][]string
	tableRow  []string
	// tableHeader 标记当前行是否是表头行。
	tableHeader bool
	// cellBuf 收集当前单元格的文本。
	cellBuf strings.Builder
	// cellIsHeader 标记当前单元格是 th。
	cellIsHeader bool
	// pendingNewline 标记块级元素结束后需要补一个空行。
	pendingNewline bool
	// inline 标记当前处于行内内容中（段落/标题/单元格）。
	inline bool
	// last 是最后写入的字节；用于判断块级边界而不必拷贝整个缓冲区。
	last byte
	// wrote 表示是否写过内容。
	wrote bool
	// quoteDepth 是当前引用层级；引用内用单换行，避免把引用拆散。
	quoteDepth int
	// quotePending 表示引用内处于行首，需要补 "> " 前缀。
	quotePending bool
}

// write 追加内容并记录最后一个字节。
func (w *mdWriter) write(s string) {
	if s == "" {
		return
	}
	w.b.WriteString(s)
	w.last = s[len(s)-1]
	w.wrote = true
	if w.last == '\n' && w.quoteDepth > 0 {
		w.quotePending = true
	}
}

// mdSkipTags 这些标签内的内容不进正文。
var mdSkipTags = map[string]bool{
	"head": true, "script": true, "style": true, "noscript": true, "template": true,
	"iframe": true, "object": true, "embed": true, "svg": true, "canvas": true,
	"nav": true, "footer": true, "header": true, "aside": true, "form": true,
}

// mdBlockTags 这些标签结束时要断行。
var mdBlockTags = map[string]bool{
	"p": true, "div": true, "section": true, "article": true, "main": true,
	"ul": true, "ol": true, "li": true, "dl": true, "dt": true, "dd": true,
	"blockquote": true, "pre": true, "hr": true, "table": true, "figure": true,
	"figcaption": true, "details": true, "summary": true, "address": true,
}

// mdHeadingTags 标题标签。
var mdHeadingTags = map[string]int{
	"h1": 1, "h2": 2, "h3": 3, "h4": 4, "h5": 5, "h6": 6,
}

// mdVoidTags 无闭合标签。
var mdVoidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

// ExtractMarkdown 把 HTML 转成 GFM 风格的 markdown。
//
// 覆盖：标题、段落、列表（有序/无序）、代码块围栏、行内代码、链接、图片、
// 引用、粗体/斜体、分隔线、GFM 表格。导航/页眉/页脚等块被丢弃，
// 与 ExtractText 保持同一套取舍。
func ExtractMarkdown(src string) string {
	w := &mdWriter{}
	z := html.NewTokenizer(strings.NewReader(src))
	skipDepth := 0
	// linkHref / linkText 收集 <a> 的 href 与文本。
	var linkHref string
	var linkText strings.Builder
	inLink := false
	// strongDepth / emDepth 计数。
	strongDepth, emDepth := 0, 0

	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		switch tt {
		case html.StartTagToken:
			tok := z.Token()
			name := strings.ToLower(tok.Data)
			if mdSkipTags[name] {
				skipDepth++
				continue
			}
			if skipDepth > 0 {
				continue
			}
			switch {
			case mdHeadingTags[name] > 0:
				w.breakBlock()
				w.write(strings.Repeat("#", mdHeadingTags[name]) + " ")
				w.inline = true
			case name == "pre":
				w.breakBlock()
				w.preDepth++
				w.codeLang = ""
				w.fenceWritten = false
			case name == "code":
				if w.preDepth > 0 {
					// 围栏延迟到此刻，才能带上 <code class="language-go"> 的语言
					if !w.fenceWritten {
						lang := ""
						if cls := attr(tok, "class"); cls != "" {
							for _, c := range strings.Fields(cls) {
								if strings.HasPrefix(c, "language-") {
									lang = strings.TrimPrefix(c, "language-")
								}
							}
						}
						w.write("```" + lang + "\n")
						w.fenceWritten = true
					}
					continue
				}
				w.write("`")
			case name == "strong" || name == "b":
				strongDepth++
				w.write("**")
			case name == "em" || name == "i":
				emDepth++
				w.write("*")
			case name == "del" || name == "s" || name == "strike":
				w.write("~~")
			case name == "br":
				w.write("\n")
			case name == "hr":
				w.breakBlock()
				w.write("---")
				w.pendingNewline = true
			case name == "blockquote":
				w.breakBlock()
				w.quoteDepth++
				w.write("> ")
				w.quotePending = false
			case name == "ul":
				w.breakBlock()
				w.listDepth++
				w.ordered = false
			case name == "ol":
				w.breakBlock()
				w.listDepth++
				w.ordered = true
			case name == "li":
				w.breakBlock()
				marker := "- "
				if w.ordered {
					marker = "1. "
				}
				w.write(strings.Repeat("  ", maxInt(w.listDepth-1, 0)) + marker)
			case name == "a":
				inLink = true
				linkHref = attr(tok, "href")
				linkText.Reset()
			case name == "img":
				alt := attr(tok, "alt")
				src := attr(tok, "src")
				if src != "" {
					w.write("![" + alt + "](" + src + ")")
				}
			case name == "table":
				w.breakBlock()
				w.inTable = true
				w.tableRows = nil
			case name == "tr":
				w.tableRow = nil
				w.tableHeader = false
			case name == "th":
				w.cellIsHeader = true
				w.cellBuf.Reset()
			case name == "td":
				w.cellIsHeader = false
				w.cellBuf.Reset()
			default:
				if mdBlockTags[name] {
					w.breakBlock()
				}
			}
		case html.EndTagToken:
			tok := z.Token()
			name := strings.ToLower(tok.Data)
			if mdSkipTags[name] {
				if skipDepth > 0 {
					skipDepth--
				}
				continue
			}
			if skipDepth > 0 {
				continue
			}
			switch {
			case mdHeadingTags[name] > 0:
				w.breakBlock()
				w.inline = false
			case name == "pre":
				if w.preDepth > 0 {
					w.preDepth--
				}
				if w.preDepth == 0 {
					if !w.fenceWritten {
						w.write("```\n")
						w.fenceWritten = true
					}
					// 内容已以换行结尾时不要再补，否则会多出一个空行
					if w.last != '\n' {
						w.write("\n")
					}
					w.write("```")
					w.pendingNewline = true
				}
			case name == "code":
				if w.preDepth > 0 {
					// 围栏延迟到此刻，才能带上 <code class="language-go"> 的语言
					if !w.fenceWritten {
						lang := ""
						if cls := attr(tok, "class"); cls != "" {
							for _, c := range strings.Fields(cls) {
								if strings.HasPrefix(c, "language-") {
									lang = strings.TrimPrefix(c, "language-")
								}
							}
						}
						w.write("```" + lang + "\n")
						w.fenceWritten = true
					}
					continue
				}
				w.write("`")
			case name == "strong" || name == "b":
				if strongDepth > 0 {
					strongDepth--
				}
				w.write("**")
			case name == "em" || name == "i":
				if emDepth > 0 {
					emDepth--
				}
				w.write("*")
			case name == "del" || name == "s" || name == "strike":
				w.write("~~")
			case name == "blockquote":
				if w.quoteDepth > 0 {
					w.quoteDepth--
				}
				w.pendingNewline = true
			case name == "ul" || name == "ol":
				if w.listDepth > 0 {
					w.listDepth--
				}
				w.pendingNewline = true
			case name == "li":
				w.pendingNewline = true
			case name == "a":
				if inLink {
					inLink = false
					text := strings.TrimSpace(linkText.String())
					if linkHref != "" {
						w.write("[" + text + "](" + linkHref + ")")
					} else if text != "" {
						w.write(text)
					}
				}
			case name == "th" || name == "td":
				cell := strings.TrimSpace(collapseSpace(w.cellBuf.String()))
				w.tableRow = append(w.tableRow, strings.ReplaceAll(cell, "|", "\\|"))
				if w.cellIsHeader {
					w.tableHeader = true
				}
				w.cellBuf.Reset()
			case name == "tr":
				if len(w.tableRow) > 0 {
					w.tableRows = append(w.tableRows, w.tableRow)
				}
				w.tableRow = nil
			case name == "table":
				w.writeTable()
				w.inTable = false
				w.pendingNewline = true
			default:
				if mdBlockTags[name] {
					w.pendingNewline = true
				}
			}
		case html.TextToken:
			if skipDepth > 0 {
				continue
			}
			txt := z.Token().Data
			if w.preDepth > 0 {
				if !w.fenceWritten {
					w.write("```")
					w.fenceWritten = true
				}
				w.write(txt)
				continue
			}
			if w.inTable {
				w.cellBuf.WriteString(txt)
				continue
			}
			if inLink {
				linkText.WriteString(txt)
				continue
			}
			if w.quoteDepth > 0 && w.quotePending {
				w.write("> ")
				w.quotePending = false
			}
			if w.inline {
				w.write(txt)
			} else {
				w.write(collapseSpace(txt))
			}
		}
	}
	return cleanMarkdown(w.b.String())
}

// writeByte 追加一个字节并记录。
func (w *mdWriter) writeByte(c byte) {
	w.b.WriteByte(c)
	w.last = c
	w.wrote = true
}

// breakLine 在块级边界补一个换行（引用内用，避免拆散引用）。
func (w *mdWriter) breakLine() {
	if !w.wrote {
		return
	}
	if w.last != '\n' {
		w.write("\n")
	}
}

// breakBlock 在块级边界补一个空行（幂等）。引用内部退化成单换行。
func (w *mdWriter) breakBlock() {
	if !w.wrote {
		return
	}
	if w.quoteDepth > 0 {
		w.breakLine()
		return
	}
	if w.last == '\n' {
		// 已有换行，再补一个形成空行；连续调用不会叠加超过一个空行。
		w.writeByte('\n')
		return
	}
	w.write("\n\n")
}

// writeTable 输出 GFM 表格。
func (w *mdWriter) writeTable() {
	if len(w.tableRows) == 0 {
		return
	}
	cols := 0
	for _, r := range w.tableRows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	if cols == 0 {
		return
	}
	// 表头行：优先用第一行，否则造一行空的。
	head := w.tableRows[0]
	body := w.tableRows[1:]
	if !w.tableHeader && len(head) > 0 {
		body = w.tableRows
		head = make([]string, cols)
	}
	var sb strings.Builder
	writeRow := func(cells []string) {
		sb.WriteString("|")
		for i := 0; i < cols; i++ {
			c := ""
			if i < len(cells) {
				c = cells[i]
			}
			sb.WriteString(" " + c + " |")
		}
		sb.WriteString("\n")
	}
	writeRow(head)
	sb.WriteString("|")
	for i := 0; i < cols; i++ {
		sb.WriteString(" --- |")
	}
	sb.WriteString("\n")
	for _, r := range body {
		writeRow(r)
	}
	w.write(sb.String())
}

// attr 取标签属性值。
func attr(tok html.Token, name string) string {
	for _, a := range tok.Attr {
		if strings.EqualFold(a.Key, name) {
			return a.Val
		}
	}
	return ""
}

// collapseSpace 把连续空白压成单个空格。
func collapseSpace(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	space := false
	for _, r := range s {
		if r == ' ' || r == '\t' || r == '\r' || r == '\n' {
			if !space {
				b.WriteByte(' ')
				space = true
			}
			continue
		}
		b.WriteRune(r)
		space = false
	}
	return b.String()
}

// cleanMarkdown 收尾：压掉 3 个以上连续空行，去行尾空格。
func cleanMarkdown(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	blank := 0
	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		if l == "" {
			blank++
			if blank > 1 {
				continue
			}
		} else {
			blank = 0
		}
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
