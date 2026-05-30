package main

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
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

func generateQRPDF(text, outputDir string) error {
	pngBytes, err := qrcode.Encode(text, qrcode.Medium, 512)
	if err != nil {
		return fmt.Errorf("QR encode failed: %w", err)
	}

	// Page size: 45x45 mm
	const (
		pageW   = 45.0
		pageH   = 45.0
		tagW    = 40.0
		tagH    = 40.0
		qrSize  = 25.0
		textPt  = 7.0
		textH   = textPt * 0.3528 // pt -> mm
		spacing = 1.0             // gap between QR and text
	)

	// Tag offset so the 40x40 tag is centered on the 45x45 page
	tagX := (pageW - tagW) / 2
	tagY := (pageH - tagH) / 2

	pdf := gofpdf.NewCustom(&gofpdf.InitType{
		UnitStr: "mm",
		Size:    gofpdf.SizeType{Wd: pageW, Ht: pageH},
	})
	pdf.SetMargins(0, 0, 0)
	pdf.SetAutoPageBreak(false, 0)
	pdf.AddPage()

	// Arial is not a built-in gofpdf font; load it from the Windows system fonts.
	pdf.AddUTF8Font("Arial", "", `C:\Windows\Fonts\arial.ttf`)
	if pdf.Err() {
		return fmt.Errorf("could not load Arial font")
	}
	pdf.SetFont("Arial", "", textPt)
	pdf.SetTextColor(0, 0, 0)
	strW := pdf.GetStringWidth(text)

	// Group: [text column (textH wide)] [spacing] [QR (qrSize wide)], centered in tag
	groupW := textH + spacing + qrSize
	groupX := tagX + (tagW-groupW)/2

	// QR centered vertically in tag
	qrX := groupX + textH + spacing
	qrY := tagY + (tagH-qrSize)/2

	// Text column baseline center, aligned to QR vertical center
	textCX := groupX + textH/2
	textCY := tagY + tagH/2

	pdf.RegisterImageOptionsReader(text, gofpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(pngBytes))
	pdf.ImageOptions(text, qrX, qrY, qrSize, qrSize, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")

	// pdf.Text writes directly to the PDF stream (no bounds checks that CellFormat has).
	// Rotating -90° (clockwise) makes text read top-to-bottom.
	// Pivot at (textCX, textCY); draw starting at (textCX - strW/2, textCY) so the
	// string is centered on the pivot after rotation.
	pdf.TransformBegin()
	pdf.TransformRotate(-90, textCX, textCY)
	pdf.Text(textCX-strW/2, textCY, text)
	pdf.TransformEnd()

	outPath := outputDir + string(os.PathSeparator) + text + ".pdf"
	return pdf.OutputFileAndClose(outPath)
}

func main() {
	if len(os.Args) < 2 {
		fmt.Println("Usage: qr-generator <input-file>")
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
