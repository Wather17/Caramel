package skills

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseAgent(t *testing.T) {
	tests := []struct {
		in   string
		want Agent
	}{
		{"antigravity", AgentAntigravity},
		{"gemini", AgentAntigravity},
		{"GEMINI", AgentAntigravity},
		{"codex", AgentCodex},
		{"opencode", AgentOpenCode},
		{"claude", AgentClaude},
	}
	for _, tt := range tests {
		got, err := ParseAgent(tt.in)
		if err != nil {
			t.Errorf("ParseAgent(%q) erro inesperado: %v", tt.in, err)
		}
		if got != tt.want {
			t.Errorf("ParseAgent(%q) = %q, esperado %q", tt.in, got, tt.want)
		}
	}
	if _, err := ParseAgent("desconhecido"); err == nil {
		t.Fatal("ParseAgent deveria rejeitar agente desconhecido")
	}
}

func TestTargetDirForAllAgentsAndScopes(t *testing.T) {
	home := "/home/user"
	proj := "/proj"

	cases := []struct {
		agent Agent
		scope Scope
		want  string
	}{
		{AgentAntigravity, ScopeGlobal, filepath.Join(home, ".gemini", "antigravity", "skills", "my-skill")},
		{AgentCodex, ScopeGlobal, filepath.Join(home, ".agents", "skills", "my-skill")},
		{AgentOpenCode, ScopeGlobal, filepath.Join(home, ".config", "opencode", "skill", "my-skill")},
		{AgentClaude, ScopeGlobal, filepath.Join(home, ".claude", "skills", "my-skill")},
		{AgentAntigravity, ScopeProject, filepath.Join(proj, ".agents", "skills", "my-skill")},
		{AgentCodex, ScopeProject, filepath.Join(proj, ".agents", "skills", "my-skill")},
		{AgentOpenCode, ScopeProject, filepath.Join(proj, ".opencode", "skill", "my-skill")},
		{AgentClaude, ScopeProject, filepath.Join(proj, ".claude", "skills", "my-skill")},
	}
	for _, tc := range cases {
		got, err := TargetDirFor(tc.agent, tc.scope, home, proj, "my-skill")
		if err != nil {
			t.Fatalf("TargetDirFor(%s,%s): %v", tc.agent, tc.scope, err)
		}
		if got != tc.want {
			t.Errorf("TargetDirFor(%s,%s) = %q, esperado %q", tc.agent, tc.scope, got, tc.want)
		}
	}
}

func TestInstallerGlobalInstallConflictForceSyncUninstall(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	reg := NewRegistry(filepath.Join(tmp, "config", "skills"))
	srcDir := filepath.Join(tmp, "demo-skill")
	if err := os.MkdirAll(filepath.Join(srcDir, "scripts"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, SkillFileName), []byte("---\nname: demo-skill\ndescription: Demo\n---\nv1\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "scripts", "run.sh"), []byte("#!/bin/sh\necho v1\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := reg.Add(srcDir, "", false); err != nil {
		t.Fatal(err)
	}

	inst, err := NewInstaller(reg, homeDir)
	if err != nil {
		t.Fatal(err)
	}

	res, err := inst.Install(InstallOptions{
		Agents: []Agent{AgentAntigravity, AgentClaude},
		Scope:  ScopeGlobal,
	})
	if err != nil {
		t.Fatalf("Install global falhou: %v", err)
	}
	if res.CopiedFiles != 4 || res.SkippedFiles != 0 {
		t.Fatalf("esperado 4 copiados e 0 pulados, obteve %+v", res)
	}

	// Verifica permissão executável.
	scriptDst := filepath.Join(homeDir, ".claude", "skills", "demo-skill", "scripts", "run.sh")
	info, err := os.Stat(scriptDst)
	if err != nil {
		t.Fatalf("script não instalado: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
		t.Errorf("bit executável perdido no destino: %v", info.Mode())
	}

	// Reinstalação idêntica deve pular todos os arquivos.
	res2, err := inst.Install(InstallOptions{
		Agents: []Agent{AgentAntigravity, AgentClaude},
		Scope:  ScopeGlobal,
	})
	if err != nil {
		t.Fatalf("segunda Install idêntica falhou: %v", err)
	}
	if res2.CopiedFiles != 0 || res2.SkippedFiles != 4 {
		t.Fatalf("esperado 0 copiados e 4 pulados, obteve %+v", res2)
	}

	// Atualiza a skill no registro local.
	if err := os.WriteFile(filepath.Join(reg.SkillDir("demo-skill"), SkillFileName), []byte("---\nname: demo-skill\ndescription: Demo\n---\nv2\n"), 0644); err != nil {
		t.Fatal(err)
	}

	// Sync sem force deve detectar divergência.
	if _, err := inst.Sync(SyncOptions{Scope: ScopeGlobal}); err == nil {
		t.Fatal("Sync sem force deveria falhar em arquivo divergente")
	}

	// Sync com force atualiza apenas agentes configurados.
	syncRes, err := inst.Sync(SyncOptions{Scope: ScopeGlobal, Force: true})
	if err != nil {
		t.Fatalf("Sync com force falhou: %v", err)
	}
	if syncRes.CopiedFiles != 2 || syncRes.SkippedFiles != 2 {
		t.Fatalf("Sync inesperado: %+v", syncRes)
	}
	if _, err := os.Stat(filepath.Join(homeDir, ".config", "opencode", "skill", "demo-skill")); !os.IsNotExist(err) {
		t.Errorf("Sync não deveria instalar em opencode (não configurado)")
	}

	// Uninstall de um único agente.
	unRes, err := inst.Uninstall(UninstallOptions{
		SkillName: "demo-skill",
		Agents:    []Agent{AgentClaude},
		Scope:     ScopeGlobal,
	})
	if err != nil {
		t.Fatalf("Uninstall falhou: %v", err)
	}
	if len(unRes.RemovedDirs) != 1 {
		t.Fatalf("esperado 1 diretório removido, obteve %v", unRes.RemovedDirs)
	}
	if _, err := os.Stat(filepath.Join(homeDir, ".claude", "skills", "demo-skill")); !os.IsNotExist(err) {
		t.Errorf("skill deveria ter sido removida do claude")
	}
	if _, err := os.Stat(filepath.Join(homeDir, ".gemini", "antigravity", "skills", "demo-skill")); err != nil {
		t.Errorf("skill deveria permanecer no antigravity: %v", err)
	}
}

func TestInstallerProjectScopeAndGitignore(t *testing.T) {
	tmp := t.TempDir()
	homeDir := filepath.Join(tmp, "home")
	projDir := filepath.Join(tmp, "proj")
	if err := os.MkdirAll(projDir, 0755); err != nil {
		t.Fatal(err)
	}
	reg := NewRegistry(filepath.Join(tmp, "config", "skills"))
	if _, err := reg.Create("proj-skill", "Projeto", false); err != nil {
		t.Fatal(err)
	}
	inst, err := NewInstaller(reg, homeDir)
	if err != nil {
		t.Fatal(err)
	}

	// Com --no-gitignore não deve criar .gitignore.
	if _, err := inst.Install(InstallOptions{
		Agents:      []Agent{AgentCodex},
		Scope:       ScopeProject,
		ProjectDir:  projDir,
		NoGitignore: true,
	}); err != nil {
		t.Fatalf("Install project --no-gitignore falhou: %v", err)
	}
	if _, err := os.Stat(filepath.Join(projDir, ".gitignore")); !os.IsNotExist(err) {
		t.Fatal(".gitignore não deveria ter sido criado com NoGitignore")
	}

	// Sem --no-gitignore atualiza .gitignore de forma idempotente.
	if _, err := inst.Install(InstallOptions{
		Agents:     []Agent{AgentCodex, AgentOpenCode},
		Scope:      ScopeProject,
		ProjectDir: projDir,
	}); err != nil {
		t.Fatalf("Install project falhou: %v", err)
	}
	if _, err := inst.Install(InstallOptions{
		Agents:     []Agent{AgentCodex, AgentOpenCode},
		Scope:      ScopeProject,
		ProjectDir: projDir,
	}); err != nil {
		t.Fatalf("segunda Install project falhou: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(projDir, ".gitignore"))
	if err != nil {
		t.Fatalf(".gitignore não encontrado: %v", err)
	}
	content := string(data)
	for _, want := range []string{ProjectInstallManifestFile, ".agents/skills/", ".opencode/skill/"} {
		if strings.Count(content, want) != 1 {
			t.Errorf("esperada exatamente 1 ocorrência de %q no .gitignore, obtido:\n%s", want, content)
		}
	}
}
