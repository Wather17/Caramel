package skills

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidateName(t *testing.T) {
	valid := []string{"a", "my-skill", "skill-123", "abc", "a-b-c-1"}
	for _, name := range valid {
		if err := ValidateName(name); err != nil {
			t.Errorf("ValidateName(%q) retornou erro inesperado: %v", name, err)
		}
	}

	invalid := []string{"", "MySkill", "my skill", "my_skill", "../evil", "a/b", `a\b`, "-start", "end-", "double--dash", ".."}
	for _, name := range invalid {
		if err := ValidateName(name); err == nil {
			t.Errorf("ValidateName(%q) deveria falhar, mas retornou nil", name)
		}
	}
}

func TestParseFrontmatter(t *testing.T) {
	content := "---\nname: demo-skill\ndescription: \"Skill de exemplo\"\n---\n\n# Corpo\n"
	name, desc := ParseFrontmatter([]byte(content))
	if name != "demo-skill" {
		t.Errorf("name = %q, esperado demo-skill", name)
	}
	if desc != "Skill de exemplo" {
		t.Errorf("description = %q, esperado %q", desc, "Skill de exemplo")
	}

	crlf := "---\r\nname: win-skill\r\ndescription: 'Single quoted'\r\n---\r\nBody"
	name, desc = ParseFrontmatter([]byte(crlf))
	if name != "win-skill" || desc != "Single quoted" {
		t.Errorf("CRLF parse falhou: name=%q desc=%q", name, desc)
	}

	name, desc = ParseFrontmatter([]byte("# Sem frontmatter\n"))
	if name != "" || desc != "" {
		t.Errorf("esperado vazio sem frontmatter, obteve name=%q desc=%q", name, desc)
	}
}

func TestRegistryCreateListRemove(t *testing.T) {
	reg := NewRegistry(filepath.Join(t.TempDir(), "skills"))

	// Lista inicialmente vazia sem manifesto no disco.
	list, err := reg.List()
	if err != nil {
		t.Fatalf("List inicial falhou: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("esperado 0 skills inicialmente, obteve %d", len(list))
	}

	entry, err := reg.Create("minha-skill", "Automatiza testes", false)
	if err != nil {
		t.Fatalf("Create falhou: %v", err)
	}
	if entry.Name != "minha-skill" || entry.Description != "Automatiza testes" {
		t.Fatalf("entry inesperada: %+v", entry)
	}

	skillMD, err := os.ReadFile(filepath.Join(reg.SkillDir("minha-skill"), SkillFileName))
	if err != nil {
		t.Fatalf("SKILL.md não foi criado: %v", err)
	}
	if !strings.Contains(string(skillMD), "name: minha-skill") || !strings.Contains(string(skillMD), "Automatiza testes") {
		t.Errorf("conteúdo de SKILL.md inesperado: %s", string(skillMD))
	}

	// Sobrescrita sem --force deve falhar e preservar o arquivo.
	if _, err := reg.Create("minha-skill", "Outra descrição", false); err == nil {
		t.Fatal("Create sem force deveria falhar quando a skill já existe")
	}
	afterFail, _ := os.ReadFile(filepath.Join(reg.SkillDir("minha-skill"), SkillFileName))
	if !strings.Contains(string(afterFail), "Automatiza testes") {
		t.Errorf("SKILL.md foi modificado após erro sem force")
	}

	// Sobrescrita com --force deve substituir.
	updated, err := reg.Create("minha-skill", "Descrição atualizada", true)
	if err != nil {
		t.Fatalf("Create com force falhou: %v", err)
	}
	if updated.Description != "Descrição atualizada" {
		t.Errorf("descrição após force = %q", updated.Description)
	}

	// List deve retornar a skill.
	list, err = reg.List()
	if err != nil {
		t.Fatalf("List falhou: %v", err)
	}
	if len(list) != 1 || list[0].Name != "minha-skill" {
		t.Fatalf("List retornou %+v", list)
	}

	// Remove remove diretório e entrada.
	if err := reg.Remove("minha-skill"); err != nil {
		t.Fatalf("Remove falhou: %v", err)
	}
	if _, err := os.Stat(reg.SkillDir("minha-skill")); !os.IsNotExist(err) {
		t.Errorf("diretório da skill ainda existe após Remove")
	}
	if err := reg.Remove("minha-skill"); err == nil {
		t.Errorf("Remove de skill inexistente deveria falhar")
	}
}

func TestRegistryAddPreservesTreeAndExecutableBit(t *testing.T) {
	tmp := t.TempDir()
	reg := NewRegistry(filepath.Join(tmp, "registry"))

	// Diretório sem SKILL.md deve falhar.
	emptyDir := filepath.Join(tmp, "no-skill-md")
	if err := os.MkdirAll(emptyDir, 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Add(emptyDir, "", false); err == nil {
		t.Fatal("Add sem SKILL.md deveria falhar")
	}

	// Cria árvore completa de skill.
	srcDir := filepath.Join(tmp, "deploy-helper")
	scriptsDir := filepath.Join(srcDir, "scripts")
	refsDir := filepath.Join(srcDir, "references")
	if err := os.MkdirAll(scriptsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(refsDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, SkillFileName), []byte("---\nname: deploy-helper\ndescription: Ajuda em deploys\n---\n\n# Deploy\n"), 0644); err != nil {
		t.Fatal(err)
	}
	scriptPath := filepath.Join(scriptsDir, "run.sh")
	if err := os.WriteFile(scriptPath, []byte("#!/bin/sh\necho ok\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(refsDir, "guide.md"), []byte("ref"), 0644); err != nil {
		t.Fatal(err)
	}

	entry, err := reg.Add(srcDir, "", false)
	if err != nil {
		t.Fatalf("Add falhou: %v", err)
	}
	if entry.Name != "deploy-helper" {
		t.Errorf("Name = %q, esperado deploy-helper", entry.Name)
	}
	if entry.Description != "Ajuda em deploys" {
		t.Errorf("Description = %q", entry.Description)
	}
	if !entry.HasScripts {
		t.Errorf("HasScripts deveria ser true")
	}
	if len(entry.Subdirs) != 2 || entry.Subdirs[0] != "references" || entry.Subdirs[1] != "scripts" {
		t.Errorf("Subdirs = %v, esperado [references scripts]", entry.Subdirs)
	}

	copiedScript := filepath.Join(reg.SkillDir("deploy-helper"), "scripts", "run.sh")
	info, err := os.Stat(copiedScript)
	if err != nil {
		t.Fatalf("script não foi copiado: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
		t.Errorf("bit executável perdido no script copiado: mode=%v", info.Mode())
	}

	// Add com --name customizado e conflito sem/com --force.
	if _, err := reg.Add(srcDir, "deploy-helper", false); err == nil {
		t.Fatal("Add duplicado sem force deveria falhar")
	}
	renamed, err := reg.Add(srcDir, "custom-deploy", false)
	if err != nil {
		t.Fatalf("Add com --name falhou: %v", err)
	}
	if renamed.Name != "custom-deploy" {
		t.Errorf("Name = %q, esperado custom-deploy", renamed.Name)
	}
}
