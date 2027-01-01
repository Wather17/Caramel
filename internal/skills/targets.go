package skills

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Agent identifica um agente de IA suportado para instalação de skills.
type Agent string

const (
	AgentAntigravity Agent = "antigravity"
	AgentCodex       Agent = "codex"
	AgentOpenCode    Agent = "opencode"
	AgentClaude      Agent = "claude"
)

// Scope define onde as skills serão instaladas.
type Scope string

const (
	ScopeGlobal  Scope = "global"
	ScopeProject Scope = "project"
)

// SupportedAgents lista todos os agentes canônicos suportados.
var SupportedAgents = []Agent{
	AgentAntigravity,
	AgentCodex,
	AgentOpenCode,
	AgentClaude,
}

// ParseAgent normaliza nomes e aliases (ex: gemini -> antigravity) e rejeita valores desconhecidos.
func ParseAgent(raw string) (Agent, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "antigravity", "gemini":
		return AgentAntigravity, nil
	case "codex":
		return AgentCodex, nil
	case "opencode":
		return AgentOpenCode, nil
	case "claude":
		return AgentClaude, nil
	default:
		return "", fmt.Errorf("agente desconhecido %q (use: antigravity, gemini, opencode, codex ou claude)", raw)
	}
}

// ParseScope valida e normaliza o escopo de instalação (padrão: global).
func ParseScope(raw string) (Scope, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "global":
		return ScopeGlobal, nil
	case "project":
		return ScopeProject, nil
	default:
		return "", fmt.Errorf("escopo desconhecido %q (use: global ou project)", raw)
	}
}

// TargetDirFor retorna o diretório de destino de uma skill para o agente e escopo informados.
func TargetDirFor(agent Agent, scope Scope, homeDir, projectDir, skillName string) (string, error) {
	if err := ValidateName(skillName); err != nil {
		return "", err
	}
	switch scope {
	case ScopeGlobal:
		if strings.TrimSpace(homeDir) == "" {
			return "", fmt.Errorf("diretório home não informado para escopo global")
		}
		switch agent {
		case AgentAntigravity:
			return filepath.Join(homeDir, ".gemini", "antigravity", "skills", skillName), nil
		case AgentCodex:
			return filepath.Join(homeDir, ".agents", "skills", skillName), nil
		case AgentOpenCode:
			return filepath.Join(homeDir, ".config", "opencode", "skill", skillName), nil
		case AgentClaude:
			return filepath.Join(homeDir, ".claude", "skills", skillName), nil
		default:
			return "", fmt.Errorf("agente desconhecido %q", agent)
		}
	case ScopeProject:
		if strings.TrimSpace(projectDir) == "" {
			return "", fmt.Errorf("diretório do projeto não informado para escopo project")
		}
		switch agent {
		case AgentAntigravity, AgentCodex:
			return filepath.Join(projectDir, ".agents", "skills", skillName), nil
		case AgentOpenCode:
			return filepath.Join(projectDir, ".opencode", "skill", skillName), nil
		case AgentClaude:
			return filepath.Join(projectDir, ".claude", "skills", skillName), nil
		default:
			return "", fmt.Errorf("agente desconhecido %q", agent)
		}
	default:
		return "", fmt.Errorf("escopo desconhecido %q", scope)
	}
}

// GitignoreEntries retorna as entradas idempotentes para o .gitignore no escopo project.
func GitignoreEntries(agents []Agent) []string {
	seen := map[string]struct{}{
		ProjectInstallManifestFile: {},
	}
	for _, agent := range agents {
		switch agent {
		case AgentAntigravity, AgentCodex:
			seen[".agents/skills/"] = struct{}{}
		case AgentOpenCode:
			seen[".opencode/skill/"] = struct{}{}
		case AgentClaude:
			seen[".claude/skills/"] = struct{}{}
		}
	}
	entries := make([]string, 0, len(seen))
	for entry := range seen {
		entries = append(entries, entry)
	}
	sort.Strings(entries)
	return entries
}
