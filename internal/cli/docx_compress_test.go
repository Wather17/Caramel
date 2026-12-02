package cli

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"caramel/internal/output"
	"github.com/spf13/pflag"
)

func makeCLITestPNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*7 + y*3) % 256),
				G: uint8((x*11 + y*5) % 256),
				B: uint8((x*13 + y*17) % 256),
				A: 255,
			})
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&buf, img); err != nil {
		t.Fatalf("falha ao gerar PNG: %v", err)
	}
	return buf.Bytes()
}

func makeCLITestDOCX(t *testing.T, path string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("criar docx: %v", err)
	}
	defer f.Close()
	w := zip.NewWriter(f)
	entries := map[string][]byte{
		"[Content_Types].xml":          []byte(`<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="png" ContentType="image/png"/></Types>`),
		"word/_rels/document.xml.rels": []byte(`<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/></Relationships>`),
		"word/media/image1.png":        makeCLITestPNG(t, 320, 240),
	}
	for name, data := range entries {
		fw, err := w.Create(name)
		if err != nil {
			t.Fatalf("criar entrada %s: %v", name, err)
		}
		if _, err := fw.Write(data); err != nil {
			t.Fatalf("escrever entrada %s: %v", name, err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatalf("fechar zip: %v", err)
	}
}

func resetCompressCommandState(t *testing.T) {
	t.Helper()
	reset := func() {
		icFlags = compressFlags{preset: "balanced", minSize: "0"}
		dcFlags = compressFlags{preset: "balanced", minSize: "0"}
		for _, cmd := range []*pflag.FlagSet{imageCompressCmd.Flags(), docxCompressCmd.Flags(), RootCmd.PersistentFlags()} {
			cmd.VisitAll(func(f *pflag.Flag) {
				f.Changed = false
			})
		}
		_ = RootCmd.PersistentFlags().Set("json", "false")
	}
	reset()
	t.Cleanup(reset)
}

func TestDOCXCompressCommandBasicAndJSON(t *testing.T) {
	isolateLocalOutputConfig(t)
	resetCompressCommandState(t)

	dir := t.TempDir()
	docxPath := filepath.Join(dir, "prova.docx")
	makeCLITestDOCX(t, docxPath)

	var out bytes.Buffer
	RootCmd.SetOut(&out)
	RootCmd.SetErr(&out)
	RootCmd.SetArgs([]string{"docx", "compress", docxPath, "--json"})

	if err := RootCmd.Execute(); err != nil {
		t.Fatalf("docx compress falhou: %v\nsaída: %s", err, out.String())
	}

	var res output.Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("JSON inválido: %v\n%s", err, out.String())
	}
	if res.Count != 1 {
		t.Fatalf("esperado Count=1, obtido %d", res.Count)
	}
	expectedOut := filepath.Join(dir, "prova_compressed.docx")
	if res.PrimaryOutput != expectedOut {
		t.Fatalf("esperado PrimaryOutput=%q, obtido %q", expectedOut, res.PrimaryOutput)
	}
	if _, err := os.Stat(expectedOut); err != nil {
		t.Fatalf("arquivo de saída não criado: %v", err)
	}
}

func TestDOCXCompressLibraryCategory(t *testing.T) {
	isolateLocalOutputConfig(t)
	resetCompressCommandState(t)

	library := t.TempDir()
	t.Setenv("CARAMEL_LIBRARY_DIR", library)

	dir := t.TempDir()
	docxPath := filepath.Join(dir, "apostila.docx")
	makeCLITestDOCX(t, docxPath)

	var out bytes.Buffer
	RootCmd.SetOut(&out)
	RootCmd.SetErr(&out)
	RootCmd.SetArgs([]string{"docx", "compress", docxPath, "--json"})

	if err := RootCmd.Execute(); err != nil {
		t.Fatalf("docx compress com biblioteca falhou: %v", err)
	}

	var res output.Result
	if err := json.Unmarshal(out.Bytes(), &res); err != nil {
		t.Fatalf("JSON inválido: %v", err)
	}
	if !strings.Contains(res.PrimaryOutput, string(filepath.Separator)+"docx"+string(filepath.Separator)) {
		t.Fatalf("esperado categoria 'docx' no caminho publicado, obtido %q", res.PrimaryOutput)
	}
}

func TestImageCompressMixedBatchWithDOCX(t *testing.T) {
	isolateLocalOutputConfig(t)
	resetCompressCommandState(t)

	dir := t.TempDir()
	subDir := filepath.Join(dir, "sub")
	if err := os.MkdirAll(subDir, 0755); err != nil {
		t.Fatal(err)
	}

	imgPath := filepath.Join(dir, "foto.png")
	if err := os.WriteFile(imgPath, makeCLITestPNG(t, 320, 240), 0644); err != nil {
		t.Fatal(err)
	}
	docxPath := filepath.Join(subDir, "atividade.docx")
	makeCLITestDOCX(t, docxPath)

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
	if res.Count != 2 {
		t.Fatalf("esperado Count=2 (1 imagem + 1 docx), obtido %d", res.Count)
	}
	if _, err := os.Stat(filepath.Join(outDir, "foto.jpg")); err != nil {
		t.Fatalf("imagem comprimida esperada em %s: %v", filepath.Join(outDir, "foto.jpg"), err)
	}
	if _, err := os.Stat(filepath.Join(outDir, "sub", "atividade.docx")); err != nil {
		t.Fatalf("docx comprimido esperado em %s: %v", filepath.Join(outDir, "sub", "atividade.docx"), err)
	}
}

func TestDOCXCompressRejectsNonDOCX(t *testing.T) {
	isolateLocalOutputConfig(t)
	resetCompressCommandState(t)

	imgPath := filepath.Join(t.TempDir(), "foto.png")
	if err := os.WriteFile(imgPath, makeCLITestPNG(t, 100, 100), 0644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	RootCmd.SetOut(&out)
	RootCmd.SetErr(&out)
	RootCmd.SetArgs([]string{"docx", "compress", imgPath})

	if err := RootCmd.Execute(); err == nil {
		t.Fatalf("esperado erro ao passar .png para caramel docx compress")
	}
}
