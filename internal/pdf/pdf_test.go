package pdf

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/ihidzhov/invoice/internal/document"
)

func sample(theme string, letter bool, rows int) document.Paper {
	p := document.Paper{Theme: theme, Accent: "#174d9b", Letter: letter, Business: "Студио Север ЕООД", Heading: "Invoice", Number: "INV-0042",
		From:    document.Party{Title: "From", Name: "Студио Север ЕООД", Lines: []string{"бул. Витоша 15\n1000 София", "accounts@sever.example", "Tax ID: BG123456789"}},
		To:      document.Party{Title: "Bill to", Name: "Łódź Żółć & Ångström Ltd.", Lines: []string{"12 Very Long Street Name That Needs To Wrap In Its Column\nΑθήνα", "Greece", "averyveryverylongemailaddress@subdomain.example.com"}},
		Meta:    []document.Pair{{Label: "Date", Value: "Dec 28, 2026"}, {Label: "Due date", Value: "Jan 27, 2027"}, {Label: "Currency", Value: "EUR"}},
		Summary: []document.SummaryRow{{Label: "Subtotal", Value: "€12,345.00"}, {Label: "Discounts", Value: "-€45.00"}, {Label: "Tax 20%", Value: "€2,460.00"}, {Label: "Total", Value: "€14,760.00", Class: "sum-total"}, {Label: "Balance due", Value: "€14,760.00", Class: "sum-balance"}},
		Notes:   []document.Pair{{Label: "Notes", Value: "Благодарим ви! ₴ ₺ ₽ £ ¥ €"}, {Label: "Bank details", Value: "IBAN BG00 XXXX 0000 0000 0000 00\nBIC XXXXBGSF"}},
	}
	for i := range rows {
		row := document.Row{Text: fmt.Sprintf("Line %d: design consultation", i+1), Quantity: "12.5 hour", Price: "€1,180.50", Discount: "5%", Tax: "20%", Amount: "€14,018.44"}
		if i%7 == 3 {
			row.Product = "Консултация"
			row.Rest = []string{strings.Repeat("Продължение на дълго описание с много думи. ", 9)}
		}
		p.Items = append(p.Items, row)
	}
	return p
}

func logo(t *testing.T) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, 240, 80))
	for x := range 240 {
		for y := range 80 {
			img.Set(x, y, color.NRGBA{32, 101, 223, uint8(x)})
		}
	}
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

var pageCount = regexp.MustCompile(`/Type /Page\b`)

func TestRenderEveryTemplate(t *testing.T) {
	for _, theme := range []string{"classic", "modern", "minimal", "corporate", "compact"} {
		for _, letter := range []bool{false, true} {
			for _, rows := range []int{3, 42} {
				data, err := Render(sample(theme, letter, rows), logo(t), "Invoice INV-0042")
				if err != nil {
					t.Fatalf("%s: %v", theme, err)
				}
				pages := len(pageCount.FindAll(data, -1))
				if !bytes.HasPrefix(data, []byte("%PDF-")) || (rows == 3) != (pages == 1) {
					t.Errorf("%s letter=%v with %d rows has %d pages", theme, letter, rows, pages)
				}
				// Set FASTINVOICE_PDF_DIR to keep the files for a visual check.
				if dir := os.Getenv("FASTINVOICE_PDF_DIR"); dir != "" {
					name := fmt.Sprintf("%s-%v-%d.pdf", theme, map[bool]string{false: "a4", true: "letter"}[letter], rows)
					if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
	}
}

func TestRowLongerThanAPage(t *testing.T) {
	p := sample("modern", false, 1)
	p.Items[0].Rest = []string{strings.Repeat("Very long description. ", 700)}
	data, err := Render(p, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if pages := len(pageCount.FindAll(data, -1)); pages < 3 {
		t.Errorf("%d pages", pages)
	}
}

func TestUnsupportedScriptIsReported(t *testing.T) {
	for _, text := range []string{"株式会社", "شركة", "🎉"} {
		p := sample("modern", false, 1)
		p.To.Name = text
		_, err := Render(p, nil, "")
		var unsupported *UnsupportedError
		if !errors.As(err, &unsupported) {
			t.Errorf("%s: got %v", text, err)
		}
	}
}
