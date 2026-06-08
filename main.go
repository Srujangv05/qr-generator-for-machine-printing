package main

import (
	"archive/zip"
	"bufio"
	"bytes"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/phpdave11/gofpdf"
	qrcode "github.com/skip2/go-qrcode"
)

func readStrings(filePath string) ([]string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return nil, fmt.Errorf("could not open file: %w", err)
	}
	defer f.Close()

	var entries []string
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line != "" {
			entries = append(entries, line)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading file: %w", err)
	}
	return entries, nil
}

// qrParams describes everything needed to lay out one QR + label tag on a page.
type qrParams struct {
	text     string
	pageW    float64
	pageH    float64
	qrSize   float64
	textPt   float64
	fontName string
	fontPath string
}

// buildQRPDF renders a single QR code + rotated label onto a custom-sized page
// and writes the resulting PDF to w.
func buildQRPDF(p qrParams, w *bytes.Buffer) error {
	pngBytes, err := qrcode.Encode(p.text, qrcode.Medium, 512)
	if err != nil {
		return fmt.Errorf("QR encode failed: %w", err)
	}

	const (
		margin  = 2.5  // inset of the label tag from the page edge, in mm
		spacing = 1.0  // gap between text column and QR code, in mm
	)
	textH := p.textPt * 0.3528 // pt -> mm

	tagW := p.pageW - 2*margin
	tagH := p.pageH - 2*margin
	tagX := margin
	tagY := margin

	pdf := gofpdf.NewCustom(&gofpdf.InitType{
		UnitStr: "mm",
		Size:    gofpdf.SizeType{Wd: p.pageW, Ht: p.pageH},
	})
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)
	pdf.AddPage()

	pdf.AddUTF8Font(p.fontName, "", p.fontPath)
	if pdf.Err() {
		return fmt.Errorf("could not load font %q from %s", p.fontName, p.fontPath)
	}
	pdf.SetFont(p.fontName, "", p.textPt)
	pdf.SetTextColor(0, 0, 0)
	strW := pdf.GetStringWidth(p.text)

	// Group: [text column (textH wide)] [spacing] [QR (qrSize wide)], centered in tag
	groupW := textH + spacing + p.qrSize
	groupX := tagX + (tagW-groupW)/2

	// QR centered vertically in tag
	qrX := groupX + textH + spacing
	qrY := tagY + (tagH-p.qrSize)/2

	// Text column baseline center, aligned to QR vertical center
	textCX := groupX + textH/2
	textCY := tagY + tagH/2

	pdf.RegisterImageOptionsReader(p.text, gofpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(pngBytes))
	pdf.ImageOptions(p.text, qrX, qrY, p.qrSize, p.qrSize, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")

	// pdf.Text writes directly to the PDF stream (no bounds checks that CellFormat has).
	// Rotating -90° (clockwise) makes text read top-to-bottom.
	// Pivot at (textCX, textCY); draw starting at (textCX - strW/2, textCY) so the
	// string is centered on the pivot after rotation.
	pdf.TransformBegin()
	pdf.TransformRotate(-90, textCX, textCY)
	pdf.Text(textCX-strW/2, textCY, p.text)
	pdf.TransformEnd()

	return pdf.Output(w)
}

func generateQRPDF(text, outputDir string) error {
	var buf bytes.Buffer
	if err := buildQRPDF(qrParams{
		text:     text,
		pageW:    45,
		pageH:    45,
		qrSize:   25,
		textPt:   7,
		fontName: "Arial",
		fontPath: `C:\Windows\Fonts\arial.ttf`,
	}, &buf); err != nil {
		return err
	}

	outPath := outputDir + string(os.PathSeparator) + text + ".pdf"
	return os.WriteFile(outPath, buf.Bytes(), 0644)
}

// --- Web frontend -----------------------------------------------------------

type fontOption struct {
	Name string
	Path string
}

// Pre-coded font choices, loaded from the local Windows font directory.
var fontOptions = []fontOption{
	{"Arial", `C:\Windows\Fonts\arial.ttf`},
	{"Times New Roman", `C:\Windows\Fonts\times.ttf`},
	{"Courier New", `C:\Windows\Fonts\cour.ttf`},
	{"Calibri", `C:\Windows\Fonts\calibri.ttf`},
	{"Verdana", `C:\Windows\Fonts\verdana.ttf`},
	{"Georgia", `C:\Windows\Fonts\georgia.ttf`},
	{"Tahoma", `C:\Windows\Fonts\tahoma.ttf`},
	{"Comic Sans MS", `C:\Windows\Fonts\comic.ttf`},
}

func fontByName(name string) (fontOption, bool) {
	for _, f := range fontOptions {
		if f.Name == name {
			return f, true
		}
	}
	return fontOption{}, false
}

var filenameReplacer = strings.NewReplacer(
	"/", "_", `\`, "_", ":", "_", "*", "_", "?", "_", `"`, "_", "<", "_", ">", "_", "|", "_",
)

func sanitizeFilename(s string) string {
	return filenameReplacer.Replace(s)
}

const indexHTML = `<!DOCTYPE html>
<html>
<head>
<meta charset="utf-8">
<title>QR PDF Generator</title>
<style>
  body { font-family: sans-serif; max-width: 640px; margin: 40px auto; padding: 0 20px; color: #222; }
  label { display: block; margin-top: 14px; font-weight: bold; }
  input, select, textarea { width: 100%; padding: 6px; margin-top: 4px; box-sizing: border-box; font-size: 14px; }
  textarea { height: 120px; font-family: monospace; }
  button { margin-top: 24px; padding: 10px 24px; font-size: 16px; cursor: pointer; }
  .row { display: flex; gap: 16px; }
  .row > div { flex: 1; }
  .hint { color: #666; font-weight: normal; font-size: 12px; }

  .preview-page { position: relative; border: 1px solid #999; background: #fff; box-sizing: border-box; }
  .preview-tag { position: absolute; border: 1px dashed #bbb; box-sizing: border-box; }
  .preview-qr { position: absolute; image-rendering: pixelated; }
  .preview-text { position: absolute; white-space: nowrap; transform-origin: center; transform: translate(-50%, -50%) rotate(-90deg); }
  .preview-empty { color: #888; font-size: 13px; margin-top: 12px; }
</style>
</head>
<body>
  <h1>QR PDF Generator</h1>
  <form method="POST" action="/generate">
    <label for="text">Text <span class="hint">(one entry per line; multiple entries download as a .zip)</span></label>
    <textarea id="text" name="text" placeholder="Enter one or more lines of text" required></textarea>

    <label for="font">Font</label>
    <select id="font" name="font">
      {{range .}}<option value="{{.Name}}">{{.Name}}</option>{{end}}
    </select>

    <div class="row">
      <div>
        <label for="pageW">PDF width (mm)</label>
        <input type="number" id="pageW" name="pageW" value="45" min="5" step="0.1" required>
      </div>
      <div>
        <label for="pageH">PDF height (mm)</label>
        <input type="number" id="pageH" name="pageH" value="45" min="5" step="0.1" required>
      </div>
    </div>

    <div class="row">
      <div>
        <label for="qrSize">QR code size (mm)</label>
        <input type="number" id="qrSize" name="qrSize" value="25" min="1" step="0.1" required>
      </div>
      <div>
        <label for="textSize">Text size (pt)</label>
        <input type="number" id="textSize" name="textSize" value="7" min="1" step="0.1" required>
      </div>
    </div>

    <button type="submit">Generate PDF(s)</button>
  </form>

  <h2>Preview <span class="hint">(approximate — shows the first line of text)</span></h2>
  <div id="previewEmpty" class="preview-empty">Enter some text above to see a preview.</div>
  <div id="previewPage" class="preview-page" style="display:none">
    <div id="previewTag" class="preview-tag"></div>
    <img id="previewQR" class="preview-qr" alt="QR code preview">
    <span id="previewText" class="preview-text"></span>
  </div>

<script>
  // Mirrors the layout constants used server-side in buildQRPDF.
  var MARGIN = 2.5;   // mm, inset of label tag from page edge
  var SPACING = 1.0;  // mm, gap between text column and QR
  var PREVIEW_MAX = 260; // px, the larger page dimension is scaled to this

  var FONT_CSS = {
    "Arial": "Arial, sans-serif",
    "Times New Roman": "'Times New Roman', serif",
    "Courier New": "'Courier New', monospace",
    "Calibri": "Calibri, sans-serif",
    "Verdana": "Verdana, sans-serif",
    "Georgia": "Georgia, serif",
    "Tahoma": "Tahoma, sans-serif",
    "Comic Sans MS": "'Comic Sans MS', cursive"
  };

  var page = document.getElementById('previewPage');
  var tag = document.getElementById('previewTag');
  var qrImg = document.getElementById('previewQR');
  var textEl = document.getElementById('previewText');
  var empty = document.getElementById('previewEmpty');

  var previewTimer = null;
  function schedulePreview() {
    clearTimeout(previewTimer);
    previewTimer = setTimeout(updatePreview, 200);
  }

  function firstLine(s) {
    var lines = s.split('\n');
    for (var i = 0; i < lines.length; i++) {
      var t = lines[i].trim();
      if (t) return t;
    }
    return '';
  }

  var lastQRText = null;

  function updatePreview() {
    var text = firstLine(document.getElementById('text').value);
    var font = document.getElementById('font').value;
    var pageW = parseFloat(document.getElementById('pageW').value);
    var pageH = parseFloat(document.getElementById('pageH').value);
    var qrSize = parseFloat(document.getElementById('qrSize').value);
    var textPt = parseFloat(document.getElementById('textSize').value);

    if (!text || !(pageW > 0) || !(pageH > 0) || !(qrSize > 0) || !(textPt > 0)) {
      page.style.display = 'none';
      empty.style.display = '';
      lastQRText = null;
      return;
    }
    page.style.display = '';
    empty.style.display = 'none';

    var scale = PREVIEW_MAX / Math.max(pageW, pageH);
    var textH = textPt * 0.3528;

    var tagW = pageW - 2 * MARGIN;
    var tagH = pageH - 2 * MARGIN;
    var tagX = MARGIN, tagY = MARGIN;

    var groupW = textH + SPACING + qrSize;
    var groupX = tagX + (tagW - groupW) / 2;

    var qrX = groupX + textH + SPACING;
    var qrY = tagY + (tagH - qrSize) / 2;

    var textCX = groupX + textH / 2;
    var textCY = tagY + tagH / 2;

    page.style.width = (pageW * scale) + 'px';
    page.style.height = (pageH * scale) + 'px';

    tag.style.left = (tagX * scale) + 'px';
    tag.style.top = (tagY * scale) + 'px';
    tag.style.width = (tagW * scale) + 'px';
    tag.style.height = (tagH * scale) + 'px';

    qrImg.style.left = (qrX * scale) + 'px';
    qrImg.style.top = (qrY * scale) + 'px';
    qrImg.style.width = (qrSize * scale) + 'px';
    qrImg.style.height = (qrSize * scale) + 'px';
    if (lastQRText !== text) {
      qrImg.src = '/qr?text=' + encodeURIComponent(text);
      lastQRText = text;
    }

    textEl.textContent = text;
    textEl.style.fontFamily = FONT_CSS[font] || font;
    textEl.style.fontSize = Math.max(textH * scale, 1) + 'px';
    textEl.style.left = (textCX * scale) + 'px';
    textEl.style.top = (textCY * scale) + 'px';
  }

  var watched = ['text', 'font', 'pageW', 'pageH', 'qrSize', 'textSize'];
  for (var i = 0; i < watched.length; i++) {
    var el = document.getElementById(watched[i]);
    el.addEventListener('input', schedulePreview);
    el.addEventListener('change', schedulePreview);
  }
  updatePreview();
</script>
</body>
</html>
`

var indexTmpl = template.Must(template.New("index").Parse(indexHTML))

func handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" {
		http.NotFound(w, r)
		return
	}
	if err := indexTmpl.Execute(w, fontOptions); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
	}
}

// handleQR serves a plain PNG of the QR code for ?text=..., used by the
// live preview so it doesn't have to re-render a full PDF on every keystroke.
func handleQR(w http.ResponseWriter, r *http.Request) {
	text := strings.TrimSpace(r.URL.Query().Get("text"))
	if text == "" {
		http.Error(w, "missing text parameter", http.StatusBadRequest)
		return
	}
	png, err := qrcode.Encode(text, qrcode.Medium, 256)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(png)
}

func handleGenerate(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form submission", http.StatusBadRequest)
		return
	}

	var entries []string
	for _, line := range strings.Split(r.FormValue("text"), "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			entries = append(entries, line)
		}
	}
	if len(entries) == 0 {
		http.Error(w, "enter at least one line of text", http.StatusBadRequest)
		return
	}

	font, ok := fontByName(r.FormValue("font"))
	if !ok {
		http.Error(w, "unknown font selected", http.StatusBadRequest)
		return
	}

	pageW, errW := strconv.ParseFloat(r.FormValue("pageW"), 64)
	pageH, errH := strconv.ParseFloat(r.FormValue("pageH"), 64)
	qrSize, errQ := strconv.ParseFloat(r.FormValue("qrSize"), 64)
	textPt, errT := strconv.ParseFloat(r.FormValue("textSize"), 64)
	if errW != nil || errH != nil || errQ != nil || errT != nil ||
		pageW <= 0 || pageH <= 0 || qrSize <= 0 || textPt <= 0 {
		http.Error(w, "PDF width/height, QR size and text size must be positive numbers", http.StatusBadRequest)
		return
	}

	if len(entries) == 1 {
		text := entries[0]
		var buf bytes.Buffer
		if err := buildQRPDF(qrParams{
			text: text, pageW: pageW, pageH: pageH, qrSize: qrSize, textPt: textPt,
			fontName: font.Name, fontPath: font.Path,
		}, &buf); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.pdf"`, sanitizeFilename(text)))
		w.Write(buf.Bytes())
		return
	}

	var zipBuf bytes.Buffer
	zw := zip.NewWriter(&zipBuf)
	for _, text := range entries {
		var pdfBuf bytes.Buffer
		if err := buildQRPDF(qrParams{
			text: text, pageW: pageW, pageH: pageH, qrSize: qrSize, textPt: textPt,
			fontName: font.Name, fontPath: font.Path,
		}, &pdfBuf); err != nil {
			http.Error(w, fmt.Sprintf("failed to generate %q: %v", text, err), http.StatusInternalServerError)
			return
		}
		fw, err := zw.Create(sanitizeFilename(text) + ".pdf")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if _, err := fw.Write(pdfBuf.Bytes()); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
	}
	if err := zw.Close(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="qr-codes.zip"`)
	w.Write(zipBuf.Bytes())
}

func runServer(addr string) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/", handleIndex)
	mux.HandleFunc("/qr", handleQR)
	mux.HandleFunc("/generate", handleGenerate)
	fmt.Printf("Listening on http://localhost%s\n", addr)
	return http.ListenAndServe(addr, mux)
}

// --- CLI ---------------------------------------------------------------------

func main() {
	if len(os.Args) >= 2 && os.Args[1] == "serve" {
		addr := ":8080"
		if len(os.Args) >= 3 {
			addr = os.Args[2]
		}
		if err := runServer(addr); err != nil {
			fmt.Println("Server error:", err)
			os.Exit(1)
		}
		return
	}

	if len(os.Args) < 2 {
		fmt.Println("Usage:")
		fmt.Println("  qr-generator <input-file>   generate PDFs from a text file")
		fmt.Println("  qr-generator serve [addr]   start the web frontend (default :8080)")
		os.Exit(1)
	}

	entries, err := readStrings(os.Args[1])
	if err != nil {
		fmt.Println("Error:", err)
		os.Exit(1)
	}

	outputDir := "output"
	if err := os.MkdirAll(outputDir, 0755); err != nil {
		fmt.Println("Error creating output dir:", err)
		os.Exit(1)
	}

	fmt.Printf("Generating %d QR PDFs...\n", len(entries))
	for _, e := range entries {
		if err := generateQRPDF(e, outputDir); err != nil {
			fmt.Printf("  FAILED  %s: %v\n", e, err)
		} else {
			fmt.Printf("  OK      %s.pdf\n", e)
		}
	}
	fmt.Println("Done.")
}
