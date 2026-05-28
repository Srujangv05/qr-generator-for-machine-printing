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

	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.AddPage()

	const (
		pageW      = 210.0
		pageH      = 297.0
		marginLeft = 10.0
		marginTop  = 40.0
		qrSize     = 150.0
	)

	// QR: centered on page
	pdf.RegisterImageOptionsReader(text, gofpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(pngBytes))
	pdf.ImageOptions(text, (pageW-qrSize)/2, (pageH-qrSize)/2, qrSize, qrSize, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")

	// Vertical text: one char per line, left-aligned
	chars := []rune(text)
	n := float64(len(chars))
	availH := pageH - 2*marginTop

	// Fixed small font; scale down only if chars would overflow the page
	fontSize := 20.0
	cellH := fontSize * 0.353 * 1.2
	if n*cellH > availH {
		cellH = availH / n
		fontSize = cellH / (0.353 * 1.2)
	}

	pdf.SetFont("Courier", "B", fontSize)
	pdf.SetTextColor(0, 0, 0)

	for i, ch := range chars {
		pdf.SetXY(marginLeft, marginTop+float64(i)*cellH)
		pdf.CellFormat(20, cellH, string(ch), "", 0, "LM", false, 0, "")
	}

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
