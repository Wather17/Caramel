package cli

import (
	"github.com/spf13/cobra"
)

var pcFlags compressFlags

var pdfCompressCmd = &cobra.Command{
	Use:     "compress <arquivo.pdf|pasta> [outros...]",
	Aliases: []string{"comprimir", "opt"},
	Short:   "Comprime imagens embutidas em arquivos .pdf",
	Long: `Comprime e redimensiona imagens XObject dentro de um ou mais arquivos .pdf
preservando texto vetorial, links, bookmarks e layout das páginas.

📚 QUANDO USAR:
Use para reduzir o peso de apostilas, provas e atividades em PDF antes de compartilhar ou arquivar.`,
	Example: `# Comprimir um arquivo .pdf
caramel pdf compress apostila.pdf

# Comprimir todos os .pdf de uma pasta com preset leve
caramel pdf compress ./materiais --recursive --preset light

# Simular economia sem gravar no disco
caramel pdf compress apostila.pdf --dry-run`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runBatchCompress(cmd, args, &pcFlags, compressModePDF)
	},
}

func init() {
	bindCompressFlags(pdfCompressCmd, &pcFlags)
	pdfCmd.AddCommand(pdfCompressCmd)
}
