package cli

import (
	"fmt"
	"strings"

	"caramel/internal/output"
	"caramel/internal/skills"

	"github.com/spf13/cobra"
)

var (
	skillsCreateDescription string
	skillsCreateForce       bool
	skillsAddName           string
	skillsAddForce          bool
)

var skillsCmd = &cobra.Command{
	Use:   "skills",
	Short: "Gerencia o registro local de skills para agentes de IA",
	Long: `Permite criar, adicionar, listar e remover skills pessoais armazenadas localmente
em <configDir>/skills/ sem versioná-las no repositório.`,
	Example: `# Criar uma nova skill local
caramel skills create minha-skill --description "Automatiza tarefas diárias"

# Adicionar uma skill existente
caramel skills add ./minha-skill

# Listar skills registradas
caramel skills list

# Remover uma skill do registro
caramel skills remove minha-skill`,
}

var skillsCreateCmd = &cobra.Command{
	Use:   "create <nome>",
	Short: "Cria uma nova skill no registro local",
	Long: `Cria uma nova skill em <configDir>/skills/<nome>/ com SKILL.md padrão e registra no manifesto local.

📚 QUANDO USAR:
Use para começar uma nova skill pessoal do zero mantendo o conteúdo fora do repositório.`,
	Example: `# Criar uma nova skill local
caramel skills create minha-skill --description "Automatiza tarefas diárias"

# Sobrescrever uma skill existente
caramel skills create minha-skill --description "Nova descrição" --force`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		renderer, err := output.New(outputOptionsFor(cmd), cmd.OutOrStdout(), cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		reg, err := skills.OpenDefaultRegistry()
		if err != nil {
			return err
		}
		entry, err := reg.Create(args[0], skillsCreateDescription, skillsCreateForce)
		if err != nil {
			return err
		}
		return renderer.Result(output.Result{
			Status:        output.StateSuccess,
			Summary:       fmt.Sprintf("Skill %q criada em %s.", entry.Name, entry.Path),
			PrimaryOutput: entry.Path,
			Outputs:       []string{entry.Path},
			Data:          entry,
		})
	},
}

var skillsAddCmd = &cobra.Command{
	Use:   "add <caminho>",
	Short: "Copia uma skill existente para o registro local",
	Long: `Valida e copia recursivamente um diretório contendo SKILL.md (incluindo subpastas e permissões) para o registro local.

📚 QUANDO USAR:
Use para importar para o registro local uma skill já pronta em outro diretório.`,
	Example: `# Adicionar uma skill usando o nome da pasta
caramel skills add ./minha-skill

# Adicionar com nome customizado e sobrescrever se existir
caramel skills add ./pasta-origem --name minha-skill --force`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		renderer, err := output.New(outputOptionsFor(cmd), cmd.OutOrStdout(), cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		reg, err := skills.OpenDefaultRegistry()
		if err != nil {
			return err
		}
		entry, err := reg.Add(args[0], skillsAddName, skillsAddForce)
		if err != nil {
			return err
		}
		return renderer.Result(output.Result{
			Status:        output.StateSuccess,
			Summary:       fmt.Sprintf("Skill %q adicionada ao registro local.", entry.Name),
			PrimaryOutput: entry.Path,
			Outputs:       []string{entry.Path},
			Data:          entry,
		})
	},
}

var skillsListCmd = &cobra.Command{
	Use:   "list",
	Short: "Lista todas as skills registradas localmente",
	Long: `Exibe todas as skills presentes em registry.json com descrição, subpastas e data de atualização.

📚 QUANDO USAR:
Use para inspecionar quais skills pessoais estão disponíveis no registro local.`,
	Example: `# Listar skills em texto
caramel skills list

# Listar skills em JSON
caramel skills list --json`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		renderer, err := output.New(outputOptionsFor(cmd), cmd.OutOrStdout(), cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		reg, err := skills.OpenDefaultRegistry()
		if err != nil {
			return err
		}
		entries, err := reg.List()
		if err != nil {
			return err
		}
		if renderer.Options().JSON {
			return renderer.Result(output.Result{
				Status:  output.StateSuccess,
				Summary: fmt.Sprintf("%d skill(s) registrada(s).", len(entries)),
				Count:   len(entries),
				Data:    entries,
			})
		}
		if len(entries) == 0 {
			return renderer.Result(output.Result{
				Status:  output.StateSuccess,
				Summary: "Nenhuma skill registrada localmente.",
				Count:   0,
			})
		}
		if err := renderer.Text("Skills registradas (%d):\n", len(entries)); err != nil {
			return err
		}
		for _, entry := range entries {
			extras := []string{}
			if entry.HasScripts {
				extras = append(extras, "scripts/")
			}
			if len(entry.Subdirs) > 0 {
				others := []string{}
				for _, sd := range entry.Subdirs {
					if sd != "scripts" {
						others = append(others, sd+"/")
					}
				}
				extras = append(extras, others...)
			}
			extraStr := ""
			if len(extras) > 0 {
				extraStr = " [" + strings.Join(extras, ", ") + "]"
			}
			desc := entry.Description
			if desc == "" {
				desc = "-"
			}
			updated := "-"
			if !entry.UpdatedAt.IsZero() {
				updated = entry.UpdatedAt.Format("2006-01-02 15:04:05Z")
			}
			if err := renderer.Text("  - %s: %s%s (atualizada: %s)\n", entry.Name, desc, extraStr, updated); err != nil {
				return err
			}
		}
		return nil
	},
}

var skillsRemoveCmd = &cobra.Command{
	Use:   "remove <nome>",
	Short: "Remove uma skill do registro local",
	Long: `Apaga o diretório da skill em <configDir>/skills/<nome>/ e remove sua entrada do registry.json.

📚 QUANDO USAR:
Use para excluir permanentemente uma skill do registro local.`,
	Example: `# Remover uma skill do registro local
caramel skills remove minha-skill`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		renderer, err := output.New(outputOptionsFor(cmd), cmd.OutOrStdout(), cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		reg, err := skills.OpenDefaultRegistry()
		if err != nil {
			return err
		}
		if err := reg.Remove(args[0]); err != nil {
			return err
		}
		return renderer.Result(output.Result{
			Status:  output.StateSuccess,
			Summary: fmt.Sprintf("Skill %q removida do registro local.", args[0]),
		})
	},
}

func init() {
	skillsCreateCmd.Flags().StringVar(&skillsCreateDescription, "description", "", "Descrição da skill para o frontmatter do SKILL.md")
	skillsCreateCmd.Flags().BoolVar(&skillsCreateForce, "force", false, "Sobrescreve a skill se já existir")

	skillsAddCmd.Flags().StringVar(&skillsAddName, "name", "", "Nome da skill no registro (kebab-case; padrão: nome da pasta)")
	skillsAddCmd.Flags().BoolVar(&skillsAddForce, "force", false, "Sobrescreve a skill se já existir")

	skillsCmd.AddCommand(skillsCreateCmd)
	skillsCmd.AddCommand(skillsAddCmd)
	skillsCmd.AddCommand(skillsListCmd)
	skillsCmd.AddCommand(skillsRemoveCmd)
	RootCmd.AddCommand(skillsCmd)
}
