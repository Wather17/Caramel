package skills

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// ArchiveResult resume uma operação de exportação ou importação em .zip.
type ArchiveResult struct {
	ArchivePath string   `json:"archive_path"`
	Skills      []string `json:"skills"`
}

// ExportZip empacota skills do registro local em um arquivo .zip com estrutura <nome>/SKILL.md.
func (r *Registry) ExportZip(archivePath string, skillNames []string, force bool) (*ArchiveResult, error) {
	if strings.TrimSpace(archivePath) == "" {
		return nil, fmt.Errorf("informe o caminho do arquivo .zip")
	}
	absArchive, err := filepath.Abs(archivePath)
	if err != nil {
		return nil, fmt.Errorf("caminho inválido %q: %w", archivePath, err)
	}
	if _, err := os.Stat(absArchive); err == nil && !force {
		return nil, fmt.Errorf("o arquivo %q já existe; use --force para sobrescrever", absArchive)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("falha ao verificar destino %q: %w", absArchive, err)
	}

	selected, err := r.resolveArchiveSkills(skillNames)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Dir(absArchive), 0755); err != nil {
		return nil, fmt.Errorf("falha ao criar diretório de destino: %w", err)
	}

	tmp, err := os.CreateTemp(filepath.Dir(absArchive), ".caramel-skills-export-*.zip")
	if err != nil {
		return nil, fmt.Errorf("falha ao criar arquivo temporário: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	zw := zip.NewWriter(tmp)
	for _, name := range selected {
		skillDir := r.SkillDir(name)
		if _, err := os.Stat(filepath.Join(skillDir, SkillFileName)); err != nil {
			_ = zw.Close()
			_ = tmp.Close()
			return nil, fmt.Errorf("skill %q não possui %s em '%s'", name, SkillFileName, skillDir)
		}
		err := filepath.WalkDir(skillDir, func(filePath string, d fs.DirEntry, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			rel, err := filepath.Rel(skillDir, filePath)
			if err != nil {
				return err
			}
			if rel == "." {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if info.Mode()&os.ModeSymlink != 0 {
				return fmt.Errorf("symlink não suportado na exportação de skill: '%s'", filePath)
			}
			entryName := path.Join(name, filepath.ToSlash(rel))
			if d.IsDir() {
				header := &zip.FileHeader{
					Name:   entryName + "/",
					Method: zip.Store,
				}
				header.SetMode(info.Mode())
				_, err := zw.CreateHeader(header)
				return err
			}
			header, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			header.Name = entryName
			header.Method = zip.Deflate
			header.SetMode(info.Mode())

			writer, err := zw.CreateHeader(header)
			if err != nil {
				return err
			}
			in, err := os.Open(filePath)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(writer, in)
			closeErr := in.Close()
			if copyErr != nil {
				return copyErr
			}
			return closeErr
		})
		if err != nil {
			_ = zw.Close()
			_ = tmp.Close()
			return nil, fmt.Errorf("falha ao empacotar skill %q: %w", name, err)
		}
	}

	if err := zw.Close(); err != nil {
		_ = tmp.Close()
		return nil, fmt.Errorf("falha ao finalizar arquivo .zip: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return nil, fmt.Errorf("falha ao fechar arquivo .zip: %w", err)
	}
	if err := os.Rename(tmpPath, absArchive); err != nil {
		return nil, fmt.Errorf("falha ao salvar arquivo .zip em '%s': %w", absArchive, err)
	}
	cleanup = false

	return &ArchiveResult{
		ArchivePath: absArchive,
		Skills:      selected,
	}, nil
}

// ImportZip valida e importa skills de um arquivo .zip para o registro local.
func (r *Registry) ImportZip(archivePath string, skillNames []string, force bool) (*ArchiveResult, error) {
	if strings.TrimSpace(archivePath) == "" {
		return nil, fmt.Errorf("informe o caminho do arquivo .zip")
	}
	absArchive, err := filepath.Abs(archivePath)
	if err != nil {
		return nil, fmt.Errorf("caminho inválido %q: %w", archivePath, err)
	}
	zr, err := zip.OpenReader(absArchive)
	if err != nil {
		return nil, fmt.Errorf("falha ao abrir arquivo .zip '%s': %w", absArchive, err)
	}
	defer func() { _ = zr.Close() }()

	// Valida todas as entradas contra Zip Slip e identifica skills com SKILL.md no topo.
	hasSkillMD := make(map[string]bool)
	entriesBySkill := make(map[string][]*zip.File)
	for _, f := range zr.File {
		cleanName, err := validateZipEntryName(f.Name)
		if err != nil {
			return nil, err
		}
		if f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("entrada symlink não permitida no .zip: %q", f.Name)
		}
		parts := strings.Split(cleanName, "/")
		if len(parts) < 2 {
			continue
		}
		topDir := parts[0]
		if len(parts) == 2 && parts[1] == SkillFileName && !f.FileInfo().IsDir() {
			hasSkillMD[topDir] = true
		}
		entriesBySkill[topDir] = append(entriesBySkill[topDir], f)
	}

	available := make([]string, 0, len(hasSkillMD))
	for name := range hasSkillMD {
		if err := ValidateName(name); err != nil {
			return nil, fmt.Errorf("nome de skill inválido dentro do .zip: %w", err)
		}
		available = append(available, name)
	}
	sort.Strings(available)
	if len(available) == 0 {
		return nil, fmt.Errorf("nenhuma skill válida (com %s na raiz da pasta) encontrada em '%s'", SkillFileName, absArchive)
	}

	selected := available
	if len(skillNames) > 0 {
		seen := make(map[string]struct{}, len(skillNames))
		selected = make([]string, 0, len(skillNames))
		for _, req := range skillNames {
			if err := ValidateName(req); err != nil {
				return nil, err
			}
			if _, dup := seen[req]; dup {
				continue
			}
			if !hasSkillMD[req] {
				return nil, fmt.Errorf("skill %q não encontrada em '%s'", req, absArchive)
			}
			seen[req] = struct{}{}
			selected = append(selected, req)
		}
		sort.Strings(selected)
	}

	manifest, err := r.LoadManifest()
	if err != nil {
		return nil, err
	}

	// Valida todos os conflitos antes de extrair qualquer arquivo.
	for _, name := range selected {
		_, inManifest := manifest.Skills[name]
		_, statErr := os.Stat(r.SkillDir(name))
		existsOnDisk := statErr == nil
		if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
			return nil, fmt.Errorf("falha ao verificar destino da skill %q: %w", name, statErr)
		}
		if (inManifest || existsOnDisk) && !force {
			return nil, fmt.Errorf("a skill %q já existe no registro local; use --force para sobrescrever", name)
		}
	}

	if err := os.MkdirAll(r.BaseDir, 0755); err != nil {
		return nil, fmt.Errorf("falha ao criar diretório de skills '%s': %w", r.BaseDir, err)
	}

	now := time.Now().UTC().Truncate(time.Second)
	for _, name := range selected {
		stageDir, err := os.MkdirTemp(r.BaseDir, ".import-stage-*")
		if err != nil {
			return nil, fmt.Errorf("falha ao criar diretório temporário: %w", err)
		}
		extractErr := extractSkillEntries(name, entriesBySkill[name], stageDir)
		if extractErr != nil {
			_ = os.RemoveAll(stageDir)
			return nil, extractErr
		}

		targetDir := r.SkillDir(name)
		if _, statErr := os.Stat(targetDir); statErr == nil {
			if err := os.RemoveAll(targetDir); err != nil {
				_ = os.RemoveAll(stageDir)
				return nil, fmt.Errorf("falha ao substituir skill %q: %w", name, err)
			}
		}
		if err := os.Rename(stageDir, targetDir); err != nil {
			_ = os.RemoveAll(stageDir)
			return nil, fmt.Errorf("falha ao instalar skill %q: %w", name, err)
		}

		createdAt := now
		if prev, ok := manifest.Skills[name]; ok && !prev.CreatedAt.IsZero() {
			createdAt = prev.CreatedAt
		}
		manifest.Skills[name] = inspectSkillDir(name, targetDir, createdAt, now)
	}

	if err := r.SaveManifest(manifest); err != nil {
		return nil, err
	}

	return &ArchiveResult{
		ArchivePath: absArchive,
		Skills:      selected,
	}, nil
}

func (r *Registry) resolveArchiveSkills(requested []string) ([]string, error) {
	if len(requested) == 0 {
		entries, err := r.List()
		if err != nil {
			return nil, err
		}
		if len(entries) == 0 {
			return nil, fmt.Errorf("nenhuma skill registrada localmente para exportar")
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
		if _, dup := seen[name]; dup {
			continue
		}
		_, found, err := r.Get(name)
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

func validateZipEntryName(raw string) (string, error) {
	if raw == "" {
		return "", fmt.Errorf("entrada vazia no arquivo .zip")
	}
	normalized := strings.ReplaceAll(raw, "\\", "/")
	if strings.HasPrefix(normalized, "/") {
		return "", fmt.Errorf("entrada absoluta rejeitada (Zip Slip): %q", raw)
	}
	// Rejeita paths com letra de unidade Windows (ex: C:/foo).
	if len(normalized) >= 2 && normalized[1] == ':' {
		return "", fmt.Errorf("entrada absoluta rejeitada (Zip Slip): %q", raw)
	}
	for _, seg := range strings.Split(normalized, "/") {
		if seg == ".." {
			return "", fmt.Errorf("entrada com '..' rejeitada (Zip Slip): %q", raw)
		}
	}
	clean := strings.TrimSuffix(path.Clean(normalized), "/")
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", fmt.Errorf("entrada inválida rejeitada (Zip Slip): %q", raw)
	}
	return clean, nil
}

func extractSkillEntries(skillName string, files []*zip.File, stageDir string) error {
	prefix := skillName + "/"
	for _, f := range files {
		cleanName, err := validateZipEntryName(f.Name)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(cleanName, prefix) {
			continue
		}
		rel := strings.TrimPrefix(cleanName, prefix)
		if rel == "" {
			continue
		}
		dstPath := filepath.Join(stageDir, filepath.FromSlash(rel))
		relCheck, err := filepath.Rel(stageDir, dstPath)
		if err != nil || relCheck == ".." || strings.HasPrefix(relCheck, ".."+string(os.PathSeparator)) {
			return fmt.Errorf("entrada escapando do diretório de destino rejeitada (Zip Slip): %q", f.Name)
		}

		mode := f.Mode().Perm()
		if f.FileInfo().IsDir() {
			if mode == 0 {
				mode = 0755
			}
			if err := os.MkdirAll(dstPath, mode); err != nil {
				return err
			}
			continue
		}
		if mode == 0 {
			mode = 0644
		}
		if err := os.MkdirAll(filepath.Dir(dstPath), 0755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		chmodErr := out.Chmod(mode)
		closeOutErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if chmodErr != nil {
			return chmodErr
		}
		if closeOutErr != nil {
			return closeOutErr
		}
	}
	return nil
}
