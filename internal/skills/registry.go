package skills

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"caramel/internal/config"
)

const (
	// ManifestVersion é a versão atual do manifesto registry.json.
	ManifestVersion = 1
	// ManifestFileName é o nome do manifesto de registro local de skills.
	ManifestFileName = "registry.json"
	// SkillFileName é o arquivo obrigatório dentro de cada skill.
	SkillFileName = "SKILL.md"
)

var skillNameRegex = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

// Manifest representa o arquivo registry.json do registro local de skills.
type Manifest struct {
	Version int                   `json:"version"`
	Skills  map[string]SkillEntry `json:"skills"`
}

// SkillEntry representa uma skill registrada localmente.
type SkillEntry struct {
	Name        string    `json:"name"`
	Description string    `json:"description,omitempty"`
	Path        string    `json:"path,omitempty"`
	HasScripts  bool      `json:"has_scripts,omitempty"`
	Subdirs     []string  `json:"subdirs,omitempty"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Registry gerencia o registro local de skills em <configDir>/skills/.
type Registry struct {
	BaseDir string
}

// NewRegistry cria um Registry apontando para baseDir.
func NewRegistry(baseDir string) *Registry {
	return &Registry{BaseDir: filepath.Clean(baseDir)}
}

// DefaultSkillsDir retorna <configDir>/skills.
func DefaultSkillsDir() (string, error) {
	cfgDir, err := config.GetConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(cfgDir, "skills"), nil
}

// OpenDefaultRegistry cria um Registry usando config.GetConfigDir()/skills.
func OpenDefaultRegistry() (*Registry, error) {
	dir, err := DefaultSkillsDir()
	if err != nil {
		return nil, err
	}
	return NewRegistry(dir), nil
}

// ManifestPath retorna o caminho completo do registry.json.
func (r *Registry) ManifestPath() string {
	return filepath.Join(r.BaseDir, ManifestFileName)
}

// SkillDir retorna o caminho completo do diretório de uma skill.
func (r *Registry) SkillDir(name string) string {
	return filepath.Join(r.BaseDir, name)
}

// ValidateName garante que o nome da skill segue kebab-case seguro.
func ValidateName(name string) error {
	if name == "" {
		return fmt.Errorf("nome da skill não pode ser vazio")
	}
	if strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("nome de skill inválido %q: use apenas letras minúsculas, números e hífens (kebab-case)", name)
	}
	if !skillNameRegex.MatchString(name) {
		return fmt.Errorf("nome de skill inválido %q: use apenas letras minúsculas, números e hífens (kebab-case, ex: minha-skill)", name)
	}
	return nil
}

// ParseFrontmatter extrai name e description de um bloco YAML frontmatter simples (--- ... ---).
func ParseFrontmatter(content []byte) (name, description string) {
	normalized := strings.ReplaceAll(string(content), "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return "", ""
	}
	rest := normalized[len("---\n"):]
	endIdx := strings.Index(rest, "\n---\n")
	if endIdx == -1 {
		if strings.HasSuffix(rest, "\n---") {
			endIdx = len(rest) - len("\n---")
		} else {
			return "", ""
		}
	}
	block := rest[:endIdx]
	for _, line := range strings.Split(block, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		key, val, ok := strings.Cut(trimmed, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = unquoteYAMLValue(strings.TrimSpace(val))
		switch key {
		case "name":
			name = val
		case "description":
			description = val
		}
	}
	return name, description
}

func unquoteYAMLValue(val string) string {
	if len(val) >= 2 {
		if (val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'') {
			return val[1 : len(val)-1]
		}
	}
	return val
}

// LoadManifest lê registry.json; se não existir, retorna um manifesto vazio versão 1.
func (r *Registry) LoadManifest() (*Manifest, error) {
	data, err := os.ReadFile(r.ManifestPath())
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return &Manifest{
				Version: ManifestVersion,
				Skills:  make(map[string]SkillEntry),
			}, nil
		}
		return nil, fmt.Errorf("falha ao ler manifesto '%s': %w", r.ManifestPath(), err)
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("manifesto inválido '%s': %w", r.ManifestPath(), err)
	}
	if m.Version == 0 {
		m.Version = ManifestVersion
	}
	if m.Skills == nil {
		m.Skills = make(map[string]SkillEntry)
	}
	return &m, nil
}

// SaveManifest grava registry.json de forma atômica.
func (r *Registry) SaveManifest(m *Manifest) error {
	if m == nil {
		return fmt.Errorf("manifesto nulo")
	}
	if m.Version == 0 {
		m.Version = ManifestVersion
	}
	if m.Skills == nil {
		m.Skills = make(map[string]SkillEntry)
	}
	if err := os.MkdirAll(r.BaseDir, 0755); err != nil {
		return fmt.Errorf("falha ao criar diretório de skills '%s': %w", r.BaseDir, err)
	}
	data, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return fmt.Errorf("falha ao serializar manifesto: %w", err)
	}
	data = append(data, '\n')
	return writeFileAtomic(r.ManifestPath(), data, 0644)
}

// Create cria uma nova skill com template padrão de SKILL.md e registra no manifesto.
func (r *Registry) Create(name, description string, force bool) (SkillEntry, error) {
	if err := ValidateName(name); err != nil {
		return SkillEntry{}, err
	}
	if description == "" {
		description = fmt.Sprintf("Skill %s", name)
	}

	m, err := r.LoadManifest()
	if err != nil {
		return SkillEntry{}, err
	}

	targetDir := r.SkillDir(name)
	_, inManifest := m.Skills[name]
	_, statErr := os.Stat(targetDir)
	existsOnDisk := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return SkillEntry{}, fmt.Errorf("falha ao verificar skill '%s': %w", name, statErr)
	}

	if (inManifest || existsOnDisk) && !force {
		return SkillEntry{}, fmt.Errorf("a skill %q já existe; use --force para sobrescrever", name)
	}

	if err := os.MkdirAll(r.BaseDir, 0755); err != nil {
		return SkillEntry{}, fmt.Errorf("falha ao criar diretório de skills '%s': %w", r.BaseDir, err)
	}

	if force && existsOnDisk {
		if err := os.RemoveAll(targetDir); err != nil {
			return SkillEntry{}, fmt.Errorf("falha ao remover skill existente '%s': %w", targetDir, err)
		}
	}

	if err := os.MkdirAll(targetDir, 0755); err != nil {
		return SkillEntry{}, fmt.Errorf("falha ao criar diretório da skill '%s': %w", targetDir, err)
	}

	skillMD := buildSkillTemplate(name, description)
	if err := os.WriteFile(filepath.Join(targetDir, SkillFileName), []byte(skillMD), 0644); err != nil {
		return SkillEntry{}, fmt.Errorf("falha ao criar %s: %w", SkillFileName, err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	createdAt := now
	if prev, ok := m.Skills[name]; ok && !prev.CreatedAt.IsZero() {
		createdAt = prev.CreatedAt
	}

	entry := SkillEntry{
		Name:        name,
		Description: description,
		Path:        targetDir,
		CreatedAt:   createdAt,
		UpdatedAt:   now,
	}
	m.Skills[name] = entry
	if err := r.SaveManifest(m); err != nil {
		return SkillEntry{}, err
	}
	return entry, nil
}

// Add copia uma skill existente (contendo SKILL.md) para o registro local.
func (r *Registry) Add(srcDir, name string, force bool) (SkillEntry, error) {
	absSrc, err := filepath.Abs(srcDir)
	if err != nil {
		return SkillEntry{}, fmt.Errorf("caminho inválido %q: %w", srcDir, err)
	}
	info, err := os.Stat(absSrc)
	if err != nil {
		return SkillEntry{}, fmt.Errorf("diretório da skill não encontrado '%s': %w", srcDir, err)
	}
	if !info.IsDir() {
		return SkillEntry{}, fmt.Errorf("o caminho '%s' não é um diretório", srcDir)
	}

	skillMDPath := filepath.Join(absSrc, SkillFileName)
	skillMDInfo, err := os.Stat(skillMDPath)
	if err != nil || skillMDInfo.IsDir() {
		return SkillEntry{}, fmt.Errorf("arquivo obrigatório %s não encontrado em '%s'", SkillFileName, srcDir)
	}

	if name == "" {
		name = filepath.Base(absSrc)
	}
	if err := ValidateName(name); err != nil {
		return SkillEntry{}, err
	}

	targetDir := r.SkillDir(name)
	absTarget, err := filepath.Abs(targetDir)
	if err != nil {
		return SkillEntry{}, err
	}
	if filepath.Clean(absSrc) == filepath.Clean(absTarget) {
		return SkillEntry{}, fmt.Errorf("origem e destino são o mesmo diretório: '%s'", absTarget)
	}

	m, err := r.LoadManifest()
	if err != nil {
		return SkillEntry{}, err
	}

	_, inManifest := m.Skills[name]
	_, statErr := os.Stat(targetDir)
	existsOnDisk := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return SkillEntry{}, fmt.Errorf("falha ao verificar destino '%s': %w", targetDir, statErr)
	}
	if (inManifest || existsOnDisk) && !force {
		return SkillEntry{}, fmt.Errorf("a skill %q já existe; use --force para sobrescrever", name)
	}

	if err := os.MkdirAll(r.BaseDir, 0755); err != nil {
		return SkillEntry{}, fmt.Errorf("falha ao criar diretório de skills '%s': %w", r.BaseDir, err)
	}

	// Copia primeiro para um diretório temporário para evitar estado parcial.
	stageDir, err := os.MkdirTemp(r.BaseDir, ".stage-*")
	if err != nil {
		return SkillEntry{}, fmt.Errorf("falha ao criar diretório temporário: %w", err)
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	if err := CopyDir(absSrc, stageDir); err != nil {
		return SkillEntry{}, fmt.Errorf("falha ao copiar skill '%s': %w", srcDir, err)
	}

	if existsOnDisk {
		if err := os.RemoveAll(targetDir); err != nil {
			return SkillEntry{}, fmt.Errorf("falha ao substituir skill existente '%s': %w", targetDir, err)
		}
	}
	if err := os.Rename(stageDir, targetDir); err != nil {
		return SkillEntry{}, fmt.Errorf("falha ao instalar skill em '%s': %w", targetDir, err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	createdAt := now
	if prev, ok := m.Skills[name]; ok && !prev.CreatedAt.IsZero() {
		createdAt = prev.CreatedAt
	}

	entry := inspectSkillDir(name, targetDir, createdAt, now)
	m.Skills[name] = entry
	if err := r.SaveManifest(m); err != nil {
		return SkillEntry{}, err
	}
	return entry, nil
}

// Get retorna uma skill registrada pelo nome.
func (r *Registry) Get(name string) (SkillEntry, bool, error) {
	if err := ValidateName(name); err != nil {
		return SkillEntry{}, false, err
	}
	m, err := r.LoadManifest()
	if err != nil {
		return SkillEntry{}, false, err
	}
	entry, ok := m.Skills[name]
	if !ok {
		return SkillEntry{}, false, nil
	}
	return inspectSkillDir(name, r.SkillDir(name), entry.CreatedAt, entry.UpdatedAt), true, nil
}

// List retorna todas as skills registradas, ordenadas alfabeticamente pelo nome.
func (r *Registry) List() ([]SkillEntry, error) {
	m, err := r.LoadManifest()
	if err != nil {
		return nil, err
	}
	entries := make([]SkillEntry, 0, len(m.Skills))
	for name, entry := range m.Skills {
		entries = append(entries, inspectSkillDir(name, r.SkillDir(name), entry.CreatedAt, entry.UpdatedAt))
	}
	sort.Slice(entries, func(i, j int) bool {
		return entries[i].Name < entries[j].Name
	})
	return entries, nil
}

// Remove apaga o diretório da skill e sua entrada no manifesto.
func (r *Registry) Remove(name string) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	m, err := r.LoadManifest()
	if err != nil {
		return err
	}
	if _, ok := m.Skills[name]; !ok {
		return fmt.Errorf("skill %q não encontrada no registro", name)
	}

	targetDir := r.SkillDir(name)
	if err := os.RemoveAll(targetDir); err != nil {
		return fmt.Errorf("falha ao remover diretório '%s': %w", targetDir, err)
	}

	delete(m.Skills, name)
	return r.SaveManifest(m)
}

func inspectSkillDir(name, dir string, createdAt, updatedAt time.Time) SkillEntry {
	entry := SkillEntry{
		Name:      name,
		Path:      dir,
		CreatedAt: createdAt,
		UpdatedAt: updatedAt,
	}

	if data, err := os.ReadFile(filepath.Join(dir, SkillFileName)); err == nil {
		_, desc := ParseFrontmatter(data)
		entry.Description = desc
	}

	items, err := os.ReadDir(dir)
	if err == nil {
		for _, item := range items {
			if item.IsDir() {
				entry.Subdirs = append(entry.Subdirs, item.Name())
				if item.Name() == "scripts" {
					entry.HasScripts = true
				}
			}
		}
		sort.Strings(entry.Subdirs)
	}
	return entry
}

func buildSkillTemplate(name, description string) string {
	escapedDesc := strings.ReplaceAll(description, `"`, `\"`)
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString(fmt.Sprintf("name: %s\n", name))
	b.WriteString(fmt.Sprintf("description: \"%s\"\n", escapedDesc))
	b.WriteString("---\n\n")
	b.WriteString(fmt.Sprintf("# %s\n\n", name))
	b.WriteString(description + "\n\n")
	b.WriteString("## Quando usar\n\n")
	b.WriteString("Descreva aqui quando esta skill deve ser ativada.\n\n")
	b.WriteString("## Instruções\n\n")
	b.WriteString("1. Descreva o passo a passo da tarefa.\n")
	return b.String()
}

// CopyDir copia recursivamente o conteúdo de src para dst preservando permissões de arquivo.
func CopyDir(src, dst string) error {
	return filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		targetPath := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(targetPath, info.Mode().Perm())
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink não suportado na cópia de skill: '%s'", path)
		}
		return CopyFile(path, targetPath, info.Mode().Perm())
	})
}

// CopyFile copia um arquivo preservando as permissões especificadas.
func CopyFile(src, dst string, perm fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Chmod(perm); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

func writeFileAtomic(path string, data []byte, perm fs.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("falha ao criar arquivo temporário em '%s': %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := io.Copy(tmp, bytes.NewReader(data)); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}
