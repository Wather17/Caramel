package docx

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"caramel/internal/tools/compress"
)

const maxDOCXEntryBytes = 128 * 1024 * 1024

// DOCXImageStats contabiliza as imagens processadas dentro de um arquivo .docx.
type DOCXImageStats struct {
	Total      int `json:"total"`
	Compressed int `json:"compressed"`
	Skipped    int `json:"skipped"`
	Failed     int `json:"failed"`
}

// DOCXCompressOptions configura a compressão de imagens embutidas em um .docx.
type DOCXCompressOptions struct {
	Compress compress.ResolvedOptions
	MinSize  int64
	InPlace  bool
	DryRun   bool
}

// DOCXCompressResult descreve o resultado da compressão de um arquivo .docx.
type DOCXCompressResult struct {
	Input           string         `json:"input"`
	Output          string         `json:"output,omitempty"`
	OriginalBytes   int64          `json:"original_bytes"`
	CompressedBytes int64          `json:"compressed_bytes"`
	State           string         `json:"state"`
	Reason          string         `json:"reason,omitempty"`
	Images          DOCXImageStats `json:"images"`
	Warnings        []string       `json:"warnings,omitempty"`
}

// IsSupportedDOCXFile informa se o caminho possui extensão .docx.
func IsSupportedDOCXFile(filePath string) bool {
	return strings.EqualFold(filepath.Ext(filePath), ".docx")
}

// CompressDOCX comprime imagens raster embutidas em word/media/ preservando o pacote OOXML.
func CompressDOCX(inputPath, outputPath string, opts compress.ResolvedOptions) (*DOCXCompressResult, error) {
	return CompressDOCXWithOptions(inputPath, outputPath, DOCXCompressOptions{Compress: opts})
}

// CompressDOCXWithOptions executa a compressão de um .docx com opções de min-size, in-place e dry-run.
func CompressDOCXWithOptions(inputPath, outputPath string, opts DOCXCompressOptions) (*DOCXCompressResult, error) {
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

	r, err := zip.OpenReader(inputPath)
	if err != nil {
		return nil, fmt.Errorf("falha ao abrir arquivo .docx: %w", err)
	}
	defer r.Close()

	result := &DOCXCompressResult{
		Input:           inputPath,
		OriginalBytes:   info.Size(),
		CompressedBytes: info.Size(),
	}

	usedNames := make(map[string]bool, len(r.File))
	for _, f := range r.File {
		usedNames[f.Name] = true
	}

	replacements := make(map[string][]byte)
	renames := make(map[string]string)

	for _, f := range r.File {
		if !strings.HasPrefix(f.Name, "word/media/") || f.FileInfo().IsDir() {
			continue
		}
		result.Images.Total++

		if !compress.IsSupportedImageFile(f.Name) {
			result.Images.Skipped++
			continue
		}

		origBytes, err := readZipEntryLimited(f, maxDOCXEntryBytes)
		if err != nil {
			result.Images.Failed++
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s: %v", f.Name, err))
			continue
		}

		if opts.MinSize > 0 && int64(len(origBytes)) < opts.MinSize {
			result.Images.Skipped++
			continue
		}

		imgRes, err := compress.CompressImageBytes(origBytes, opts.Compress)
		if err != nil {
			result.Images.Failed++
			result.Warnings = append(result.Warnings, fmt.Sprintf("%s: %v", f.Name, err))
			continue
		}
		if imgRes.Skipped {
			result.Images.Skipped++
			continue
		}

		result.Images.Compressed++
		replacements[f.Name] = imgRes.Data

		if !strings.EqualFold(path.Ext(f.Name), imgRes.Extension) {
			renames[f.Name] = allocateMediaName(f.Name, imgRes.Extension, usedNames)
		}
	}

	if result.Images.Compressed == 0 {
		result.State = "skipped"
		result.Reason = "nenhuma imagem elegível comprimida"
		return result, nil
	}

	if len(renames) > 0 {
		if err := updateOOXMLMetadata(r.File, renames, replacements); err != nil {
			return nil, err
		}
	}

	var buf bytes.Buffer
	w := zip.NewWriter(&buf)
	for _, f := range r.File {
		outName := f.Name
		if renamed, ok := renames[f.Name]; ok {
			outName = renamed
		}
		method := f.Method
		if _, replaced := replacements[f.Name]; replaced && strings.HasPrefix(outName, "word/media/") {
			ext := strings.ToLower(path.Ext(outName))
			if ext == ".jpg" || ext == ".jpeg" {
				method = zip.Store
			}
		}

		fw, err := w.CreateHeader(&zip.FileHeader{
			Name:   outName,
			Method: method,
			Flags:  f.Flags,
		})
		if err != nil {
			_ = w.Close()
			return nil, fmt.Errorf("erro ao criar entrada '%s' no .docx: %w", outName, err)
		}

		if newBytes, ok := replacements[f.Name]; ok {
			if _, err := fw.Write(newBytes); err != nil {
				_ = w.Close()
				return nil, fmt.Errorf("erro ao escrever '%s' no .docx: %w", outName, err)
			}
			continue
		}

		data, err := readZipEntryLimited(f, maxDOCXEntryBytes)
		if err != nil {
			_ = w.Close()
			return nil, fmt.Errorf("erro ao ler entrada '%s': %w", f.Name, err)
		}
		if _, err := fw.Write(data); err != nil {
			_ = w.Close()
			return nil, fmt.Errorf("erro ao copiar '%s' no .docx: %w", outName, err)
		}
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("erro ao finalizar pacote .docx: %w", err)
	}

	newSize := int64(buf.Len())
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

	if opts.InPlace {
		if err := compress.ReplaceFileAtomic(inputPath, buf.Bytes(), info.Mode().Perm()); err != nil {
			return nil, err
		}
		result.Output = inputPath
		return result, nil
	}

	target := outputPath
	if target == "" {
		target = defaultDOCXOutputPath(inputPath)
	}
	if err := compress.WriteFileAtomic(target, buf.Bytes()); err != nil {
		return nil, err
	}
	result.Output = target
	return result, nil
}

func defaultDOCXOutputPath(inputPath string) string {
	dir := filepath.Dir(inputPath)
	base := filepath.Base(inputPath)
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	return filepath.Join(dir, stem+"_compressed.docx")
}

func readZipEntryLimited(f *zip.File, maxBytes int64) ([]byte, error) {
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()

	data, err := io.ReadAll(io.LimitReader(rc, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("entrada '%s' excede o limite de segurança (%d bytes)", f.Name, maxBytes)
	}
	return data, nil
}

func allocateMediaName(oldPath, newExt string, used map[string]bool) string {
	stem := strings.TrimSuffix(oldPath, path.Ext(oldPath))
	candidate := stem + newExt
	if !used[candidate] {
		used[candidate] = true
		return candidate
	}
	candidate = stem + "_compressed" + newExt
	if !used[candidate] {
		used[candidate] = true
		return candidate
	}
	for i := 2; ; i++ {
		candidate = fmt.Sprintf("%s_compressed_%d%s", stem, i, newExt)
		if !used[candidate] {
			used[candidate] = true
			return candidate
		}
	}
}

func updateOOXMLMetadata(files []*zip.File, renames map[string]string, replacements map[string][]byte) error {
	for _, f := range files {
		if strings.HasSuffix(strings.ToLower(f.Name), ".rels") {
			raw, err := readZipEntryLimited(f, maxDOCXEntryBytes)
			if err != nil {
				return fmt.Errorf("erro ao ler relacionamentos '%s': %w", f.Name, err)
			}
			var rels []opcRelationship
			if err := unmarshalOPCRelationships(raw, &rels); err != nil {
				return fmt.Errorf("erro ao interpretar relacionamentos '%s': %w", f.Name, err)
			}
			ownerPart := relsOwnerPart(f.Name)
			changed := false
			for i := range rels {
				if strings.EqualFold(rels[i].TargetMode, "External") {
					continue
				}
				targetPart, suffix, err := resolveOPCTarget(ownerPart, rels[i].Target)
				if err != nil {
					continue
				}
				newPart, ok := renames[targetPart]
				if !ok {
					continue
				}
				if strings.HasPrefix(rels[i].Target, "/") {
					rels[i].Target = "/" + newPart + suffix
				} else {
					rels[i].Target = relativeOPCTarget(ownerPart, newPart) + suffix
				}
				changed = true
			}
			if changed {
				encoded, err := marshalOPCRelationships(rels)
				if err != nil {
					return fmt.Errorf("erro ao serializar relacionamentos '%s': %w", f.Name, err)
				}
				replacements[f.Name] = append([]byte(xml.Header), encoded...)
			}
			continue
		}

		if f.Name == mergeContentTypesPath {
			raw, err := readZipEntryLimited(f, maxDOCXEntryBytes)
			if err != nil {
				return fmt.Errorf("erro ao ler '%s': %w", f.Name, err)
			}
			var ct mergeContentTypes
			if err := unmarshalMergeContentTypes(raw, &ct); err != nil {
				return fmt.Errorf("erro ao interpretar '%s': %w", f.Name, err)
			}
			if updateContentTypes(&ct, renames) {
				encoded, err := xml.Marshal(ct)
				if err != nil {
					return fmt.Errorf("erro ao serializar '%s': %w", f.Name, err)
				}
				replacements[f.Name] = append([]byte(xml.Header), encoded...)
			}
		}
	}
	return nil
}

func relsOwnerPart(relsPath string) string {
	clean := path.Clean(relsPath)
	if clean == "_rels/.rels" {
		return ""
	}
	dir := path.Dir(clean)
	base := strings.TrimSuffix(path.Base(clean), ".rels")
	if path.Base(dir) == "_rels" {
		parent := path.Dir(dir)
		if parent == "." {
			return base
		}
		return path.Join(parent, base)
	}
	return ""
}

func updateContentTypes(ct *mergeContentTypes, renames map[string]string) bool {
	changed := false
	for oldPath, newPath := range renames {
		newExt := strings.TrimPrefix(strings.ToLower(path.Ext(newPath)), ".")
		mime := mediaContentType(newExt)
		if mime == "" {
			continue
		}
		if !hasContentTypeDefault(ct.Defaults, newExt) {
			ct.Defaults = append(ct.Defaults, mergeContentTypeDefault{
				Extension:   newExt,
				ContentType: mime,
			})
			changed = true
		}
		oldPartName := "/" + strings.TrimPrefix(oldPath, "/")
		newPartName := "/" + strings.TrimPrefix(newPath, "/")
		for i := range ct.Overrides {
			if ct.Overrides[i].PartName == oldPartName {
				ct.Overrides[i].PartName = newPartName
				ct.Overrides[i].ContentType = mime
				changed = true
			}
		}
	}
	return changed
}

func hasContentTypeDefault(defaults []mergeContentTypeDefault, ext string) bool {
	for _, d := range defaults {
		if strings.EqualFold(d.Extension, ext) {
			return true
		}
	}
	return false
}

func mediaContentType(ext string) string {
	switch strings.ToLower(ext) {
	case "jpg", "jpeg":
		return "image/jpeg"
	case "png":
		return "image/png"
	default:
		return ""
	}
}
