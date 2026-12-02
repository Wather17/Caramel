package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"caramel/internal/output"
	"caramel/internal/tools/compress"
	"caramel/internal/tools/docx"
	"caramel/internal/tools/pdf"
	"github.com/spf13/cobra"
)

type compressFlags struct {
	preset    string
	quality   int
	maxDim    int
	keep      bool
	minSize   string
	recursive bool
	output    string
	inPlace   bool
	dryRun    bool
}

type compressInputMode int

const (
	compressModeAll compressInputMode = iota
	compressModeDOCX
	compressModePDF
)

var icFlags compressFlags

var imageCompressCmd = &cobra.Command{
	Use:     "compress <arquivo|pasta> [outros...]",
	Aliases: []string{"comprimir", "opt"},
	Short:   "Comprime imagens e arquivos .docx/.pdf em lote",
	Long: `Comprime imagens individuais ou em lote, além de imagens embutidas em arquivos .docx e .pdf.

📚 QUANDO USAR:
Use para reduzir o tamanho de imagens, provas em .docx ou apostilas em .pdf antes de compartilhar ou arquivar.`,
	Example: `caramel image compress foto.png
caramel image compress prova.docx
caramel image compress apostila.pdf
caramel image compress ./materiais --recursive --preset balanced`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runBatchCompress(cmd, args, &icFlags, compressModeAll)
	},
}

func bindCompressFlags(cmd *cobra.Command, f *compressFlags) {
	cmd.Flags().StringVar(&f.preset, "preset", "balanced", "Preset light, balanced ou high")
	cmd.Flags().IntVarP(&f.quality, "quality", "q", 0, "Qualidade JPEG")
	cmd.Flags().IntVar(&f.maxDim, "max-dim", 0, "Dimensão máxima; 0 usa o preset")
	cmd.Flags().BoolVar(&f.keep, "keep-format", false, "Preserva o formato original quando possível")
	cmd.Flags().StringVarP(&f.minSize, "min-size", "s", "0", "Tamanho mínimo")
	cmd.Flags().BoolVarP(&f.recursive, "recursive", "r", false, "Inclui subpastas")
	cmd.Flags().StringVarP(&f.output, "output", "o", "", "Destino")
	cmd.Flags().BoolVar(&f.inPlace, "in-place", false, "Substitui originais")
	cmd.Flags().BoolVar(&f.dryRun, "dry-run", false, "Simula sem gravar")
}

func isCompressInputSupported(path string, mode compressInputMode) bool {
	switch mode {
	case compressModeDOCX:
		return docx.IsSupportedDOCXFile(path)
	case compressModePDF:
		return pdf.IsSupportedPDFFile(path)
	default:
		return compress.IsSupportedImageFile(path) || docx.IsSupportedDOCXFile(path) || pdf.IsSupportedPDFFile(path)
	}
}

func collectCompressInputs(args []string, recursive bool, mode compressInputMode) ([]string, string, error) {
	var paths []string
	var sourceRoot string
	for _, arg := range args {
		info, err := os.Stat(arg)
		if err != nil {
			return nil, "", err
		}
		if !info.IsDir() {
			if !isCompressInputSupported(arg, mode) {
				return nil, "", fmt.Errorf("formato não suportado: %s", arg)
			}
			paths = append(paths, arg)
			continue
		}
		if len(args) == 1 {
			sourceRoot = arg
		}
		if recursive {
			err = filepath.WalkDir(arg, func(p string, d os.DirEntry, walkErr error) error {
				if walkErr != nil {
					return walkErr
				}
				if !d.IsDir() && isCompressInputSupported(p, mode) {
					paths = append(paths, p)
				}
				return nil
			})
		} else {
			var entries []os.DirEntry
			entries, err = os.ReadDir(arg)
			if err == nil {
				for _, d := range entries {
					p := filepath.Join(arg, d.Name())
					if !d.IsDir() && isCompressInputSupported(p, mode) {
						paths = append(paths, p)
					}
				}
			}
		}
		if err != nil {
			return nil, "", err
		}
	}
	pdf.SortNatural(paths)
	return paths, sourceRoot, nil
}

func compressCategory(paths []string, mode compressInputMode) string {
	switch mode {
	case compressModeDOCX:
		return "docx"
	case compressModePDF:
		return "pdf"
	}
	if len(paths) > 0 {
		allDOCX, allPDF := true, true
		for _, p := range paths {
			if !docx.IsSupportedDOCXFile(p) {
				allDOCX = false
			}
			if !pdf.IsSupportedPDFFile(p) {
				allPDF = false
			}
		}
		if allDOCX {
			return "docx"
		}
		if allPDF {
			return "pdf"
		}
	}
	return "imagens"
}

func resolveCompressTarget(p, sourceRoot, outFlag, ext string, total int, inPlace bool, plan *output.Plan) string {
	if inPlace {
		return p
	}
	rel := filepath.Base(p)
	if sourceRoot != "" {
		if candidate, err := filepath.Rel(sourceRoot, p); err == nil {
			rel = candidate
		}
	}
	stemRel := strings.TrimSuffix(rel, filepath.Ext(rel)) + ext
	if plan != nil {
		if total == 1 {
			return filepath.Join(plan.StageDir(), filepath.Base(stemRel))
		}
		return filepath.Join(plan.WorkPath(), stemRel)
	}
	if outFlag != "" {
		if total > 1 {
			return filepath.Join(outFlag, stemRel)
		}
		return outFlag
	}
	if sourceRoot != "" {
		return filepath.Join(sourceRoot+"_compressed", strings.TrimSuffix(rel, filepath.Ext(rel))+"_compressed"+ext)
	}
	return filepath.Join(filepath.Dir(p), strings.TrimSuffix(filepath.Base(p), filepath.Ext(p))+"_compressed"+ext)
}

func runBatchCompress(cmd *cobra.Command, args []string, flags *compressFlags, mode compressInputMode) error {
	if flags.inPlace && flags.output != "" {
		return fmt.Errorf("--in-place não pode ser combinado com --output")
	}
	opts, err := compress.ResolveOptions(compress.Options{
		Preset:     compress.Preset(flags.preset),
		Quality:    flags.quality,
		MaxDim:     flags.maxDim,
		MaxDimSet:  cmd.Flags().Changed("max-dim"),
		KeepFormat: flags.keep,
	})
	if err != nil {
		return err
	}
	minBytes, err := compress.ParseSizeInBytes(flags.minSize)
	if err != nil {
		return err
	}

	paths, sourceRoot, err := collectCompressInputs(args, flags.recursive, mode)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		switch mode {
		case compressModeDOCX:
			return fmt.Errorf("nenhum arquivo .docx encontrado")
		case compressModePDF:
			return fmt.Errorf("nenhum arquivo .pdf encontrado")
		default:
			return fmt.Errorf("nenhum arquivo suportado encontrado")
		}
	}

	var plan *output.Plan
	if flags.output == "" && !flags.inPlace && !flags.dryRun {
		shape := output.ShapeBundle
		if len(paths) == 1 {
			shape = output.ShapeSingle
		}
		category := compressCategory(paths, mode)
		plan, err = libraryOutputPlan(cmd, category, shape, outputStem(args[0], "_compressed"), "")
		if err != nil {
			return err
		}
		if plan != nil {
			defer plan.Cleanup()
		}
	}

	renderer, err := output.New(outputOptionsFor(cmd), cmd.OutOrStdout(), cmd.ErrOrStderr())
	if err != nil {
		return err
	}

	var outputs, warnings []string
	var items []any
	var before, after int64
	ok, skip, fail := 0, 0, 0

	for _, p := range paths {
		if docx.IsSupportedDOCXFile(p) {
			target := ""
			if !flags.dryRun && !flags.inPlace {
				target = resolveCompressTarget(p, sourceRoot, flags.output, ".docx", len(paths), false, plan)
			}
			res, docxErr := docx.CompressDOCXWithOptions(p, target, docx.DOCXCompressOptions{
				Compress: opts,
				MinSize:  minBytes,
				InPlace:  flags.inPlace,
				DryRun:   flags.dryRun,
			})
			if docxErr != nil {
				fail++
				warnings = append(warnings, fmt.Sprintf("%s: %v", p, docxErr))
				var orig int64
				if info, statErr := os.Stat(p); statErr == nil {
					orig = info.Size()
				}
				before += orig
				after += orig
				items = append(items, docx.DOCXCompressResult{Input: p, State: "failed", Reason: docxErr.Error(), OriginalBytes: orig, CompressedBytes: orig})
				continue
			}
			before += res.OriginalBytes
			after += res.CompressedBytes
			warnings = append(warnings, res.Warnings...)
			if res.State == "skipped" {
				skip++
			} else {
				ok++
				if !flags.dryRun && res.Output != "" {
					outputs = append(outputs, res.Output)
				}
			}
			items = append(items, res)
			continue
		}

		if pdf.IsSupportedPDFFile(p) {
			target := ""
			if !flags.dryRun && !flags.inPlace {
				target = resolveCompressTarget(p, sourceRoot, flags.output, ".pdf", len(paths), false, plan)
			}
			res, pdfErr := pdf.CompressPDFWithOptions(p, target, pdf.PDFCompressOptions{
				Compress: opts,
				MinSize:  minBytes,
				InPlace:  flags.inPlace,
				DryRun:   flags.dryRun,
			})
			if pdfErr != nil {
				fail++
				warnings = append(warnings, fmt.Sprintf("%s: %v", p, pdfErr))
				var orig int64
				if info, statErr := os.Stat(p); statErr == nil {
					orig = info.Size()
				}
				before += orig
				after += orig
				items = append(items, pdf.PDFCompressResult{Input: p, State: "failed", Reason: pdfErr.Error(), OriginalBytes: orig, CompressedBytes: orig})
				continue
			}
			before += res.OriginalBytes
			after += res.CompressedBytes
			warnings = append(warnings, res.Warnings...)
			if res.State == "skipped" {
				skip++
			} else {
				ok++
				if !flags.dryRun && res.Output != "" {
					outputs = append(outputs, res.Output)
				}
			}
			items = append(items, res)
			continue
		}

		info, statErr := os.Stat(p)
		if statErr != nil {
			fail++
			warnings = append(warnings, statErr.Error())
			continue
		}
		before += info.Size()
		if info.Size() < minBytes {
			skip++
			after += info.Size()
			items = append(items, compress.FileResult{Input: p, State: "skipped", Reason: "abaixo de --min-size", OriginalBytes: info.Size()})
			continue
		}
		b, readErr := os.ReadFile(p)
		if readErr != nil {
			fail++
			after += info.Size()
			items = append(items, compress.FileResult{Input: p, State: "failed", Reason: readErr.Error(), OriginalBytes: info.Size()})
			continue
		}
		r, compErr := compress.CompressImageBytes(b, opts)
		if compErr != nil {
			fail++
			after += info.Size()
			warnings = append(warnings, compErr.Error())
			continue
		}
		if r.Skipped {
			skip++
			after += info.Size()
			items = append(items, compress.FileResult{Input: p, State: "skipped", Reason: r.Reason, OriginalBytes: info.Size()})
			continue
		}
		after += int64(len(r.Data))
		if flags.dryRun {
			ok++
			items = append(items, compress.FileResult{Input: p, State: "compressed", OriginalBytes: info.Size(), CompressedBytes: int64(len(r.Data)), Format: r.Format})
			continue
		}
		if flags.inPlace {
			fr, inPlaceErr := compress.CompressImageFileInPlace(p, opts)
			if inPlaceErr != nil {
				fail++
				warnings = append(warnings, inPlaceErr.Error())
				continue
			}
			ok++
			outputs = append(outputs, fr.Output)
			items = append(items, fr)
			continue
		}
		target := resolveCompressTarget(p, sourceRoot, flags.output, r.Extension, len(paths), false, plan)
		if writeErr := compress.WriteImageBytes(target, r.Data); writeErr != nil {
			fail++
			warnings = append(warnings, writeErr.Error())
			items = append(items, compress.FileResult{Input: p, State: "failed", Reason: writeErr.Error(), OriginalBytes: info.Size()})
			continue
		}
		ok++
		outputs = append(outputs, target)
		items = append(items, compress.FileResult{Input: p, Output: target, State: "compressed", OriginalBytes: int64(len(b)), CompressedBytes: int64(len(r.Data)), Format: r.Format})
	}

	if plan != nil && len(outputs) > 0 {
		outputs, err = publishOutputPlan(plan, outputs)
		if err != nil {
			return err
		}
	}

	status := output.StateSuccess
	if skip+fail > 0 {
		status = output.StateWarning
	}
	return renderer.Result(output.Result{
		Status:        status,
		Summary:       fmt.Sprintf("Compressão concluída: %d comprimido(s), %d pulado(s), %d falha(s).", ok, skip, fail),
		Count:         ok,
		Data:          map[string]any{"original_bytes": before, "compressed_bytes": after, "items": items},
		Outputs:       outputs,
		PrimaryOutput: firstOutput(outputs),
		Warnings:      warnings,
	})
}

func firstOutput(v []string) string {
	if len(v) > 0 {
		return v[0]
	}
	return ""
}

func init() {
	bindCompressFlags(imageCompressCmd, &icFlags)
	imageCmd.AddCommand(imageCompressCmd)
}
