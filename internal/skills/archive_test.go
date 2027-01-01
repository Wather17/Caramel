package skills

import (
	"archive/zip"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestExportAndImportZipRoundTripAndFilter(t *testing.T) {
	tmp := t.TempDir()
	srcReg := NewRegistry(filepath.Join(tmp, "src-skills"))
	dstReg := NewRegistry(filepath.Join(tmp, "dst-skills"))

	// Cria duas skills (uma com script executável).
	alphaSrc := filepath.Join(tmp, "alpha-skill")
	if err := os.MkdirAll(filepath.Join(alphaSrc, "scripts"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alphaSrc, SkillFileName), []byte("---\nname: alpha-skill\ndescription: Alpha\n---\n# Alpha\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(alphaSrc, "scripts", "run.sh"), []byte("#!/bin/sh\necho alpha\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if _, err := srcReg.Add(alphaSrc, "", false); err != nil {
		t.Fatal(err)
	}
	if _, err := srcReg.Create("beta-skill", "Beta", false); err != nil {
		t.Fatal(err)
	}

	zipPath := filepath.Join(tmp, "skills-backup.zip")
	expRes, err := srcReg.ExportZip(zipPath, nil, false)
	if err != nil {
		t.Fatalf("ExportZip falhou: %v", err)
	}
	if len(expRes.Skills) != 2 {
		t.Fatalf("esperado 2 skills exportadas, obteve %v", expRes.Skills)
	}

	// Sobrescrever zip sem --force deve falhar.
	if _, err := srcReg.ExportZip(zipPath, nil, false); err == nil {
		t.Fatal("ExportZip deveria falhar sem --force quando o arquivo já existe")
	}

	// Importa apenas alpha-skill com filtro.
	impRes, err := dstReg.ImportZip(zipPath, []string{"alpha-skill"}, false)
	if err != nil {
		t.Fatalf("ImportZip filtrado falhou: %v", err)
	}
	if len(impRes.Skills) != 1 || impRes.Skills[0] != "alpha-skill" {
		t.Fatalf("esperado importar apenas alpha-skill, obteve %v", impRes.Skills)
	}

	scriptDst := filepath.Join(dstReg.SkillDir("alpha-skill"), "scripts", "run.sh")
	info, err := os.Stat(scriptDst)
	if err != nil {
		t.Fatalf("script não restaurado: %v", err)
	}
	if runtime.GOOS != "windows" && info.Mode()&0111 == 0 {
		t.Errorf("bit executável perdido após round-trip zip: %v", info.Mode())
	}

	// Importar novamente sem --force deve falhar antes de gravar beta-skill (sem estado parcial).
	if _, err := dstReg.ImportZip(zipPath, nil, false); err == nil {
		t.Fatal("ImportZip deveria falhar sem --force quando alpha-skill já existe")
	}
	if _, err := os.Stat(dstReg.SkillDir("beta-skill")); !os.IsNotExist(err) {
		t.Fatal("beta-skill não deveria ter sido extraída quando houve conflito sem --force")
	}

	// Importar com --force substitui e importa ambas.
	impAll, err := dstReg.ImportZip(zipPath, nil, true)
	if err != nil {
		t.Fatalf("ImportZip com --force falhou: %v", err)
	}
	if len(impAll.Skills) != 2 {
		t.Fatalf("esperado 2 skills importadas com --force, obteve %v", impAll.Skills)
	}
}

func TestImportZipRejectsZipSlip(t *testing.T) {
	cases := []string{
		"../evil/SKILL.md",
		"/etc/passwd",
		"safe/../../evil/SKILL.md",
	}
	for _, badEntry := range cases {
		t.Run(badEntry, func(t *testing.T) {
			tmp := t.TempDir()
			zipPath := filepath.Join(tmp, "evil.zip")
			f, err := os.Create(zipPath)
			if err != nil {
				t.Fatal(err)
			}
			zw := zip.NewWriter(f)
			w, err := zw.Create(badEntry)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write([]byte("evil")); err != nil {
				t.Fatal(err)
			}
			if err := zw.Close(); err != nil {
				t.Fatal(err)
			}
			if err := f.Close(); err != nil {
				t.Fatal(err)
			}

			reg := NewRegistry(filepath.Join(tmp, "skills"))
			if _, err := reg.ImportZip(zipPath, nil, false); err == nil || !strings.Contains(err.Error(), "Zip Slip") {
				t.Fatalf("esperado erro de Zip Slip para %q, obteve: %v", badEntry, err)
			}
		})
	}
}
