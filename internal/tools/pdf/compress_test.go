package pdf

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"caramel/internal/tools/compress"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/phpdave11/gofpdf"
)

func makePDFTestImage(t *testing.T, w, h int, asPNG bool, transparent bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := uint8(255)
			if transparent && x < w/3 && y < h/3 {
				a = 128
			}
			// Gradiente suave com variação contínua (típico de foto/ilustração)
			r := uint8((x * 255) / max(w, 1))
			g := uint8((y * 255) / max(h, 1))
			b := uint8(((x + y) * 127) / max(w+h, 1))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	var buf bytes.Buffer
	if asPNG {
		enc := png.Encoder{CompressionLevel: png.NoCompression}
		if err := enc.Encode(&buf, img); err != nil {
			t.Fatalf("gerar PNG: %v", err)
		}
		return buf.Bytes()
	}
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatalf("gerar JPEG: %v", err)
	}
	return buf.Bytes()
}

func TestCompressPDFHeavyImagesAndValidate(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "apostila.pdf")
	outPath := filepath.Join(dir, "apostila_out.pdf")

	doc := gofpdf.New("P", "mm", "A4", "")
	doc.AddPage()
	doc.SetFont("Arial", "", 12)
	doc.Cell(40, 10, "Pagina 1 - Texto vetorial preservado")
	doc.RegisterImageOptionsReader("foto1", gofpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(makePDFTestImage(t, 600, 450, true, false)))
	doc.ImageOptions("foto1", 10, 30, 120, 90, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")

	// Reutiliza a mesma imagem na página 2 (mesmo XObject compartilhado)
	doc.AddPage()
	doc.Cell(40, 10, "Pagina 2 - Logo compartilhado")
	doc.ImageOptions("foto1", 10, 30, 60, 45, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")
	doc.RegisterImageOptionsReader("foto2", gofpdf.ImageOptions{ImageType: "JPG"}, bytes.NewReader(makePDFTestImage(t, 500, 400, false, false)))
	doc.ImageOptions("foto2", 10, 90, 100, 80, false, gofpdf.ImageOptions{ImageType: "JPG"}, 0, "")

	if err := doc.OutputFileAndClose(inPath); err != nil {
		t.Fatalf("gerar PDF de teste: %v", err)
	}

	opts, err := compress.ResolveOptions(compress.Options{Preset: compress.PresetBalanced})
	if err != nil {
		t.Fatalf("ResolveOptions: %v", err)
	}

	res, err := CompressPDF(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("CompressPDF: %v", err)
	}
	if res.State != "compressed" {
		t.Fatalf("esperado state=compressed, obtido %q (%s)", res.State, res.Reason)
	}
	if res.Pages != 2 {
		t.Fatalf("esperado 2 páginas, obtido %d", res.Pages)
	}
	if res.Images.Total != 2 || res.Images.Compressed != 2 {
		t.Fatalf("esperado 2 XObjects únicos comprimidos (reuso deduplicado), obtido %+v", res.Images)
	}
	if res.CompressedBytes >= res.OriginalBytes {
		t.Fatalf("esperado redução de tamanho: %d -> %d", res.OriginalBytes, res.CompressedBytes)
	}

	if err := api.ValidateFile(outPath, model.NewDefaultConfiguration()); err != nil {
		t.Fatalf("PDF comprimido inválido: %v", err)
	}
	pages, err := api.PageCountFile(outPath)
	if err != nil || pages != 2 {
		t.Fatalf("contagem de páginas após compressão: %d (err=%v)", pages, err)
	}
}

func TestCompressPDFWithSMaskTransparency(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "smask.pdf")
	outPath := filepath.Join(dir, "smask_out.pdf")

	doc := gofpdf.New("P", "mm", "A4", "")
	doc.AddPage()
	doc.RegisterImageOptionsReader("alpha", gofpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(makePDFTestImage(t, 400, 300, true, true)))
	doc.ImageOptions("alpha", 10, 20, 100, 75, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")
	if err := doc.OutputFileAndClose(inPath); err != nil {
		t.Fatalf("gerar PDF com SMask: %v", err)
	}

	opts, _ := compress.ResolveOptions(compress.Options{Preset: compress.PresetLight, MaxDim: 200})
	res, err := CompressPDF(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("CompressPDF com SMask: %v", err)
	}
	if res.State == "compressed" {
		if err := api.ValidateFile(outPath, model.NewDefaultConfiguration()); err != nil {
			t.Fatalf("PDF com SMask inválido após compressão: %v", err)
		}
	}
}

func TestCompressPDFTextOnlyDryRunInPlaceAndInvalid(t *testing.T) {
	dir := t.TempDir()

	// 1. Apenas texto -> skipped
	textPDF := filepath.Join(dir, "texto.pdf")
	textOut := filepath.Join(dir, "texto_out.pdf")
	doc := gofpdf.New("P", "mm", "A4", "")
	doc.AddPage()
	doc.SetFont("Arial", "", 12)
	doc.Cell(40, 10, "Somente texto vetorial")
	if err := doc.OutputFileAndClose(textPDF); err != nil {
		t.Fatalf("gerar PDF textual: %v", err)
	}

	opts, _ := compress.ResolveOptions(compress.Options{Preset: compress.PresetBalanced})
	res, err := CompressPDF(textPDF, textOut, opts)
	if err != nil {
		t.Fatalf("CompressPDF textual: %v", err)
	}
	if res.State != "skipped" {
		t.Fatalf("esperado skipped para PDF sem imagens, obtido %s", res.State)
	}
	if _, err := os.Stat(textOut); !os.IsNotExist(err) {
		t.Fatalf("não deveria gravar arquivo quando skipped")
	}

	// 2. Dry-run e in-place em PDF com imagem
	imgPDF := filepath.Join(dir, "img.pdf")
	doc2 := gofpdf.New("P", "mm", "A4", "")
	doc2.AddPage()
	doc2.RegisterImageOptionsReader("foto", gofpdf.ImageOptions{ImageType: "PNG"}, bytes.NewReader(makePDFTestImage(t, 500, 400, true, false)))
	doc2.ImageOptions("foto", 10, 20, 120, 90, false, gofpdf.ImageOptions{ImageType: "PNG"}, 0, "")
	if err := doc2.OutputFileAndClose(imgPDF); err != nil {
		t.Fatalf("gerar PDF com imagem: %v", err)
	}

	dryOut := filepath.Join(dir, "nao_criar.pdf")
	dryRes, err := CompressPDFWithOptions(imgPDF, dryOut, PDFCompressOptions{Compress: opts, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if dryRes.State != "compressed" || dryRes.CompressedBytes >= dryRes.OriginalBytes {
		t.Fatalf("dry-run inesperado: %+v", dryRes)
	}
	if _, err := os.Stat(dryOut); !os.IsNotExist(err) {
		t.Fatalf("dry-run não deveria criar arquivo")
	}

	origStat, _ := os.Stat(imgPDF)
	inPlaceRes, err := CompressPDFWithOptions(imgPDF, "", PDFCompressOptions{Compress: opts, InPlace: true})
	if err != nil {
		t.Fatalf("in-place: %v", err)
	}
	if inPlaceRes.State != "compressed" || inPlaceRes.Output != imgPDF {
		t.Fatalf("in-place inesperado: %+v", inPlaceRes)
	}
	newStat, _ := os.Stat(imgPDF)
	if newStat.Size() >= origStat.Size() {
		t.Fatalf("in-place deveria reduzir o PDF: %d -> %d", origStat.Size(), newStat.Size())
	}

	// 3. PDF inválido retorna erro
	badPDF := filepath.Join(dir, "corrompido.pdf")
	_ = os.WriteFile(badPDF, []byte("not a pdf"), 0644)
	if _, err := CompressPDF(badPDF, filepath.Join(dir, "bad_out.pdf"), opts); err == nil {
		t.Fatalf("esperado erro para PDF corrompido")
	}
}
