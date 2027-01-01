package pdf

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"caramel/internal/tools/compress"
	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

// PDFImageStats contabiliza as imagens XObject processadas dentro de um PDF.
type PDFImageStats struct {
	Total      int `json:"total"`
	Compressed int `json:"compressed"`
	Skipped    int `json:"skipped"`
	Failed     int `json:"failed"`
}

// PDFCompressOptions configura a compressão de imagens embutidas em um PDF.
type PDFCompressOptions struct {
	Compress compress.ResolvedOptions
	MinSize  int64
	InPlace  bool
	DryRun   bool
}

// PDFCompressResult descreve o resultado da compressão de um arquivo PDF.
type PDFCompressResult struct {
	Input           string        `json:"input"`
	Output          string        `json:"output,omitempty"`
	OriginalBytes   int64         `json:"original_bytes"`
	CompressedBytes int64         `json:"compressed_bytes"`
	Pages           int           `json:"pages"`
	State           string        `json:"state"`
	Reason          string        `json:"reason,omitempty"`
	Images          PDFImageStats `json:"images"`
	Warnings        []string      `json:"warnings,omitempty"`
}

// IsSupportedPDFFile informa se o caminho possui extensão .pdf.
func IsSupportedPDFFile(filePath string) bool {
	return strings.EqualFold(filepath.Ext(filePath), ".pdf")
}

// CompressPDF comprime imagens XObject embutidas em um PDF preservando texto vetorial e páginas.
func CompressPDF(inputPath, outputPath string, opts compress.ResolvedOptions) (*PDFCompressResult, error) {
	return CompressPDFWithOptions(inputPath, outputPath, PDFCompressOptions{Compress: opts})
}

// CompressPDFWithOptions executa a compressão de um PDF com opções de min-size, in-place e dry-run.
func CompressPDFWithOptions(inputPath, outputPath string, opts PDFCompressOptions) (*PDFCompressResult, error) {
	info, err := os.Stat(inputPath)
	if err != nil {
		return nil, err
	}
	if info.IsDir() {
		return nil, fmt.Errorf("caminho de entrada é um diretório: %s", inputPath)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("caminho de entrada não é um arquivo regular: %s", inputPath)
	}

	f, err := os.Open(inputPath)
	if err != nil {
		return nil, fmt.Errorf("não foi possível abrir o PDF '%s': %w", inputPath, err)
	}
	defer f.Close()

	conf := model.NewDefaultConfiguration()
	conf.Cmd = model.OPTIMIZE
	conf.UnsupportedResourcePolicy = model.UnsupportedResourceSkip

	ctx, err := api.ReadValidateAndOptimize(f, conf)
	if err != nil {
		return nil, fmt.Errorf("não foi possível ler '%s'; verifique se é um PDF válido e se não está protegido por senha: %w", inputPath, err)
	}

	result := &PDFCompressResult{
		Input:           inputPath,
		OriginalBytes:   info.Size(),
		CompressedBytes: info.Size(),
		Pages:           ctx.PageCount,
	}

	allPages := make(types.IntSet, ctx.PageCount)
	for p := 1; p <= ctx.PageCount; p++ {
		allPages[p] = true
	}

	pageImages, _, err := pdfcpu.Images(ctx, allPages)
	if err != nil {
		return nil, fmt.Errorf("falha ao enumerar imagens em '%s': %w", inputPath, err)
	}

	unique := make(map[int]model.Image)
	for _, m := range pageImages {
		for objNr, imgMeta := range m {
			if _, exists := unique[objNr]; !exists {
				unique[objNr] = imgMeta
			}
		}
	}

	if len(unique) == 0 {
		result.State = "skipped"
		result.Reason = "nenhuma imagem encontrada no PDF"
		return result, nil
	}

	objNrs := make([]int, 0, len(unique))
	for objNr := range unique {
		objNrs = append(objNrs, objNr)
	}
	sort.Ints(objNrs)

	for _, objNr := range objNrs {
		imgMeta := unique[objNr]
		result.Images.Total++

		if imgMeta.IsImgMask || imgMeta.HasImgMask || imgMeta.Thumb {
			result.Images.Skipped++
			continue
		}
		if opts.MinSize > 0 && imgMeta.Size < opts.MinSize {
			result.Images.Skipped++
			continue
		}

		entry, found := ctx.FindTableEntry(objNr, 0)
		if !found || entry == nil {
			result.Images.Skipped++
			continue
		}
		origSD, ok := entry.Object.(types.StreamDict)
		if !ok || !origSD.Image() {
			result.Images.Skipped++
			continue
		}

		extracted, err := pdfcpu.ExtractImage(ctx, &origSD, false, imgMeta.Name, objNr, false)
		if err != nil || extracted == nil || extracted.Reader == nil {
			result.Images.Skipped++
			if err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("obj %d: recurso ignorado (%v)", objNr, err))
			}
			continue
		}

		if imgMeta.HasSMask && !strings.EqualFold(extracted.FileType, "png") {
			result.Images.Skipped++
			result.Warnings = append(result.Warnings, fmt.Sprintf("obj %d: transparência SMask preservada sem recompressão", objNr))
			continue
		}

		rawBytes, err := io.ReadAll(extracted.Reader)
		if err != nil {
			result.Images.Skipped++
			result.Warnings = append(result.Warnings, fmt.Sprintf("obj %d: falha ao ler imagem extraída (%v)", objNr, err))
			continue
		}

		// Compara o tamanho contra o stream original do PDF (origSD) em vez dos
		// bytes intermediários extraídos por pdfcpu.ExtractImage, que podem ser
		// reencodados em PNG menor que o stream Flate/sem compressão real no PDF.
		imgOpts := opts.Compress
		imgOpts.SkipSizeCheck = true
		compRes, err := compress.CompressImageBytes(rawBytes, imgOpts)
		if err != nil {
			result.Images.Skipped++
			result.Warnings = append(result.Warnings, fmt.Sprintf("obj %d: formato não recomprimível (%v)", objNr, err))
			continue
		}
		if compRes.Skipped {
			result.Images.Skipped++
			continue
		}

		newSD, _, _, err := model.CreateImageStreamDict(ctx.XRefTable, bytes.NewReader(compRes.Data))
		if err != nil || newSD == nil {
			result.Images.Skipped++
			if err != nil {
				result.Warnings = append(result.Warnings, fmt.Sprintf("obj %d: falha ao criar stream de imagem (%v)", objNr, err))
			}
			continue
		}

		origSize := streamWithSMaskSize(ctx, &origSD)
		newSize := streamWithSMaskSize(ctx, newSD)
		if (origSize > 0 && newSize >= origSize) || (origSize == 0 && len(compRes.Data) >= len(rawBytes)) {
			result.Images.Skipped++
			continue
		}

		entry.Object = *newSD
		result.Images.Compressed++
	}

	if result.Images.Compressed == 0 {
		result.State = "skipped"
		result.Reason = "nenhuma imagem elegível comprimida"
		return result, nil
	}

	if err := api.OptimizeContext(ctx); err != nil {
		return nil, fmt.Errorf("falha ao otimizar contexto do PDF: %w", err)
	}

	tmpFile, err := os.CreateTemp("", "caramel-pdf-compress-*.pdf")
	if err != nil {
		return nil, fmt.Errorf("falha ao criar arquivo temporário de PDF: %w", err)
	}
	tmpPath := tmpFile.Name()
	_ = tmpFile.Close()
	defer os.Remove(tmpPath)

	if err := api.WriteContextFile(ctx, tmpPath); err != nil {
		return nil, fmt.Errorf("falha ao gravar PDF otimizado: %w", err)
	}

	validateConf := model.NewDefaultConfiguration()
	if err := api.ValidateFile(tmpPath, validateConf); err != nil {
		return nil, fmt.Errorf("PDF gerado falhou na validação estrutural: %w", err)
	}

	tmpInfo, err := os.Stat(tmpPath)
	if err != nil {
		return nil, err
	}
	newSize := tmpInfo.Size()
	if newSize >= result.OriginalBytes {
		result.State = "skipped"
		result.Reason = "resultado não reduziu o tamanho do arquivo"
		return result, nil
	}

	result.State = "compressed"
	result.CompressedBytes = newSize

	if opts.DryRun {
		return result, nil
	}

	data, err := os.ReadFile(tmpPath)
	if err != nil {
		return nil, err
	}

	if opts.InPlace {
		if err := compress.ReplaceFileAtomic(inputPath, data, info.Mode().Perm()); err != nil {
			return nil, err
		}
		result.Output = inputPath
		return result, nil
	}

	target := outputPath
	if target == "" {
		target = defaultPDFOutputPath(inputPath)
	}
	if err := compress.WriteFileAtomic(target, data); err != nil {
		return nil, err
	}
	result.Output = target
	return result, nil
}

func defaultPDFOutputPath(inputPath string) string {
	dir := filepath.Dir(inputPath)
	base := filepath.Base(inputPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	return filepath.Join(dir, stem+"_compressed.pdf")
}

func streamWithSMaskSize(ctx *model.Context, sd *types.StreamDict) int64 {
	if sd == nil {
		return 0
	}
	total := streamEncodedSize(sd)
	if ref := sd.IndirectRefEntry("SMask"); ref != nil {
		if entry, ok := ctx.FindTableEntry(ref.ObjectNumber.Value(), ref.GenerationNumber.Value()); ok && entry != nil {
			if smaskSD, ok := entry.Object.(types.StreamDict); ok {
				total += streamEncodedSize(&smaskSD)
			}
		}
	}
	return total
}

func streamEncodedSize(sd *types.StreamDict) int64 {
	if len(sd.Raw) > 0 {
		return int64(len(sd.Raw))
	}
	if sd.StreamLength != nil && *sd.StreamLength > 0 {
		return *sd.StreamLength
	}
	return 0
}
