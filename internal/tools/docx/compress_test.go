package docx

import (
	"archive/zip"
	"bytes"
	"image"
	"image/color"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"caramel/internal/tools/compress"
)

func makeTestPNG(t *testing.T, w, h int, transparent bool) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			a := uint8(255)
			if transparent && x < w/4 && y < h/4 {
				a = 128
			}
			// Padrão não-uniforme para evitar PNG trivial menor que JPEG
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*7 + y*3) % 256),
				G: uint8((x*11 + y*5) % 256),
				B: uint8((x*13 + y*17) % 256),
				A: a,
			})
		}
	}
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.NoCompression}
	if err := enc.Encode(&buf, img); err != nil {
		t.Fatalf("falha ao gerar PNG de teste: %v", err)
	}
	return buf.Bytes()
}

func writeTestDOCX(t *testing.T, path string, entries map[string][]byte) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("criar docx de teste: %v", err)
	}
	defer f.Close()
	w := zip.NewWriter(f)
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
		t.Fatalf("fechar zip de teste: %v", err)
	}
}

func readZIPMap(t *testing.T, path string) map[string][]byte {
	t.Helper()
	r, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("abrir zip %s: %v", path, err)
	}
	defer r.Close()
	out := make(map[string][]byte, len(r.File))
	for _, f := range r.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatalf("abrir entrada %s: %v", f.Name, err)
		}
		b, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			t.Fatalf("ler entrada %s: %v", f.Name, err)
		}
		out[f.Name] = b
	}
	return out
}

func TestCompressDOCXOpaquePNGConvertsToJPEGAndUpdatesOOXML(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prova.docx")
	outPath := filepath.Join(dir, "prova_out.docx")

	pngBytes := makeTestPNG(t, 400, 300, false)
	docXML := `<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Questão 1</w:t></w:r></w:p></w:body></w:document>`
	docRels := `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/hyperlink" Target="https://example.com/media/image1.png" TargetMode="External"/></Relationships>`
	headerRels := `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="/word/media/image1.png"/></Relationships>`
	contentTypes := `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Default Extension="png" ContentType="image/png"/><Override PartName="/word/media/image1.png" ContentType="image/png"/></Types>`

	writeTestDOCX(t, inPath, map[string][]byte{
		"[Content_Types].xml":          []byte(contentTypes),
		"word/document.xml":            []byte(docXML),
		"word/_rels/document.xml.rels": []byte(docRels),
		"word/_rels/header1.xml.rels":  []byte(headerRels),
		"word/media/image1.png":        pngBytes,
		"word/media/vector.emf":        []byte("fake-emf-content"),
	})

	opts, err := compress.ResolveOptions(compress.Options{Preset: compress.PresetBalanced})
	if err != nil {
		t.Fatalf("ResolveOptions: %v", err)
	}

	res, err := CompressDOCX(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("CompressDOCX: %v", err)
	}
	if res.State != "compressed" {
		t.Fatalf("esperado state=compressed, obtido %q (%s)", res.State, res.Reason)
	}
	if res.Images.Compressed != 1 || res.Images.Skipped != 1 || res.Images.Total != 2 {
		t.Fatalf("estatísticas inesperadas: %+v", res.Images)
	}
	if res.CompressedBytes >= res.OriginalBytes {
		t.Fatalf("esperado redução de tamanho: %d -> %d", res.OriginalBytes, res.CompressedBytes)
	}

	entries := readZIPMap(t, outPath)
	if _, ok := entries["word/media/image1.jpg"]; !ok {
		t.Fatalf("esperado word/media/image1.jpg no pacote de saída")
	}
	if _, ok := entries["word/media/image1.png"]; ok {
		t.Fatalf("word/media/image1.png não deveria permanecer após conversão")
	}
	if string(entries["word/media/vector.emf"]) != "fake-emf-content" {
		t.Fatalf("vector.emf deveria ser preservado intacto")
	}
	if string(entries["word/document.xml"]) != docXML {
		t.Fatalf("word/document.xml deveria permanecer intacto")
	}

	gotDocRels := string(entries["word/_rels/document.xml.rels"])
	if !strings.Contains(gotDocRels, `Target="media/image1.jpg"`) {
		t.Fatalf("document.xml.rels não atualizou Target relativo: %s", gotDocRels)
	}
	if !strings.Contains(gotDocRels, `Target="https://example.com/media/image1.png"`) {
		t.Fatalf("link externo não deveria ser alterado: %s", gotDocRels)
	}

	gotHeaderRels := string(entries["word/_rels/header1.xml.rels"])
	if !strings.Contains(gotHeaderRels, `Target="/word/media/image1.jpg"`) {
		t.Fatalf("header1.xml.rels não atualizou Target absoluto: %s", gotHeaderRels)
	}

	gotCT := string(entries["[Content_Types].xml"])
	if !strings.Contains(gotCT, `Extension="jpg"`) || !strings.Contains(gotCT, `ContentType="image/jpeg"`) {
		t.Fatalf("[Content_Types].xml não adicionou Default jpg: %s", gotCT)
	}
	if !strings.Contains(gotCT, `PartName="/word/media/image1.jpg"`) {
		t.Fatalf("[Content_Types].xml não atualizou Override: %s", gotCT)
	}
}

func TestCompressDOCXTransparentPNGPreservesFormatAndRels(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "transparente.docx")
	outPath := filepath.Join(dir, "transparente_out.docx")

	pngBytes := makeTestPNG(t, 300, 200, true)
	docRels := `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/logo.png"/></Relationships>`
	contentTypes := `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="png" ContentType="image/png"/></Types>`

	writeTestDOCX(t, inPath, map[string][]byte{
		"[Content_Types].xml":          []byte(contentTypes),
		"word/_rels/document.xml.rels": []byte(docRels),
		"word/media/logo.png":          pngBytes,
	})

	opts, _ := compress.ResolveOptions(compress.Options{Preset: compress.PresetBalanced})
	res, err := CompressDOCX(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("CompressDOCX: %v", err)
	}
	if res.State != "compressed" {
		t.Fatalf("esperado compressed, obtido %s", res.State)
	}
	entries := readZIPMap(t, outPath)
	if _, ok := entries["word/media/logo.png"]; !ok {
		t.Fatalf("PNG transparente deveria permanecer .png")
	}
	if string(entries["word/_rels/document.xml.rels"]) != docRels {
		t.Fatalf("document.xml.rels não deveria mudar quando extensão não muda")
	}
}

func TestCompressDOCXNameCollisionAvoided(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "colisao.docx")
	outPath := filepath.Join(dir, "colisao_out.docx")

	pngBytes := makeTestPNG(t, 300, 200, false)
	docRels := `<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.jpg"/></Relationships>`
	contentTypes := `<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="png" ContentType="image/png"/><Default Extension="jpg" ContentType="image/jpeg"/></Types>`

	writeTestDOCX(t, inPath, map[string][]byte{
		"[Content_Types].xml":          []byte(contentTypes),
		"word/_rels/document.xml.rels": []byte(docRels),
		"word/media/image1.png":        pngBytes,
		"word/media/image1.jpg":        []byte("existing-jpeg-bytes"),
	})

	opts, _ := compress.ResolveOptions(compress.Options{Preset: compress.PresetBalanced})
	res, err := CompressDOCX(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("CompressDOCX: %v", err)
	}
	if res.State != "compressed" {
		t.Fatalf("esperado compressed, obtido %s", res.State)
	}
	entries := readZIPMap(t, outPath)
	if string(entries["word/media/image1.jpg"]) != "existing-jpeg-bytes" {
		t.Fatalf("image1.jpg existente não deveria ser sobrescrito")
	}
	if _, ok := entries["word/media/image1_compressed.jpg"]; !ok {
		t.Fatalf("esperado word/media/image1_compressed.jpg para evitar colisão")
	}
	gotRels := string(entries["word/_rels/document.xml.rels"])
	if !strings.Contains(gotRels, `Target="media/image1_compressed.jpg"`) || !strings.Contains(gotRels, `Target="media/image1.jpg"`) {
		t.Fatalf("rels inesperado após colisão: %s", gotRels)
	}
}

func TestCompressDOCXNoBloatDryRunInPlaceAndInvalid(t *testing.T) {
	dir := t.TempDir()

	// 1. Sem imagens -> skipped, sem arquivo gerado
	noImg := filepath.Join(dir, "sem_imagem.docx")
	noImgOut := filepath.Join(dir, "sem_imagem_out.docx")
	writeTestDOCX(t, noImg, map[string][]byte{
		"word/document.xml": []byte("<w:document/>"),
	})
	opts, _ := compress.ResolveOptions(compress.Options{Preset: compress.PresetBalanced})
	res, err := CompressDOCX(noImg, noImgOut, opts)
	if err != nil {
		t.Fatalf("CompressDOCX sem imagem: %v", err)
	}
	if res.State != "skipped" {
		t.Fatalf("esperado skipped sem imagens, obtido %s", res.State)
	}
	if _, err := os.Stat(noImgOut); !os.IsNotExist(err) {
		t.Fatalf("não deveria criar arquivo quando skipped")
	}

	// 2. Dry-run não escreve no disco
	withImg := filepath.Join(dir, "com_imagem.docx")
	writeTestDOCX(t, withImg, map[string][]byte{
		"[Content_Types].xml":          []byte(`<?xml version="1.0" encoding="UTF-8"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="png" ContentType="image/png"/></Types>`),
		"word/_rels/document.xml.rels": []byte(`<?xml version="1.0" encoding="UTF-8"?><Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/image" Target="media/image1.png"/></Relationships>`),
		"word/media/image1.png":        makeTestPNG(t, 300, 200, false),
	})
	dryRes, err := CompressDOCXWithOptions(withImg, filepath.Join(dir, "nao_criar.docx"), DOCXCompressOptions{Compress: opts, DryRun: true})
	if err != nil {
		t.Fatalf("dry-run: %v", err)
	}
	if dryRes.State != "compressed" || dryRes.CompressedBytes >= dryRes.OriginalBytes {
		t.Fatalf("dry-run inesperado: %+v", dryRes)
	}
	if _, err := os.Stat(filepath.Join(dir, "nao_criar.docx")); !os.IsNotExist(err) {
		t.Fatalf("dry-run não deveria gravar arquivo")
	}

	// 3. In-place substitui arquivo original
	origStat, _ := os.Stat(withImg)
	inPlaceRes, err := CompressDOCXWithOptions(withImg, "", DOCXCompressOptions{Compress: opts, InPlace: true})
	if err != nil {
		t.Fatalf("in-place: %v", err)
	}
	if inPlaceRes.State != "compressed" || inPlaceRes.Output != withImg {
		t.Fatalf("in-place inesperado: %+v", inPlaceRes)
	}
	newStat, _ := os.Stat(withImg)
	if newStat.Size() >= origStat.Size() {
		t.Fatalf("in-place deveria reduzir o arquivo: %d -> %d", origStat.Size(), newStat.Size())
	}

	// 4. Arquivo inválido retorna erro
	badPath := filepath.Join(dir, "corrompido.docx")
	_ = os.WriteFile(badPath, []byte("not a zip"), 0644)
	if _, err := CompressDOCX(badPath, filepath.Join(dir, "bad_out.docx"), opts); err == nil {
		t.Fatalf("esperado erro para .docx corrompido")
	}
}
