package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"caramel/internal/output"
	"caramel/internal/skills"
)

func TestSkillsCLIFlowAndJSON(t *testing.T) {
	tmp := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", tmp)
	t.Setenv("HOME", tmp)
	t.Setenv("APPDATA", tmp)

	resetFlags := func() {
		jsonFlag = false
		quietFlag = false
		verboseFlag = false
		skillsCreateDescription = ""
		skillsCreateForce = false
		skillsAddName = ""
		skillsAddForce = false
	}
	t.Cleanup(resetFlags)

	execCmd := func(args ...string) (string, error) {
		var out, errBuf bytes.Buffer
		RootCmd.SetOut(&out)
		RootCmd.SetErr(&errBuf)
		RootCmd.SetArgs(args)
		t.Cleanup(func() {
			RootCmd.SetOut(nil)
			RootCmd.SetErr(nil)
			RootCmd.SetArgs(nil)
		})
		err := RootCmd.Execute()
		return out.String(), err
	}

	// create
	resetFlags()
	if _, err := execCmd("skills", "create", "alpha-skill", "--description", "Primeira skill"); err != nil {
		t.Fatalf("skills create falhou: %v", err)
	}

	// create duplicado sem force
	resetFlags()
	if _, err := execCmd("skills", "create", "alpha-skill", "--description", "Duplicada"); err == nil {
		t.Fatal("skills create duplicado sem --force deveria falhar")
	}

	// add
	srcDir := filepath.Join(tmp, "beta-skill")
	if err := os.MkdirAll(filepath.Join(srcDir, "scripts"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "SKILL.md"), []byte("---\nname: beta-skill\ndescription: Segunda skill\n---\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(srcDir, "scripts", "run.sh"), []byte("#!/bin/sh\necho hi\n"), 0755); err != nil {
		t.Fatal(err)
	}
	resetFlags()
	if _, err := execCmd("skills", "add", srcDir); err != nil {
		t.Fatalf("skills add falhou: %v", err)
	}

	// list texto
	resetFlags()
	textOut, err := execCmd("skills", "list")
	if err != nil {
		t.Fatalf("skills list texto falhou: %v", err)
	}
	if !strings.Contains(textOut, "alpha-skill") || !strings.Contains(textOut, "beta-skill") || !strings.Contains(textOut, "scripts/") {
		t.Errorf("saída de list texto inesperada:\n%s", textOut)
	}

	// list --json
	resetFlags()
	jsonOut, err := execCmd("skills", "list", "--json")
	if err != nil {
		t.Fatalf("skills list --json falhou: %v", err)
	}
	var res struct {
		Status output.State        `json:"status"`
		Count  int                 `json:"count"`
		Data   []skills.SkillEntry `json:"data"`
	}
	if err := json.Unmarshal([]byte(jsonOut), &res); err != nil {
		t.Fatalf("JSON inválido: %v\nsaída: %s", err, jsonOut)
	}
	if res.Status != output.StateSuccess || res.Count != 2 || len(res.Data) != 2 {
		t.Fatalf("resultado JSON inesperado: %+v", res)
	}

	// remove
	resetFlags()
	if _, err := execCmd("skills", "remove", "alpha-skill"); err != nil {
		t.Fatalf("skills remove falhou: %v", err)
	}

	// remove inexistente
	resetFlags()
	if _, err := execCmd("skills", "remove", "alpha-skill"); err == nil {
		t.Fatal("skills remove inexistente deveria falhar")
	}

	// install global em claude e gemini (-> antigravity)
	skillsInstallAgents = nil
	skillsInstallSkills = nil
	skillsInstallScope = "global"
	skillsInstallPath = "."
	skillsInstallForce = false
	skillsInstallNoGitignore = false
	skillsSyncScope = "global"
	skillsSyncPath = "."
	skillsSyncForce = false
	skillsUninstallAgents = nil
	skillsUninstallScope = "global"
	skillsUninstallPath = "."
	t.Cleanup(func() {
		skillsInstallAgents = nil
		skillsInstallSkills = nil
		skillsUninstallAgents = nil
	})

	resetFlags()
	if _, err := execCmd("skills", "install", "--agent", "gemini", "--agent", "claude", "--skill", "beta-skill"); err != nil {
		t.Fatalf("skills install falhou: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".gemini", "antigravity", "skills", "beta-skill", "SKILL.md")); err != nil {
		t.Fatalf("skill não instalada no antigravity via alias gemini: %v", err)
	}

	// list deve indicar onde está instalada
	resetFlags()
	listInstalledOut, err := execCmd("skills", "list")
	if err != nil {
		t.Fatalf("skills list após install falhou: %v", err)
	}
	if !strings.Contains(listInstalledOut, "antigravity:global") || !strings.Contains(listInstalledOut, "claude:global") {
		t.Errorf("list deveria indicar instalações globais:\n%s", listInstalledOut)
	}

	// sync
	resetFlags()
	if _, err := execCmd("skills", "sync"); err != nil {
		t.Fatalf("skills sync falhou: %v", err)
	}

	// uninstall
	resetFlags()
	if _, err := execCmd("skills", "uninstall", "beta-skill", "--agent", "claude"); err != nil {
		t.Fatalf("skills uninstall falhou: %v", err)
	}
	if _, err := os.Stat(filepath.Join(tmp, ".claude", "skills", "beta-skill")); !os.IsNotExist(err) {
		t.Fatal("beta-skill deveria ter sido removida de claude")
	}

	// export & import --json
	skillsExportSkills = nil
	skillsExportForce = false
	skillsImportSkills = nil
	skillsImportForce = false
	t.Cleanup(func() {
		skillsExportSkills = nil
		skillsImportSkills = nil
	})
	zipPath := filepath.Join(tmp, "skills-cli.zip")
	resetFlags()
	expJSON, err := execCmd("skills", "export", zipPath, "--json")
	if err != nil {
		t.Fatalf("skills export --json falhou: %v", err)
	}
	var expRes struct {
		Status output.State         `json:"status"`
		Data   skills.ArchiveResult `json:"data"`
	}
	if err := json.Unmarshal([]byte(expJSON), &expRes); err != nil {
		t.Fatalf("JSON de export inválido: %v\n%s", err, expJSON)
	}
	if expRes.Status != output.StateSuccess || len(expRes.Data.Skills) != 1 {
		t.Fatalf("resultado de export inesperado: %+v", expRes)
	}

	resetFlags()
	impJSON, err := execCmd("skills", "import", zipPath, "--force", "--json")
	if err != nil {
		t.Fatalf("skills import --force --json falhou: %v", err)
	}
	var impRes struct {
		Status output.State         `json:"status"`
		Data   skills.ArchiveResult `json:"data"`
	}
	if err := json.Unmarshal([]byte(impJSON), &impRes); err != nil {
		t.Fatalf("JSON de import inválido: %v\n%s", err, impJSON)
	}
	if impRes.Status != output.StateSuccess || len(impRes.Data.Skills) != 1 {
		t.Fatalf("resultado de import inesperado: %+v", impRes)
	}
}
