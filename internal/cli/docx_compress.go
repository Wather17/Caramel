package cli

import (
	"github.com/spf13/cobra"
)

var dcFlags compressFlags

var docxCompressCmd = &cobra.Command{
	Use:     "compress <arquivo.docx|pasta> [outros...]",
	Aliases: []string{"comprimir", "opt"},
	Short:   "Comprime imagens embutidas em arquivos .docx",
	Long: `Comprime imagens raster dentro de um ou mais arquivos .docx preservando texto,
estilos, tabelas, cabeçalhos, rodapés e dimensões visuais das figuras.

📚 QUANDO USAR:
Use para reduzir o peso de provas, apostilas e atividades em .docx antes de enviar por WhatsApp, e-mail ou plataforma escolar.`,
	Example: `# Comprimir um arquivo .docx
caramel docx compress prova.docx

# Comprimir todos os .docx de uma pasta com preset leve
caramel docx compress ./provas --recursive --preset light

# Simular economia sem gravar no disco
caramel docx compress apostila.docx --dry-run`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runBatchCompress(cmd, args, &dcFlags, compressModeDOCX)
	},
}

func init() {
	bindCompressFlags(docxCompressCmd, &dcFlags)
	docxCmd.AddCommand(docxCompressCmd)
}
