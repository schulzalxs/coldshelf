package label

import (
	"bytes"
	"fmt"
	"html"
	"strings"
	"unicode/utf8"

	"github.com/CAOShurong/coldshelf/internal/catalog"
	qrcode "github.com/skip2/go-qrcode"
)

// Use a standard offline payload recognized by phone camera apps.
// Do not include scan dates, mount paths, or mutable catalog statistics.
func SVG(drive catalog.Drive) ([]byte, error) {
	id, kind := drive.DiskSerial(), "DISK SERIAL"
	if id == "" {
		id, kind = drive.ID, "CATALOG ID"
	}
	clean := strings.NewReplacer("\\", "\\\\", ";", "\\;", ",", "\\,", "\r", "", "\n", "").Replace(id)
	payload := "BEGIN:VCARD\r\nVERSION:3.0\r\nN:ColdShelf " + clean + ";;;;\r\nFN:ColdShelf " + clean + "\r\nNOTE:" + kind + " " + clean + "\r\nEND:VCARD\r\n"
	code, err := qrcode.New(payload, qrcode.Medium)
	if err != nil {
		return nil, fmt.Errorf("create label QR: %w", err)
	}
	bitmap := code.Bitmap()
	module := 480 / len(bitmap)
	start := 360 - module*len(bitmap)/2
	var out bytes.Buffer
	out.WriteString(`<svg xmlns="http://www.w3.org/2000/svg" width="1200" height="720" viewBox="0 0 1200 720" role="img" aria-labelledby="title">
 <title id="title">ColdShelf drive label</title>
 <rect width="1200" height="720" rx="40" fill="#f4f0e7"/>
 <rect x="32" y="32" width="1136" height="656" rx="28" fill="none" stroke="#172019" stroke-width="3"/>
 <rect x="76" y="95" width="218" height="56" rx="10" fill="#d7ff64"/>
 <g font-family="Arial, sans-serif" fill="#172019">
 <text x="99" y="133" font-weight="bold" font-size="30">COLDSHELF</text>`)
	text := func(y, size int, value string) {
		fit := ""
		if utf8.RuneCountInString(value)*size > 515 {
			fit = ` textLength="515" lengthAdjust="spacingAndGlyphs"`
		}
		fmt.Fprintf(&out, `<text x="76" y="%d" font-size="%d"%s>%s</text>`, y, size, fit, html.EscapeString(value))
	}
	text(256, 50, drive.Name)
	text(332, 22, kind)
	text(385, 35, id)
	text(472, 22, "LOCATION")
	location := drive.Location
	if strings.TrimSpace(location) == "" {
		location = "_______________________"
	}
	text(524, 32, location)
	text(619, 23, "Scan for an offline contact card")
	out.WriteString(`</g><rect x="624" y="96" width="528" height="528" rx="18" fill="white"/><g fill="black" shape-rendering="crispEdges">`)
	for row, line := range bitmap {
		for col, on := range line {
			if on {
				fmt.Fprintf(&out, `<rect x="%d" y="%d" width="%d" height="%d"/>`, 528+start+col*module, start+row*module, module, module)
			}
		}
	}
	out.WriteString("</g></svg>")
	return out.Bytes(), nil
}
