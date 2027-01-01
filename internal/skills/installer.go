package skills

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	// InstallManifestVersion é a versão atual do manifesto de instalações.
	InstallManifestVersion = 1
	// GlobalInstallManifestFile é o nome do manifesto global em <configDir>/skills/.
	GlobalInstallManifestFile = "installations.json"
	// ProjectInstallManifestFile é o nome do manifesto local na raiz do projeto.
	ProjectInstallManifestFile = ".caramel-skills.json"
)

// InstallManifest armazena as skills instaladas para um escopo.
type InstallManifest struct {
	Version       int                  `json:"version"`
	Installations []InstallationRecord `json:"installations"`
}

// InstallationRecord registra uma skill instalada em um agente específico.
type InstallationRecord struct {
	Skill     string    `json:"skill"`
	Agent     Agent     `json:"agent"`
	Scope     Scope     `json:"scope"`
	TargetDir string    `json:"target_dir"`
	UpdatedAt time.Time `json:"updated_at"`
}

// InstallOptions configura a instalação de skills.
type InstallOptions struct {
	Agents      []Agent
	Skills      []string
	Scope       Scope
	ProjectDir  string
	Force       bool
	NoGitignore bool
}

// SyncOptions configura a sincronização de skills já instaladas.
type SyncOptions struct {
	Scope      Scope
	ProjectDir string
	Force      bool
}

// UninstallOptions configura a remoção de uma skill instalada.
type UninstallOptions struct {
	SkillName  string
	Agents     []Agent
	Scope      Scope
	ProjectDir string
}

// InstallResult resume as operações de install ou sync.
type InstallResult struct {
	Scope        Scope                `json:"scope"`
	ManifestPath string               `json:"manifest_path"`
	CopiedFiles  int                  `json:"copied_files"`
	SkippedFiles int                  `json:"skipped_files"`
	Installed    []InstallationRecord `json:"installed"`
}

// UninstallResult resume a operação de uninstall.
type UninstallResult struct {
	SkillName    string   `json:"skill_name"`
	Scope        Scope    `json:"scope"`
	ManifestPath string   `json:"manifest_path"`
	RemovedDirs  []string `json:"removed_dirs"`
}

// Installer gerencia instalação, sincronização e desinstalação multi-agente.
type Installer struct {
	Registry *Registry
	HomeDir  string
}

// NewInstaller cria um Installer com HomeDir opcional (se vazio, usa os.UserHomeDir).
func NewInstaller(reg *Registry, homeDir string) (*Installer, error) {
	if reg == nil {
		return nil, fmt.Errorf("registro de skills não informado")
	}
	if strings.TrimSpace(homeDir) == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return nil, fmt.Errorf("não foi possível obter o diretório home do usuário: %w", err)
		}
		homeDir = h
	}
	return &Installer{Registry: reg, HomeDir: filepath.Clean(homeDir)}, nil
}

// ManifestPathFor retorna o caminho do manifesto de instalações para o escopo informado.
func (in *Installer) ManifestPathFor(scope Scope, projectDir string) (string, error) {
	switch scope {
	case ScopeGlobal:
		return filepath.Join(in.Registry.BaseDir, GlobalInstallManifestFile), nil
	case ScopeProject:
		absDir, err := filepath.Abs(projectDir)
		if err != nil {
			return "", fmt.Errorf("diretório de projeto inválido %q: %w", projectDir, err)
		}
		return filepath.Join(absDir, ProjectInstallManifestFile), nil
	default:
		return "", fmt.Errorf("escopo desconhecido %q", scope)
	}
}

// LoadInstallManifest lê o manifesto de instalações de um escopo; se ausente, retorna vazio.
func (in *Installer) LoadInstallManifest(scope Scope, projectDir string) (*InstallManifest, string, error) {
	path, err := in.ManifestPathFor(scope, projectDir)
	if err != nil {
		return nil, "", err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &InstallManifest{
				Version:       InstallManifestVersion,
				Installations: []InstallationRecord{},
			}, path, nil
		}
		return nil, path, fmt.Errorf("falha ao ler manifesto de instalações '%s': %w", path, err)
	}
	var m InstallManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, path, fmt.Errorf("manifesto de instalações inválido '%s': %w", path, err)
	}
	if m.Version == 0 {
		m.Version = InstallManifestVersion
	}
	if m.Installations == nil {
		m.Installations = []InstallationRecord{}
	}
	return &m, path, nil
}

// SaveInstallManifest grava o manifesto de instalações de forma atômica.
func (in *Installer) SaveInstallManifest(path string, m *InstallManifest) error {
	if m == nil {
		return fmt.Errorf("manifesto nulo")
	}
	if m.Version == 0 {
		m.Version = InstallManifestVersion
	}
	if m.Installations == nil {
		m.Installations = []InstallationRecord{}
	}
	sort.Slice(m.Installations, func(i, j int) bool {
		if m.Installations[i].Skill != m.Installations[j].Skill {
			return m.Installations[i].Skill < m.Installations[j].Skill
		}
		return m.Installations[i].Agent < m.Installations[j].Agent
	})
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return fmt.Errorf("falha ao criar diretório do manifesto '%s': %w", path, err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("falha ao serializar manifesto de instalações: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(path, data, 0644)
}

// Install instala skills do registro local nos agentes e escopo especificados.
func (in *Installer) Install(opts InstallOptions) (*InstallResult, error) {
	scope, err := ParseScope(string(opts.Scope))
	if err != nil {
		return nil, err
	}
	if len(opts.Agents) == 0 {
		return nil, fmt.Errorf("informe ao menos um agente com --agent (antigravity, codex, opencode ou claude)")
	}
	agents := dedupeAgents(opts.Agents)

	projectDir := opts.ProjectDir
	if scope == ScopeProject {
		if strings.TrimSpace(projectDir) == "" {
			projectDir = "."
		}
		projectDir, err = filepath.Abs(projectDir)
		if err != nil {
			return nil, fmt.Errorf("diretório de projeto inválido %q: %w", opts.ProjectDir, err)
		}
	}

	skillNames, err := in.resolveSkillNames(opts.Skills)
	if err != nil {
		return nil, err
	}

	manifest, manifestPath, err := in.LoadInstallManifest(scope, projectDir)
	if err != nil {
		return nil, err
	}

	// Verifica conflitos em todos os alvos antes de gravar para evitar estado parcial.
	type plannedInstall struct {
		skill     string
		agent     Agent
		srcDir    string
		targetDir string
	}
	plans := make([]plannedInstall, 0, len(skillNames)*len(agents))
	for _, skillName := range skillNames {
		srcDir := in.Registry.SkillDir(skillName)
		if _, err := os.Stat(filepath.Join(srcDir, SkillFileName)); err != nil {
			return nil, fmt.Errorf("skill %q não possui %s em '%s'", skillName, SkillFileName, srcDir)
		}
		for _, agent := range agents {
			targetDir, err := TargetDirFor(agent, scope, in.HomeDir, projectDir, skillName)
			if err != nil {
				return nil, err
			}
			if !opts.Force {
				if err := checkDirConflicts(srcDir, targetDir); err != nil {
					return nil, err
				}
			}
			plans = append(plans, plannedInstall{
				skill:     skillName,
				agent:     agent,
				srcDir:    srcDir,
				targetDir: targetDir,
			})
		}
	}

	res := &InstallResult{
		Scope:        scope,
		ManifestPath: manifestPath,
		Installed:    make([]InstallationRecord, 0, len(plans)),
	}
	now := time.Now().UTC().Truncate(time.Second)

	for _, p := range plans {
		copied, skipped, err := syncDir(p.srcDir, p.targetDir, opts.Force)
		if err != nil {
			return nil, err
		}
		res.CopiedFiles += copied
		res.SkippedFiles += skipped

		rec := InstallationRecord{
			Skill:     p.skill,
			Agent:     p.agent,
			Scope:     scope,
			TargetDir: p.targetDir,
			UpdatedAt: now,
		}
		upsertInstallRecord(manifest, rec)
		res.Installed = append(res.Installed, rec)
	}

	if err := in.SaveInstallManifest(manifestPath, manifest); err != nil {
		return nil, err
	}

	if scope == ScopeProject && !opts.NoGitignore {
		allAgents := make([]Agent, 0, len(manifest.Installations))
		for _, rec := range manifest.Installations {
			allAgents = append(allAgents, rec.Agent)
		}
		if err := ensureGitignoreEntries(projectDir, GitignoreEntries(allAgents)); err != nil {
			return nil, err
		}
	}

	return res, nil
}

// Sync atualiza todas as instalações já registradas no manifesto do escopo alvo.
func (in *Installer) Sync(opts SyncOptions) (*InstallResult, error) {
	scope, err := ParseScope(string(opts.Scope))
	if err != nil {
		return nil, err
	}
	projectDir := opts.ProjectDir
	if scope == ScopeProject {
		if strings.TrimSpace(projectDir) == "" {
			projectDir = "."
		}
		projectDir, err = filepath.Abs(projectDir)
		if err != nil {
			return nil, fmt.Errorf("diretório de projeto inválido %q: %w", opts.ProjectDir, err)
		}
	}

	manifest, manifestPath, err := in.LoadInstallManifest(scope, projectDir)
	if err != nil {
		return nil, err
	}
	if len(manifest.Installations) == 0 {
		return &InstallResult{
			Scope:        scope,
			ManifestPath: manifestPath,
			Installed:    []InstallationRecord{},
		}, nil
	}

	// Valida conflitos antes de copiar.
	for _, rec := range manifest.Installations {
		srcDir := in.Registry.SkillDir(rec.Skill)
		if _, err := os.Stat(filepath.Join(srcDir, SkillFileName)); err != nil {
			return nil, fmt.Errorf("skill %q registrada no manifesto não foi encontrada no registro local", rec.Skill)
		}
		targetDir, err := TargetDirFor(rec.Agent, scope, in.HomeDir, projectDir, rec.Skill)
		if err != nil {
			return nil, err
		}
		if !opts.Force {
			if err := checkDirConflicts(srcDir, targetDir); err != nil {
				return nil, err
			}
		}
	}

	res := &InstallResult{
		Scope:        scope,
		ManifestPath: manifestPath,
		Installed:    make([]InstallationRecord, 0, len(manifest.Installations)),
	}
	now := time.Now().UTC().Truncate(time.Second)

	for i := range manifest.Installations {
		rec := manifest.Installations[i]
		srcDir := in.Registry.SkillDir(rec.Skill)
		targetDir, err := TargetDirFor(rec.Agent, scope, in.HomeDir, projectDir, rec.Skill)
		if err != nil {
			return nil, err
		}
		copied, skipped, err := syncDir(srcDir, targetDir, opts.Force)
		if err != nil {
			return nil, err
		}
		res.CopiedFiles += copied
		res.SkippedFiles += skipped

		rec.TargetDir = targetDir
		rec.UpdatedAt = now
		manifest.Installations[i] = rec
		res.Installed = append(res.Installed, rec)
	}

	if err := in.SaveInstallManifest(manifestPath, manifest); err != nil {
		return nil, err
	}
	return res, nil
}

// Uninstall remove a skill instalada dos agentes selecionados (ou todos no manifesto) e atualiza o manifesto.
func (in *Installer) Uninstall(opts UninstallOptions) (*UninstallResult, error) {
	if err := ValidateName(opts.SkillName); err != nil {
		return nil, err
	}
	scope, err := ParseScope(string(opts.Scope))
	if err != nil {
		return nil, err
	}
	projectDir := opts.ProjectDir
	if scope == ScopeProject {
		if strings.TrimSpace(projectDir) == "" {
			projectDir = "."
		}
		projectDir, err = filepath.Abs(projectDir)
		if err != nil {
			return nil, fmt.Errorf("diretório de projeto inválido %q: %w", opts.ProjectDir, err)
		}
	}

	manifest, manifestPath, err := in.LoadInstallManifest(scope, projectDir)
	if err != nil {
		return nil, err
	}

	targetAgents := make(map[Agent]bool)
	if len(opts.Agents) > 0 {
		for _, a := range opts.Agents {
			targetAgents[a] = true
		}
	} else {
		for _, rec := range manifest.Installations {
			if rec.Skill == opts.SkillName {
				targetAgents[rec.Agent] = true
			}
		}
	}
	if len(targetAgents) == 0 {
		return nil, fmt.Errorf("skill %q não está instalada no escopo %s", opts.SkillName, scope)
	}

	agents := make([]Agent, 0, len(targetAgents))
	for a := range targetAgents {
		agents = append(agents, a)
	}
	sort.Slice(agents, func(i, j int) bool { return agents[i] < agents[j] })

	res := &UninstallResult{
		SkillName:    opts.SkillName,
		Scope:        scope,
		ManifestPath: manifestPath,
		RemovedDirs:  make([]string, 0, len(agents)),
	}

	for _, agent := range agents {
		targetDir, err := TargetDirFor(agent, scope, in.HomeDir, projectDir, opts.SkillName)
		if err != nil {
			return nil, err
		}
		if err := os.RemoveAll(targetDir); err != nil {
			return nil, fmt.Errorf("falha ao remover '%s': %w", targetDir, err)
		}
		res.RemovedDirs = append(res.RemovedDirs, targetDir)
	}

	remaining := make([]InstallationRecord, 0, len(manifest.Installations))
	for _, rec := range manifest.Installations {
		if rec.Skill == opts.SkillName && targetAgents[rec.Agent] {
			continue
		}
		remaining = append(remaining, rec)
	}
	manifest.Installations = remaining

	if err := in.SaveInstallManifest(manifestPath, manifest); err != nil {
		return nil, err
	}
	return res, nil
}

func (in *Installer) resolveSkillNames(requested []string) ([]string, error) {
	if len(requested) == 0 {
		entries, err := in.Registry.List()
		if err != nil {
			return nil, err
		}
		if len(entries) == 0 {
			return nil, fmt.Errorf("nenhuma skill registrada localmente; use 'caramel skills create' ou 'add' primeiro")
		}
		names := make([]string, 0, len(entries))
		for _, e := range entries {
			names = append(names, e.Name)
		}
		return names, nil
	}
	seen := make(map[string]struct{}, len(requested))
	names := make([]string, 0, len(requested))
	for _, name := range requested {
		if err := ValidateName(name); err != nil {
			return nil, err
		}
		if _, ok := seen[name]; ok {
			continue
		}
		_, found, err := in.Registry.Get(name)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, fmt.Errorf("skill %q não encontrada no registro local", name)
		}
		seen[name] = struct{}{}
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func dedupeAgents(agents []Agent) []Agent {
	seen := make(map[Agent]struct{}, len(agents))
	out := make([]Agent, 0, len(agents))
	for _, a := range agents {
		if _, ok := seen[a]; ok {
			continue
		}
		seen[a] = struct{}{}
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i] < out[j] })
	return out
}

func upsertInstallRecord(m *InstallManifest, rec InstallationRecord) {
	for i := range m.Installations {
		if m.Installations[i].Skill == rec.Skill && m.Installations[i].Agent == rec.Agent {
			m.Installations[i] = rec
			return
		}
	}
	m.Installations = append(m.Installations, rec)
}

func checkDirConflicts(srcDir, targetDir string) error {
	return filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		dstPath := filepath.Join(targetDir, rel)
		dstData, err := os.ReadFile(dstPath)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return nil
			}
			return err
		}
		srcData, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Equal(srcData, dstData) {
			return fmt.Errorf("conflito no arquivo '%s': conteúdo divergente do registro local (use --force para sobrescrever)", dstPath)
		}
		return nil
	})
}

func syncDir(srcDir, targetDir string, force bool) (copied, skipped int, err error) {
	err = filepath.WalkDir(srcDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(targetDir, 0755)
		}
		dstPath := filepath.Join(targetDir, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(dstPath, info.Mode().Perm())
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink não suportado na instalação de skill: '%s'", path)
		}
		srcData, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if dstData, err := os.ReadFile(dstPath); err == nil {
			if bytes.Equal(srcData, dstData) {
				skipped++
				return nil
			}
			if !force {
				return fmt.Errorf("conflito no arquivo '%s': conteúdo divergente do registro local (use --force para sobrescrever)", dstPath)
			}
		}
		if err := CopyFile(path, dstPath, info.Mode().Perm()); err != nil {
			return err
		}
		copied++
		return nil
	})
	return copied, skipped, err
}

func ensureGitignoreEntries(projectDir string, entries []string) error {
	if len(entries) == 0 {
		return nil
	}
	gitignorePath := filepath.Join(projectDir, ".gitignore")
	existing := ""
	if data, err := os.ReadFile(gitignorePath); err == nil {
		existing = string(data)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("falha ao ler '%s': %w", gitignorePath, err)
	}

	present := make(map[string]struct{})
	for _, line := range strings.Split(strings.ReplaceAll(existing, "\r\n", "\n"), "\n") {
		present[strings.TrimSpace(line)] = struct{}{}
	}

	missing := make([]string, 0, len(entries))
	for _, entry := range entries {
		if _, ok := present[entry]; !ok {
			missing = append(missing, entry)
		}
	}
	if len(missing) == 0 {
		return nil
	}

	var b strings.Builder
	b.WriteString(existing)
	if existing != "" && !strings.HasSuffix(existing, "\n") {
		b.WriteString("\n")
	}
	for _, entry := range missing {
		b.WriteString(entry)
		b.WriteString("\n")
	}
	return writeFileAtomic(gitignorePath, []byte(b.String()), 0644)
}
