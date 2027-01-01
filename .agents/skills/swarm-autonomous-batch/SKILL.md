---
name: swarm-autonomous-batch
description: Coordena a execução paralela de issues prontas usando subagentes ou swarm como Controller, agrupando issues dependentes/relacionadas para o mesmo worker, isolando worktrees e serializando merges na main nos harnesses suportados. Use quando houver múltiplas issues independentes e o usuário solicitar execução em paralelo ou em swarm.
---

# Skill: Execução em Lotes com Swarm (`Controller`)

Esta skill orienta o agente **Controller** a paralelizar a fila de issues `status:ready` entre **Workers** (subagentes ou membros de swarm) sem perder isolamento de Git, atomicidade de PRs nem os gates do repositório.

## 1. Princípios

- `main` é integrada **exclusivamente pelo Controller**; nenhum worker executa `gh pr merge` nem altera `main`.
- **1 worker ativo = 1 worktree/workspace isolado.** Nunca execute dois workers editando o mesmo diretório.
- **Limite padrão de concorrência:** no máximo **3 workers simultâneos** (ajustável apenas por instrução explícita do usuário).
- **Atomicidade preservada:** mesmo quando um worker recebe um cluster com várias issues relacionadas, ele abre **uma branch e um PR por issue**.
- O arquivo de memória ativo do repositório (`AGENTS.md`, `GEMINI.md` ou `CLAUDE.md`) é obrigatório para o Controller e para todos os workers.

## 2. Preparação do Lote (Controller)

Antes de distribuir trabalho:

1. No checkout de origem, execute `git status --short --branch` e `git worktree list --porcelain`. Preserve a branch, o HEAD, o índice e os arquivos desse checkout.
2. Execute `git fetch --prune origin`.
3. Crie um worktree temporário de coordenação (`git worktree add --detach <dir-coord> origin/main`) e rode `./scripts/sync-issues.sh` nele. Se a sincronização falhar, pare e reporte o erro.
4. Leia todas as issues sincronizadas e consulte `gh pr list --state all` para detectar trabalho ativo, rascunhos ou PRs já integrados.

## 3. Triagem e Clustering de Issues

Classifique cada issue (`status:ready`, `status:needs-refinement`, `status:blocked`, `status:in-progress`) seguindo `autonomous-batch` e `refine-issues`.

Antes de spawnar workers, agrupe as issues `status:ready` em **clusters** ordenados:

1. **Clusters unitários (`[#X]`):** issues independentes, sem dependências abertas e sem interseção relevante de arquivos, símbolos ou contratos com outras issues prontas da mesma onda.
2. **Clusters sequenciais (`[#A -> #B -> ...]`):** agrupe no **mesmo cluster** (atribuído ao **mesmo worker**) todas as issues prontas que:
   - Possuam dependência explícita entre si (`Dependências` / `Bloqueia`); ou
   - Alterem os mesmos arquivos, pacotes ou interfaces centrais e possam conflitar se rodarem em paralelo.

Ordene os clusters desbloqueados por:
1. Prioridade mais alta presente no cluster (`priority:critical` > `high` > `medium` > `low`).
2. Menor risco e menor escopo.
3. Data de criação mais antiga.

## 4. Claim, Isolamento e Briefing Contratual

Para cada cluster despachado até o limite de workers ativos (padrão `3`):

1. **Claim prévio:** registre `status:in-progress` (ou comentário) no GitHub na primeira issue do cluster antes de criar o worker.
2. **Isolamento:** provisione um worktree/workspace exclusivo para o worker a partir de `origin/main` na branch `issue/<numero>-<slug>` (ou retome branch/worktree existente quando a posse for confirmada).
3. **Memória e skills acessíveis:** confirme que o arquivo de memória ativo (`AGENTS.md`, `GEMINI.md` ou `CLAUDE.md`) e as skills existem no worktree isolado (se o projeto ainda não versionar esses arquivos, copie ou inclua os caminhos absolutos e regras essenciais no briefing).
4. **Briefing Contratual Obrigatório:** subagentes começam sem histórico da conversa; envie sempre este contrato completo no prompt/brief do worker:

```markdown
### Atribuição de Worker — Cluster [#<n1>( -> #<n2>...)]
- **Issue atual:** #<n1> — <título> (execute somente esta issue primeiro).
- **Critérios de aceite e escopo:** <resumo verificável + caminho issues/<arquivo>.md ou texto da issue>.
- **Workspace exclusivo:** `<caminho absoluto do worktree>` | **Branch:** `issue/<n1>-<slug>`.
  - Trabalhe exclusivamente dentro desse diretório e dessa branch.
- **Regras obrigatórias:**
  1. Leia `<caminho do arquivo de memória ativo: AGENTS.md | GEMINI.md | CLAUDE.md>` antes de editar qualquer arquivo.
  2. Siga `autonomous-batch` (etapa de execução) e `project-docs`, com estes **overrides de worker**:
     - NÃO rode `./scripts/sync-issues.sh` nem escolha outra issue fora do cluster.
     - NÃO troque para `main` e NÃO execute `gh pr merge`.
     - Se atualizar o próprio arquivo de memória (`AGENTS.md`/`GEMINI.md`/`CLAUDE.md`), commite na branch atual junto com a entrega (sem secrets).
  3. Valide testes, lint/vet e build aplicáveis, revise o diff/secrets, faça push e abra o PR para `main` com `Resolves #<n1>`.
- **Fronteira de arquivos:** <arquivos esperados e restrições de outros workers ativos>.
- **Formato obrigatório de retorno:**
  - `STATUS`: `PR_READY` | `BLOCKED` | `NEEDS_REFINEMENT` | `CONFLICT`
  - `PR_URL`: link do PR (ou `N/A`)
  - `BRANCH`: nome da branch e `HEAD_SHA`
  - `FILES`: arquivos alterados
  - `CHECKS`: comandos executados e resultado real
  - `NOTES`: bloqueios, riscos ou novas issues sugeridas fora do escopo
```

## 5. Adaptação por Harness

Use o fluxo acima de forma agnóstica e concretize criação, isolamento e limpeza conforme o harness em execução:

| Harness | Como criar e isolar o Worker | Cuidados específicos do Harness |
| :--- | :--- | :--- |
| **Antigravity (`/swarm` ativo)** | `swarm(action="add", workspace="share"` ou `"branch"`, `name="issue-<n>"`, `brief=...)` e `plan.json` conforme `swarm_pane`. | Nunca chame `swarm` fora de sessão `/swarm`. Só execute `swarm(action="kill")` **depois** de confirmar push/PR remoto, pois `kill` apaga o workspace isolado. |
| **Antigravity (sessão padrão)** | `invoke_subagent` (`TypeName="self"`, `Workspace="share"` ou `"branch"`) ou `run_workflow` para fan-out. | Aguarde o retorno reativo sem polling em loop; em `run_workflow`, workspaces `branch`/`share` são efêmeros ao término, então o worker precisa fazer push antes de concluir. |
| **Claude Code** | Subagentes (`Agent` tool) com `isolation: "worktree"` (ou Agent Teams se o usuário iniciar team explícito). | Subagentes não herdam histórico e worktrees automáticos limpos podem ser removidos; exija push da branch antes de retornar e passe `CLAUDE.md` + `autonomous-batch` no briefing. |
| **OpenAI Codex** | Controller cria `git worktree add -b issue/<n>-<slug> <dir> origin/main` e chama `spawn_agent` fixando o diretório absoluto no briefing. | `spawn_agent` não isola worktree automaticamente; respeite `max_threads` em `.codex/config.toml` e não deixe dois workers no mesmo diretório. |
| **OpenCode** | Controller **obrigatoriamente** cria `git worktree add -b issue/<n>-<slug> <dir> origin/main` e invoca o subagente (`task` tool) fixando todas as edições e comandos nesse caminho absoluto. | Subagentes em background no OpenCode compartilham o diretório pai por padrão; nunca omita o worktree dedicado. |

## 6. Gate Serializado e Continuidade de Clusters (Controller)

Quando um worker retornar `PR_READY`:

1. Confira critérios de aceite, escopo, ausência de secrets, documentação pertinente (`project-docs`) e testes locais reportados.
2. Se outro PR do lote avançou `main` e causou desatualização ou conflito, atualize o PR (`gh pr update-branch`) ou instrua o próprio worker a fazer rebase sobre `origin/main`, revalidar e reenviar antes do merge.
3. Aguarde a CI verde com `gh pr checks <PR> --watch`.
4. Estando tudo verde e sem comentários pendentes, execute:
   ```bash
   gh pr merge <PR> --merge --match-head-commit <SHA-validado> --delete-branch
   ```
5. Confirme o fechamento da issue e execute `git fetch --prune origin`.
6. **Se o cluster do worker tiver próxima issue (`#B`):**
   - Faça o claim de `#B` no GitHub (`status:in-progress`).
   - Instrua o **mesmo worker** a atualizar seu worktree para a nova `origin/main` (`git fetch --prune origin && git switch -c issue/<B>-<slug> origin/main`) e executar `#B` seguindo o mesmo contrato.
7. **Se o cluster terminou:** remova com segurança o worktree/branch local do worker (ou encerre o membro do swarm após confirmar estado limpo) e despache o próximo cluster `status:ready` disponível.

## 7. Bloqueios, Falhas e Encerramento

- Se um worker retornar `BLOCKED` ou `NEEDS_REFINEMENT`, registre a menor pergunta objetiva e atualize o label da issue (`status:blocked` ou `status:needs-refinement`). Se outras issues do mesmo cluster dependerem dela, marque-as como bloqueadas também; caso contrário, libere o slot para o próximo cluster independente.
- Ao final do lote, remova o worktree temporário de coordenação mantendo o checkout de origem intacto, e reporte objetivamente: issues mergeadas (com PRs), issues bloqueadas/para refinamento e eventuais falhas de CI ou infraestrutura.
