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

	skillsInstallAgents      []string
	skillsInstallSkills      []string
	skillsInstallScope       string
	skillsInstallPath        string
	skillsInstallForce       bool
	skillsInstallNoGitignore bool

	skillsSyncScope string
	skillsSyncPath  string
	skillsSyncForce bool

	skillsUninstallAgents []string
	skillsUninstallScope  string
	skillsUninstallPath   string

	skillsExportSkills []string
	skillsExportForce  bool

	skillsImportSkills []string
	skillsImportForce  bool
)

var skillsCmd = &cobra.Command{
	Use:   "skills",
	Short: "Gerencia o registro local e a instalação multi-agente de skills",
	Long: `Permite criar, adicionar, listar, remover, instalar, sincronizar e desinstalar skills
pessoais armazenadas localmente em <configDir>/skills/ sem versioná-las no repositório.`,
	Example: `# Criar uma nova skill local
caramel skills create minha-skill --description "Automatiza tarefas diárias"

# Adicionar uma skill existente
caramel skills add ./minha-skill

# Instalar em agentes no escopo global
caramel skills install --agent antigravity --agent claude

# Listar skills registradas
caramel skills list`,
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
	Long: `Exibe todas as skills presentes em registry.json com descrição, subpastas, instalações globais e data de atualização.

📚 QUANDO USAR:
Use para inspecionar quais skills pessoais estão disponíveis no registro local e em quais agentes estão instaladas.`,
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
		installedBySkill := map[string][]string{}
		if inst, err := skills.NewInstaller(reg, ""); err == nil {
			if m, _, err := inst.LoadInstallManifest(skills.ScopeGlobal, ""); err == nil {
				for _, rec := range m.Installations {
					installedBySkill[rec.Skill] = append(installedBySkill[rec.Skill], string(rec.Agent)+":global")
				}
			}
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
			for _, sd := range entry.Subdirs {
				if sd != "scripts" {
					extras = append(extras, sd+"/")
				}
			}
			extraStr := ""
			if len(extras) > 0 {
				extraStr = " [" + strings.Join(extras, ", ") + "]"
			}
			instStr := ""
			if targets := installedBySkill[entry.Name]; len(targets) > 0 {
				instStr = " (instalada: " + strings.Join(targets, ", ") + ")"
			}
			desc := entry.Description
			if desc == "" {
				desc = "-"
			}
			updated := "-"
			if !entry.UpdatedAt.IsZero() {
				updated = entry.UpdatedAt.Format("2006-01-02 15:04:05Z")
			}
			if err := renderer.Text("  - %s: %s%s%s (atualizada: %s)\n", entry.Name, desc, extraStr, instStr, updated); err != nil {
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

var skillsInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Instala skills locais nos diretórios dos agentes de IA",
	Long: `Copia skills do registro local para os diretórios nativos de antigravity/gemini, codex, opencode e claude no escopo global ou project.

📚 QUANDO USAR:
Use para disponibilizar suas skills pessoais nos agentes de IA mantendo um manifesto de instalações.`,
	Example: `# Instalar todas as skills globalmente no antigravity e claude
caramel skills install --agent antigravity --agent claude

# Instalar uma skill específica em um projeto
caramel skills install --agent codex --skill minha-skill --scope project --path .`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		renderer, err := output.New(outputOptionsFor(cmd), cmd.OutOrStdout(), cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		agents, err := parseAgentsFlag(skillsInstallAgents)
		if err != nil {
			return err
		}
		scope, err := skills.ParseScope(skillsInstallScope)
		if err != nil {
			return err
		}
		reg, err := skills.OpenDefaultRegistry()
		if err != nil {
			return err
		}
		inst, err := skills.NewInstaller(reg, "")
		if err != nil {
			return err
		}
		res, err := inst.Install(skills.InstallOptions{
			Agents:      agents,
			Skills:      skillsInstallSkills,
			Scope:       scope,
			ProjectDir:  skillsInstallPath,
			Force:       skillsInstallForce,
			NoGitignore: skillsInstallNoGitignore,
		})
		if err != nil {
			return err
		}
		return renderer.Result(output.Result{
			Status:  output.StateSuccess,
			Summary: fmt.Sprintf("%d instalação(ões) concluída(s) (%d arquivo(s) copiado(s), %d pulado(s)).", len(res.Installed), res.CopiedFiles, res.SkippedFiles),
			Count:   len(res.Installed),
			Outputs: []string{res.ManifestPath},
			Data:    res,
		})
	},
}

var skillsSyncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Sincroniza skills já instaladas a partir do registro local",
	Long: `Lê o manifesto do escopo alvo (global ou project) e atualiza todas as skills/agentes já instalados sem adicionar novos agentes.

📚 QUANDO USAR:
Use após editar ou atualizar skills no registro local para propagar as mudanças aos agentes configurados.`,
	Example: `# Sincronizar instalações globais
caramel skills sync

# Sincronizar instalações de um projeto sobrescrevendo divergências
caramel skills sync --scope project --path . --force`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		renderer, err := output.New(outputOptionsFor(cmd), cmd.OutOrStdout(), cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		scope, err := skills.ParseScope(skillsSyncScope)
		if err != nil {
			return err
		}
		reg, err := skills.OpenDefaultRegistry()
		if err != nil {
			return err
		}
		inst, err := skills.NewInstaller(reg, "")
		if err != nil {
			return err
		}
		res, err := inst.Sync(skills.SyncOptions{
			Scope:      scope,
			ProjectDir: skillsSyncPath,
			Force:      skillsSyncForce,
		})
		if err != nil {
			return err
		}
		return renderer.Result(output.Result{
			Status:  output.StateSuccess,
			Summary: fmt.Sprintf("%d instalação(ões) sincronizada(s) (%d arquivo(s) copiado(s), %d pulado(s)).", len(res.Installed), res.CopiedFiles, res.SkippedFiles),
			Count:   len(res.Installed),
			Outputs: []string{res.ManifestPath},
			Data:    res,
		})
	},
}

var skillsUninstallCmd = &cobra.Command{
	Use:   "uninstall <nome>",
	Short: "Remove uma skill instalada dos agentes selecionados",
	Long: `Remove o diretório da skill instalada nos agentes informados (ou em todos registrados no manifesto) e atualiza o manifesto do escopo.

📚 QUANDO USAR:
Use para retirar uma skill de um ou mais agentes mantendo-a no registro local.`,
	Example: `# Desinstalar de um agente específico no escopo global
caramel skills uninstall minha-skill --agent claude

# Desinstalar de todos os agentes no projeto atual
caramel skills uninstall minha-skill --scope project --path .`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		renderer, err := output.New(outputOptionsFor(cmd), cmd.OutOrStdout(), cmd.ErrOrStderr())
		if err != nil {
			return err
		}
		agents, err := parseAgentsFlag(skillsUninstallAgents)
		if err != nil {
			return err
		}
		scope, err := skills.ParseScope(skillsUninstallScope)
		if err != nil {
			return err
		}
		reg, err := skills.OpenDefaultRegistry()
		if err != nil {
			return err
		}
		inst, err := skills.NewInstaller(reg, "")
		if err != nil {
			return err
		}
		res, err := inst.Uninstall(skills.UninstallOptions{
			SkillName:  args[0],
			Agents:     agents,
			Scope:      scope,
			ProjectDir: skillsUninstallPath,
		})
		if err != nil {
			return err
		}
		return renderer.Result(output.Result{
			Status:  output.StateSuccess,
			Summary: fmt.Sprintf("Skill %q removida de %d destino(s).", res.SkillName, len(res.RemovedDirs)),
			Count:   len(res.RemovedDirs),
			Outputs: res.RemovedDirs,
			Data:    res,
		})
	},
}

var skillsExportCmd = &cobra.Command{
	Use:   "export <arquivo.zip>",
	Short: "Exporta skills locais para um arquivo .zip portátil",
	Long: `Empacota todas as skills do registro local (ou apenas as especificadas via --skill) em um arquivo .zip com estrutura padrão <nome>/SKILL.md preservando permissões.

📚 QUANDO USAR:
Use para fazer backup ou migrar suas skills pessoais para outra máquina.`,
	Example: `# Exportar todas as skills registradas
caramel skills export backup-skills.zip

# Exportar apenas uma skill específica sobrescrevendo o arquivo
caramel skills export minha-skill.zip --skill minha-skill --force`,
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
		res, err := reg.ExportZip(args[0], skillsExportSkills, skillsExportForce)
		if err != nil {
			return err
		}
		return renderer.Result(output.Result{
			Status:        output.StateSuccess,
			Summary:       fmt.Sprintf("%d skill(s) exportada(s) para %s.", len(res.Skills), res.ArchivePath),
			Count:         len(res.Skills),
			PrimaryOutput: res.ArchivePath,
			Outputs:       []string{res.ArchivePath},
			Data:          res,
		})
	},
}

var skillsImportCmd = &cobra.Command{
	Use:   "import <arquivo.zip>",
	Short: "Importa skills de um arquivo .zip para o registro local",
	Long: `Valida o arquivo .zip contra Zip Slip, extrai as skills preservando permissões executáveis e registra cada uma em registry.json.

📚 QUANDO USAR:
Use para restaurar um backup ou trazer skills portáteis de outra máquina.`,
	Example: `# Importar todas as skills de um arquivo .zip
caramel skills import backup-skills.zip

# Importar apenas uma skill sobrescrevendo conflitos
caramel skills import backup-skills.zip --skill minha-skill --force`,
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
		res, err := reg.ImportZip(args[0], skillsImportSkills, skillsImportForce)
		if err != nil {
			return err
		}
		return renderer.Result(output.Result{
			Status:  output.StateSuccess,
			Summary: fmt.Sprintf("%d skill(s) importada(s) de %s.", len(res.Skills), res.ArchivePath),
			Count:   len(res.Skills),
			Outputs: []string{res.ArchivePath},
			Data:    res,
		})
	},
}

func parseAgentsFlag(raw []string) ([]skills.Agent, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	agents := make([]skills.Agent, 0, len(raw))
	for _, item := range raw {
		a, err := skills.ParseAgent(item)
		if err != nil {
			return nil, err
		}
		agents = append(agents, a)
	}
	return agents, nil
}

func init() {
	skillsCreateCmd.Flags().StringVar(&skillsCreateDescription, "description", "", "Descrição da skill para o frontmatter do SKILL.md")
	skillsCreateCmd.Flags().BoolVar(&skillsCreateForce, "force", false, "Sobrescreve a skill se já existir")

	skillsAddCmd.Flags().StringVar(&skillsAddName, "name", "", "Nome da skill no registro (kebab-case; padrão: nome da pasta)")
	skillsAddCmd.Flags().BoolVar(&skillsAddForce, "force", false, "Sobrescreve a skill se já existir")

	skillsInstallCmd.Flags().StringArrayVar(&skillsInstallAgents, "agent", nil, "Agente alvo (antigravity, gemini, codex, opencode, claude)")
	skillsInstallCmd.Flags().StringArrayVar(&skillsInstallSkills, "skill", nil, "Skill a instalar (padrão: todas do registro)")
	skillsInstallCmd.Flags().StringVar(&skillsInstallScope, "scope", "global", "Escopo da instalação: global ou project")
	skillsInstallCmd.Flags().StringVar(&skillsInstallPath, "path", ".", "Diretório raiz do projeto (usado com --scope project)")
	skillsInstallCmd.Flags().BoolVar(&skillsInstallForce, "force", false, "Sobrescreve arquivos divergentes no destino")
	skillsInstallCmd.Flags().BoolVar(&skillsInstallNoGitignore, "no-gitignore", false, "Não atualiza o .gitignore no escopo project")

	skillsSyncCmd.Flags().StringVar(&skillsSyncScope, "scope", "global", "Escopo da sincronização: global ou project")
	skillsSyncCmd.Flags().StringVar(&skillsSyncPath, "path", ".", "Diretório raiz do projeto (usado com --scope project)")
	skillsSyncCmd.Flags().BoolVar(&skillsSyncForce, "force", false, "Sobrescreve arquivos divergentes no destino")

	skillsUninstallCmd.Flags().StringArrayVar(&skillsUninstallAgents, "agent", nil, "Agente alvo (padrão: todos registrados para a skill)")
	skillsUninstallCmd.Flags().StringVar(&skillsUninstallScope, "scope", "global", "Escopo da desinstalação: global ou project")
	skillsUninstallCmd.Flags().StringVar(&skillsUninstallPath, "path", ".", "Diretório raiz do projeto (usado com --scope project)")

	skillsExportCmd.Flags().StringArrayVar(&skillsExportSkills, "skill", nil, "Skill a exportar (padrão: todas do registro)")
	skillsExportCmd.Flags().BoolVar(&skillsExportForce, "force", false, "Sobrescreve o arquivo .zip se já existir")

	skillsImportCmd.Flags().StringArrayVar(&skillsImportSkills, "skill", nil, "Skill a importar (padrão: todas válidas no .zip)")
	skillsImportCmd.Flags().BoolVar(&skillsImportForce, "force", false, "Sobrescreve skills já existentes no registro")

	skillsCmd.AddCommand(skillsCreateCmd)
	skillsCmd.AddCommand(skillsAddCmd)
	skillsCmd.AddCommand(skillsListCmd)
	skillsCmd.AddCommand(skillsRemoveCmd)
	skillsCmd.AddCommand(skillsInstallCmd)
	skillsCmd.AddCommand(skillsSyncCmd)
	skillsCmd.AddCommand(skillsUninstallCmd)
	skillsCmd.AddCommand(skillsExportCmd)
	skillsCmd.AddCommand(skillsImportCmd)
	RootCmd.AddCommand(skillsCmd)
}
