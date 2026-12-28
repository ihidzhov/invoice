// Package pdf draws documents directly to PDF with embedded fonts. It needs no
// browser and no external program.
package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg" // logo formats
	_ "image/png"
	"strconv"
	"strings"
	"unicode"

	"github.com/go-fonts/dejavu/dejavusanscondensed"
	"github.com/go-fonts/dejavu/dejavusanscondensedbold"
	"github.com/go-fonts/dejavu/dejavuserifcondensed"
	"github.com/go-fonts/dejavu/dejavuserifcondensedbold"
	"github.com/signintech/gopdf"
	_ "golang.org/x/image/webp"

	"github.com/ihidzhov/invoice/internal/document"
)

// UnsupportedError reports text that the embedded fonts cannot draw correctly.
// Printing through the browser handles these scripts.
type UnsupportedError struct{ Characters string }

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("the built-in PDF fonts cannot draw these characters: %s", e.Characters)
}

const (
	mm = 72 / 25.4
	// rowDrop centers text in table rows, because gopdf aligns to the top.
	rowDrop = 1.8
)

type rgb struct{ r, g, b uint8 }

var (
	ink    = rgb{0x17, 0x24, 0x3a}
	rule   = rgb{0xd7, 0xdc, 0xe5}
	soft   = rgb{0xed, 0xf0, 0xf5}
	header = rgb{0xea, 0xf1, 0xfa}
	stripe = rgb{0xf3, 0xf5, 0xf8}
	white  = rgb{0xff, 0xff, 0xff}
	slate  = rgb{0x53, 0x62, 0x7a}
	dark   = rgb{0x33, 0x33, 0x33}
)

// painter lays out one document from top to bottom. All sizes are in points.
type painter struct {
	*gopdf.GoPdf
	paper               document.Paper
	accent              rgb
	left, right, bottom float64
	y                   float64
	base                float64 // body font size
	cellPad             float64
	columns             []float64 // right edges of the item columns
	page, pages         int
	err                 error
}

// Render draws the paper. The logo may be nil.
func Render(paper document.Paper, logo []byte, title string) ([]byte, error) {
	// The first pass counts pages for the page numbers of the second.
	first, err := render(paper, logo, title, 0)
	if err != nil {
		return nil, err
	}
	final := first
	if first.page > 1 {
		if final, err = render(paper, logo, title, first.page); err != nil {
			return nil, err
		}
	}
	return final.GetBytesPdfReturnErr()
}

func render(paper document.Paper, logo []byte, title string, pages int) (*painter, error) {
	p := &painter{GoPdf: &gopdf.GoPdf{}, paper: paper, pages: pages, base: 9.2, cellPad: 5}
	width, height := 210*mm, 297*mm
	if paper.Letter {
		width, height = 612, 792
	}
	p.Start(gopdf.Config{PageSize: gopdf.Rect{W: width, H: height}})
	p.SetInfo(gopdf.PdfInfo{Title: title})
	p.left, p.right, p.bottom = 14*mm, width-14*mm, height-15*mm
	if n, err := strconv.ParseUint(strings.TrimPrefix(paper.Accent, "#"), 16, 32); err == nil {
		p.accent = rgb{uint8(n >> 16), uint8(n >> 8), uint8(n)}
	}
	regular, bold := dejavusanscondensed.TTF, dejavusanscondensedbold.TTF
	if paper.Theme == "classic" {
		regular, bold = dejavuserifcondensed.TTF, dejavuserifcondensedbold.TTF
	}
	if err := p.AddTTFFontData("regular", regular); err != nil {
		return nil, err
	}
	if err := p.AddTTFFontData("bold", bold); err != nil {
		return nil, err
	}
	if paper.Theme == "compact" {
		p.base, p.cellPad = 8, 3.5
	}
	if err := p.checkGlyphs(); err != nil {
		return nil, err
	}
	p.newPage()
	p.heading(logo)
	p.parties()
	if !paper.Receipt {
		p.items()
	}
	p.summary()
	p.notes()
	return p, p.err
}

// shaped scripts need glyph substitution or right-to-left layout.
var shaped = []*unicode.RangeTable{unicode.Arabic, unicode.Hebrew, unicode.Syriac, unicode.Thaana, unicode.Nko, unicode.Devanagari, unicode.Bengali, unicode.Gurmukhi,
	unicode.Gujarati, unicode.Oriya, unicode.Tamil, unicode.Telugu, unicode.Kannada, unicode.Malayalam, unicode.Sinhala, unicode.Thai, unicode.Lao, unicode.Tibetan,
	unicode.Myanmar, unicode.Khmer, unicode.Mongolian}

func clean(text string) string {
	return strings.NewReplacer("\t", "    ", "\u202f", "\u00a0", "\u2009", " ", "\u200b", "", "\ufeff", "", "\u00ad", "").Replace(text)
}

func (p *painter) checkGlyphs() error {
	var all strings.Builder
	add := func(values ...string) {
		for _, value := range values {
			all.WriteString(value)
		}
	}
	d := p.paper
	add(d.Business, d.Heading, d.Number, d.From.Name, d.To.Name)
	add(d.From.Lines...)
	add(d.To.Lines...)
	for _, pair := range append(append([]document.Pair{}, d.Meta...), d.Notes...) {
		add(pair.Label, pair.Value)
	}
	for _, row := range d.Items {
		add(row.Product, row.Text, row.Quantity, row.Price, row.Amount)
		add(row.Rest...)
	}
	for _, row := range d.Summary {
		add(row.Label, row.Value)
	}
	if err := p.SetFont("regular", "", 10); err != nil {
		return err
	}
	seen, missing := map[rune]bool{}, []string{}
	for _, r := range clean(all.String()) {
		if r == '\n' || r == ' ' || seen[r] {
			continue
		}
		seen[r] = true
		if ok, err := p.IsCurrFontContainGlyph(r); r > 0xffff || err != nil || !ok || unicode.In(r, shaped...) {
			missing = append(missing, string(r))
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if len(missing) > 12 {
		missing = append(missing[:12], "…")
	}
	return &UnsupportedError{strings.Join(missing, " ")}
}

func (p *painter) fail(err error) { p.err = errors.Join(p.err, err) }

func (p *painter) font(size float64, bold bool, color rgb) {
	family := "regular"
	if bold {
		family = "bold"
	}
	p.fail(p.SetFont(family, "", size))
	p.SetTextColor(color.r, color.g, color.b)
}

func (p *painter) measure(text string) float64 {
	width, err := p.MeasureTextWidth(text)
	p.fail(err)
	return width
}

// write draws one line with its top edge at y.
func (p *painter) write(x, y float64, text string) {
	if text == "" {
		return
	}
	p.SetXY(x, y)
	p.fail(p.Cell(nil, text))
}

func (p *painter) writeRight(x, y float64, text string) { p.write(x-p.measure(text), y, text) }

// wrap breaks text at spaces, and inside words that are wider than the column.
func (p *painter) wrap(text string, width float64) []string {
	var out []string
	for _, paragraph := range strings.Split(clean(text), "\n") {
		line := ""
		for _, word := range strings.SplitAfter(paragraph, " ") {
			if p.measure(line+strings.TrimRight(word, " ")) <= width {
				line += word
				continue
			}
			if line != "" {
				out = append(out, strings.TrimRight(line, " "))
				line = ""
			}
			for p.measure(strings.TrimRight(word, " ")) > width {
				runes, cut := []rune(word), 1
				for cut < len(runes) && p.measure(string(runes[:cut+1])) <= width {
					cut++
				}
				out = append(out, string(runes[:cut]))
				word = string(runes[cut:])
			}
			line = word
		}
		out = append(out, strings.TrimRight(line, " "))
	}
	return out
}

func (p *painter) line(x1, x2, y, width float64, color rgb) {
	p.SetStrokeColor(color.r, color.g, color.b)
	p.SetLineWidth(width)
	p.Line(x1, y, x2, y)
}

func (p *painter) fill(x, y, w, h float64, color rgb) {
	p.SetFillColor(color.r, color.g, color.b)
	p.RectFromUpperLeftWithStyle(x, y, w, h, "F")
}

func (p *painter) newPage() {
	p.AddPage()
	p.page++
	p.y = 13 * mm
	if p.pages > 1 {
		p.font(7.5, false, slate)
		p.writeRight(p.right, p.bottom+12, fmt.Sprintf("%s · Page %d of %d", clean(p.paper.Number), p.page, p.pages))
	}
}

// room starts a new page when fewer than height points are left.
func (p *painter) room(height float64) bool {
	if p.y+height <= p.bottom {
		return false
	}
	p.newPage()
	return true
}

func (p *painter) leading() float64 { return p.base * 1.45 }

func (p *painter) heading(logo []byte) {
	d := p.paper
	left, right, top := p.left, p.right, p.y
	brandSize, titleSize, brand, title := 13.5, 26.0, p.accent, p.accent
	titleBold := d.Theme != "classic" && d.Theme != "minimal"
	padding := 0.0
	switch d.Theme {
	case "modern":
		p.fill(left, top, right-left, 3.75, p.accent)
		top += 3.75 + 13.5
	case "corporate":
		padding = 11
		left, right, top = left+padding, right-padding, top+padding
		brand, title = white, white
	case "minimal":
		brandSize = 11
	case "compact":
		titleSize = 19
	}
	// Measure both sides first, because the corporate band is drawn below them.
	half := (right - left) * 0.52
	var picture image.Image
	var logoW, logoH float64
	if len(logo) > 0 {
		if decoded, _, err := image.Decode(bytes.NewReader(logo)); err == nil {
			picture = decoded
			size := decoded.Bounds()
			logoW, logoH = float64(size.Dx())*0.75, float64(size.Dy())*0.75
			scale := min(1, 42*mm/logoW, 16*mm/logoH)
			logoW, logoH = logoW*scale, logoH*scale
		}
	}
	p.font(brandSize, true, brand)
	names := p.wrap(d.Business, half)
	p.font(p.base+0.4, false, title)
	numbers := p.wrap(d.Number, right-left-half-12)
	brandHeight := float64(len(names)) * brandSize * 1.2
	if picture != nil {
		brandHeight += logoH + 5
	}
	titleHeight := titleSize*1.1 + float64(len(numbers))*p.leading()
	height := max(brandHeight, titleHeight)
	if d.Theme == "corporate" {
		p.fill(p.left, p.y, p.right-p.left, height+2*padding, p.accent)
	}
	brandRight := d.Theme == "minimal"
	y := top
	if picture != nil {
		x := left
		if brandRight {
			x = right - logoW
		}
		p.fail(p.ImageFrom(picture, x, y, &gopdf.Rect{W: logoW, H: logoH}))
		y += logoH + 5
	}
	p.font(brandSize, true, brand)
	for _, name := range names {
		if brandRight {
			p.writeRight(right, y, name)
		} else {
			p.write(left, y, name)
		}
		y += brandSize * 1.2
	}
	place := func(y float64, text string) {
		if brandRight {
			p.write(left, y, text)
		} else {
			p.writeRight(right, y, text)
		}
	}
	p.font(titleSize, titleBold, title)
	place(top, d.Heading)
	p.font(p.base+0.4, false, title)
	for i, number := range numbers {
		place(top+titleSize*1.15+float64(i)*p.leading(), number)
	}
	p.y = top + height + 12
	switch d.Theme {
	case "corporate":
		p.y = top + height + padding + 17
	case "classic":
		p.line(p.left, p.right, p.y, 0.75, rgb{0x38, 0x44, 0x5a})
		p.line(p.left, p.right, p.y+2.2, 0.75, rgb{0x38, 0x44, 0x5a})
		p.y += 19
	case "modern":
		p.line(p.left, p.right, p.y, 0.75, rule)
		p.y += 17
	case "minimal":
		p.y += 5
	case "compact":
		p.y -= 5
		p.line(p.left, p.right, p.y, 1.5, p.accent)
		p.y += 11
	}
}

func (p *painter) parties() {
	d := p.paper
	left, right := p.left, p.right
	top := p.y
	if d.Theme == "corporate" {
		left, right, top = left+10, right-10, top+10
	}
	gap := 12.0
	unit := (right - left - 2*gap) / 2.7
	bottom := top
	for i, party := range []document.Party{d.From, d.To} {
		x, y := left+float64(i)*(unit+gap), top
		p.font(p.base-1, true, p.accent)
		p.write(x, y, party.Title)
		y += p.leading() + 3
		p.font(p.base, true, ink)
		for _, line := range p.wrap(party.Name, unit) {
			p.write(x, y, line)
			y += p.leading()
		}
		p.font(p.base, false, ink)
		for _, value := range party.Lines {
			for _, line := range p.wrap(value, unit) {
				p.write(x, y, line)
				y += p.leading()
			}
		}
		bottom = max(bottom, y)
	}
	x, y := left+2*(unit+gap), top
	for _, pair := range d.Meta {
		p.font(p.base-1.6, false, p.accent)
		p.write(x, y, pair.Label)
		y += p.leading() * 0.92
		p.font(p.base, false, ink)
		for _, line := range p.wrap(pair.Value, right-x) {
			p.write(x, y, line)
			y += p.leading()
		}
		y += 3
	}
	bottom = max(bottom, y)
	if d.Theme == "corporate" {
		p.SetStrokeColor(rule.r, rule.g, rule.b)
		p.SetLineWidth(0.75)
		p.RectFromUpperLeftWithStyle(p.left, p.y, p.right-p.left, bottom+7-p.y, "D")
		bottom += 7
	}
	p.y = bottom + 14
	if d.Theme == "compact" {
		p.y -= 5
	}
}

func (p *painter) itemHeader() {
	size := p.base - 1.4
	height := size*1.45 + 2*p.cellPad
	switch p.paper.Theme {
	case "modern":
		p.fill(p.left, p.y, p.right-p.left, height, header)
		p.line(p.left, p.right, p.y+height, 0.75, rule)
	case "classic":
		p.line(p.left, p.right, p.y, 0.75, slate)
		p.line(p.left, p.right, p.y+height, 0.75, slate)
	case "minimal":
		p.line(p.left, p.right, p.y+height, 1.5, dark)
	case "corporate":
		p.grid(p.y, height)
	default:
		p.line(p.left, p.right, p.y+height, 0.75, rule)
	}
	p.font(size, true, p.accent)
	p.write(p.left+4, p.y+p.cellPad+rowDrop, "Description")
	for i, label := range []string{"Qty", "Price", "Disc.", "Tax", "Amount"} {
		p.writeRight(p.columns[i+1]-4, p.y+p.cellPad+rowDrop, label)
	}
	p.y += height
}

// grid draws the cell borders of the corporate design.
func (p *painter) grid(y, height float64) {
	p.SetStrokeColor(rule.r, rule.g, rule.b)
	p.SetLineWidth(0.75)
	p.RectFromUpperLeftWithStyle(p.left, y, p.right-p.left, height, "D")
	for _, x := range p.columns[:len(p.columns)-1] {
		p.Line(x, y, x, y+height)
	}
}

func (p *painter) items() {
	width := p.right - p.left
	x := p.left
	for _, share := range []float64{0.41, 0.12, 0.13, 0.11, 0.08, 0.15} {
		x += share * width
		p.columns = append(p.columns, x)
	}
	p.room(80)
	p.itemHeader()
	for index, row := range p.paper.Items {
		p.item(index, row)
	}
}

func (p *painter) item(index int, row document.Row) {
	inner := p.columns[0] - p.left - 8
	type styled struct {
		text string
		bold bool
	}
	var text []styled
	if row.Product != "" {
		p.font(p.base, true, ink)
		for _, line := range p.wrap(row.Product, inner) {
			text = append(text, styled{line, true})
		}
	}
	p.font(p.base, false, ink)
	for _, chunk := range append([]string{row.Text}, row.Rest...) {
		for _, line := range p.wrap(chunk, inner) {
			text = append(text, styled{line, false})
		}
	}
	values := []string{row.Quantity, row.Price, row.Discount, row.Tax, row.Amount}
	cells := make([][]string, len(values))
	lines := 1
	for i, value := range values {
		cells[i] = p.wrap(value, p.columns[i+1]-p.columns[i]-8)
		lines = max(lines, len(cells[i]))
	}
	// A row that fits on one page is kept together; a longer one is split.
	full := float64(max(lines, len(text)))*p.leading() + 2*p.cellPad
	if full <= p.bottom-13*mm-40 {
		if p.room(full) {
			p.itemHeader()
		}
	} else if p.room(6 * p.leading()) {
		p.itemHeader()
	}
	for first := true; first || len(text) > 0; first = false {
		if !first {
			p.newPage()
			p.itemHeader()
			cells = nil
			lines = 0
		}
		fit := max(1, int((p.bottom-p.y-2*p.cellPad)/p.leading()))
		count := min(fit, len(text))
		height := float64(max(count, lines))*p.leading() + 2*p.cellPad
		if p.paper.Theme == "compact" && index%2 == 1 {
			p.fill(p.left, p.y, p.right-p.left, height, stripe)
		}
		if p.paper.Theme == "corporate" {
			p.grid(p.y, height)
		} else {
			p.line(p.left, p.right, p.y+height, 0.75, rule)
		}
		for i, line := range text[:count] {
			p.font(p.base, line.bold, ink)
			p.write(p.left+4, p.y+p.cellPad+rowDrop+float64(i)*p.leading(), line.text)
		}
		p.font(p.base, false, ink)
		for column, cell := range cells {
			for i, line := range cell {
				p.writeRight(p.columns[column+1]-4, p.y+p.cellPad+rowDrop+float64(i)*p.leading(), line)
			}
		}
		p.y += height
		text = text[count:]
	}
}

func (p *painter) summary() {
	width, left := 188.0, p.right-188
	if p.paper.Receipt {
		width, left = 300, p.left
	}
	right := left + width
	row := p.leading() + 6
	p.y += 10
	p.room(float64(len(p.paper.Summary))*row + 12)
	for _, entry := range p.paper.Summary {
		size, color := p.base, ink
		if entry.Class != "" {
			p.y += 3
			p.line(left, right, p.y, 0.75, rule)
			p.y += 2
		}
		if entry.Class == "sum-balance" {
			size, color = p.base+2.4, p.accent
		}
		p.font(size, entry.Class != "", color)
		value := p.wrap(entry.Value, width*0.62)
		p.write(left, p.y+3, entry.Label)
		for i, line := range value {
			p.writeRight(right, p.y+3+float64(i)*size*1.45, line)
		}
		p.y += float64(len(value))*size*1.45 + 6
	}
	p.y += 14
}

func (p *painter) notes() {
	for _, note := range p.paper.Notes {
		p.font(p.base, false, ink)
		lines := p.wrap(note.Value, p.right-p.left)
		// Keep the title together with at least two lines of its text.
		p.room(p.leading()*float64(1+min(2, len(lines))) + 5)
		p.font(p.base-1, true, p.accent)
		p.write(p.left, p.y, note.Label)
		p.y += p.leading() + 3
		for _, line := range lines {
			p.room(p.leading())
			p.font(p.base, false, ink)
			p.write(p.left, p.y, line)
			p.y += p.leading()
		}
		p.y += 9
	}
}
