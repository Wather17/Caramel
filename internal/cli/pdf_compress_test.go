package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"caramel/internal/output"
	"github.com/phpdave11/gofpdf"
	"github.com/spf13/pflag"
)

func makeCLITestHeavyJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / max(w, 1)),
				G: uint8((y * 255) / max(h, 1)),
				B: uint8(((x + y) * 127) / max(w+h, 1)),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 100}); err != nil {
		t.Fatalf("falha ao gerar JPEG: %v", err)
	}
	return buf.Bytes()
}

func makeCLITestPDF(t *testing.T, path string) {
	t.Helper()
	doc := gofpdf.New("P", "mm", "A4", "")
	doc.AddPage()
	doc.SetFont("Arial", "", 12)
	doc.Cell(40, 10, "Apostila CLI")
	doc.RegisterImageOptionsReader("foto", gofpdf.ImageOptions{ImageType: "JPG"}, bytes.NewReader(makeCLITestHeavyJPEG(t, 600, 450)))
	doc.ImageOptions("foto", 10, 30, 100, 75, false, gofpdf.ImageOptions{ImageType: "JPG"}, 0, "")
	if err := doc.OutputFileAndClose(path); err != nil {
		t.Fatalf("criar pdf de teste: %v", err)
	}
}

func resetPDFCompressCommandState(t *testing.T) {
	t.Helper()
	resetCompressCommandState(t)
	reset := func() {
		pcFlags = compressFlags{preset: "balanced", minSize: "0"}
		pdfCompressCmd.Flags().VisitAll(func(f *pflag.Flag) {
			f.Changed = false
		})
	}
	reset()
	t.Cleanup(reset)
}

func TestPDFCompressCommandBasicAndJSON(t *testing.T) {
	isolateLocalOutputConfig(t)
	resetPDFCompressCommandState(t)

	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "apostila.pdf")
	makeCLITestPDF(t, pdfPath)

	var out bytes.Buffer
	RootCmd.SetOut(&out)
	RootCmd.SetErr(&out)
	RootCmd.SetArgs([]string{"pdf", "compress", pdfPath, "--json"})

	if err := RootCmd.Execute(); err != nil {
		t.Fatalf("pdf compress falhou: %v\nsaída: %s", err, out.String())
	}

	var res output.Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("JSON inválido: %v\n%s", err, out.String())
	}
	if res.Count != 1 {
		t.Fatalf("esperado Count=1, obtido %d", res.Count)
	}
	expectedOut := filepath.Join(dir, "apostila_compressed.pdf")
	if res.PrimaryOutput != expectedOut {
		t.Fatalf("esperado PrimaryOutput=%q, obtido %q", expectedOut, res.PrimaryOutput)
	}
	if _, err := os.Stat(expectedOut); err != nil {
		t.Fatalf("arquivo de saída não criado: %v", err)
	}
}

func TestPDFCompressLibraryCategory(t *testing.T) {
	isolateLocalOutputConfig(t)
	resetPDFCompressCommandState(t)

	library := t.TempDir()
	t.Setenv("CARAMEL_LIBRARY_DIR", library)

	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "caderno.pdf")
	makeCLITestPDF(t, pdfPath)

	var out bytes.Buffer
	RootCmd.SetOut(&out)
	RootCmd.SetErr(&out)
	RootCmd.SetArgs([]string{"pdf", "compress", pdfPath, "--json"})

	if err := RootCmd.Execute(); err != nil {
		t.Fatalf("pdf compress com biblioteca falhou: %v", err)
	}

	var res output.Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if !strings.Contains(res.PrimaryOutput, string(filepath.Separator)+"pdf"+string(filepath.Separator)) {
		t.Fatalf("esperado categoria 'pdf' no caminho publicado, obtido %q", res.PrimaryOutput)
	}
}

func TestImageCompressMixedBatchWithPDFAndDOCX(t *testing.T) {
	isolateLocalOutputConfig(t)
	resetPDFCompressCommandState(t)

	dir := t.TempDir()
	subDir := filepath.Join(dir, "sub")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "foto.png"), makeCLITestPNG(t, 320, 240), 0644); err != nil {
		t.Fatal(err)
	}
	makeCLITestDOCX(t, filepath.Join(subDir, "atividade.docx"))
	makeCLITestPDF(t, filepath.Join(subDir, "apostila.pdf"))

	outDir := filepath.Join(t.TempDir(), "saida")
	var out bytes.Buffer
	RootCmd.SetOut(&out)
	RootCmd.SetErr(&out)
	RootCmd.SetArgs([]string{"image", "compress", dir, "--recursive", "--output", outDir, "--json"})

	if err := RootCmd.Execute(); err != nil {
		t.Fatalf("image compress misto falhou: %v\nsaída: %s", err, out.String())
	}

	var res output.Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if res.Count != 3 {
		t.Fatalf("esperado Count=3 (1 imagem + 1 docx + 1 pdf), obtido %d", res.Count)
	}
	for _, expected := range []string{
		filepath.Join(outDir, "foto.jpg"),
		filepath.Join(outDir, "sub", "atividade.docx"),
		filepath.Join(outDir, "sub", "apostila.pdf"),
	} {
		if _, err := os.Stat(expected); err != nil {
			t.Fatalf("saída esperada em %s: %v", expected, err)
		}
	}
}

func TestPDFCompressRejectsNonPDF(t *testing.T) {
	isolateLocalOutputConfig(t)
	resetPDFCompressCommandState(t)

	imgPath := filepath.Join(t.TempDir(), "foto.png")
	if err := os.WriteFile(imgPath, makeCLITestPNG(t, 100, 100), 0644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	RootCmd.SetOut(&out)
	RootCmd.SetErr(&out)
	RootCmd.SetArgs([]string{"pdf", "compress", imgPath})

	if err := RootCmd.Execute(); err == nil {
		t.Fatalf("esperado erro ao passar .png para caramel pdf compress")
	}
}
