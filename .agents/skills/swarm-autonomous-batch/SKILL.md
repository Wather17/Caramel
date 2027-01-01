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

Execute a etapa **Preparação do Lote** de `autonomous-batch` (§2) preservando o checkout de origem, sincronizando as issues em worktree temporário de coordenação sobre `origin/main` e consultando `gh pr list --state all` para detectar trabalho existente ou retomada.

## 3. Triagem e Clustering de Issues

Classifique as issues e verifique retomada conforme `autonomous-batch` (§3) e o Gate de Prontidão de `refine-issues` (§4), respeitando eventual **escopo delimitado** informado pelo usuário (`autonomous-batch` §1) e imprimindo os clusters planejados antes de spawnar workers.

Antes de spawnar workers, agrupe as issues `status:ready` em **clusters** ordenados pela mesma precedência de `autonomous-batch` (§3: prioridade mais alta presente no cluster → menor risco/escopo → criação mais antiga):

1. **Clusters unitários (`[#X]`):** issues independentes, sem dependências abertas e sem interseção relevante de arquivos, símbolos ou contratos com outras issues prontas da mesma onda.
2. **Clusters sequenciais (`[#A -> #B -> ...]`):** agrupe no **mesmo cluster** (atribuído ao **mesmo worker**) todas as issues prontas que:
   - Possuam dependência explícita entre si (`Dependências` / `Bloqueia`); ou
   - Alterem os mesmos arquivos, pacotes ou interfaces centrais e possam conflitar se rodarem em paralelo.

## 4. Claim, Isolamento e Briefing Contratual

Para cada cluster despachado até o limite de workers ativos (padrão `3`):

1. **Claim prévio:** registre a reivindicação trocando `status:ready` por `status:in-progress` (ou comentário no GitHub, conforme `autonomous-batch` §3) na primeira issue do cluster antes de criar o worker.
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
  3. Valide testes, lint/vet e build aplicáveis (respeitando `AGENTS.md` §5: nunca declare sucesso diante de `exit code != 0` sem diagnóstico e reporte validações impedidas pelo ambiente como `NOT RUN`), revise o diff e a guarda de privacidade (`AGENTS.md` §2, sem secrets nem dados sensíveis no retorno), faça push e abra o PR para `main` com `Resolves #<n1>`. Se a sandbox bloquear escrita no `.git` compartilhado ou acesso de rede/`gh`, conclua implementação, validação local e revisão no worktree e retorne `STATUS: PREPARED_LOCAL` com resumo do PR para o Controller commitar, fazer push e abrir o PR.
- **Fronteira de arquivos:** <arquivos esperados e restrições de outros workers ativos>.
- **Formato obrigatório de retorno:**
  - `STATUS`: `PR_READY` | `PREPARED_LOCAL` | `BLOCKED` | `NEEDS_REFINEMENT` | `CONFLICT`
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

**Política de modelo para workers:** por padrão, herde o modelo do Controller. Se o usuário solicitar um modelo nominal ou nível de raciocínio que não esteja exposto pelo harness de subagentes, nunca degrade silenciosamente nem trave a delegação sem aviso — registre a indisponibilidade e herde o modelo do Controller (quando compatível com a restrição do usuário) ou peça confirmação antes de substituir.

## 6. Gate Serializado e Continuidade de Clusters (Controller)

Quando um worker retornar `PREPARED_LOCAL`, o Controller audita o worktree (diff, escopo, guarda de privacidade de `AGENTS.md` §2 e validações/itens `NOT RUN`), executa commit, push e abre o PR com `Resolves #<numero>` antes de prosseguir para os passos abaixo.

Quando o PR estiver aberto (`PR_READY` ou após handoff de `PREPARED_LOCAL`):

1. Valide todos os **Gates de Integração** definidos em `autonomous-batch` (§5: critérios de aceite, testes locais reportados, diff/secrets e guarda de privacidade de `AGENTS.md` §2, documentação `project-docs`, ausência de conflitos/comentários pendentes e **Política de CI e Bootstrap**). O **Controller** é o único responsável por classificar o estado da CI (`PASSED`, `PENDING`, `FAILED`, `NOT_CONFIGURED`, `NOT_APPLICABLE` ou `UNAVAILABLE`) contra a base atualizada e o `HEAD` exato antes de cada merge — inclusive para PRs preparados durante bootstrap; workers não têm permissão de integrar. Em bloqueio localizado, continue os demais clusters elegíveis. Em caso de vazamento já publicado, recuse o merge sem reproduzir o dado sensível e isole apenas o PR afetado conforme `AGENTS.md` §2.
2. Se outro PR do lote avançou `main` e causou desatualização ou conflito, atualize o PR (`gh pr update-branch`) ou instrua o próprio worker a fazer rebase sobre `origin/main`, revalidar e reenviar antes do merge.
3. Estando tudo verde, execute o merge conforme `autonomous-batch` (§5, com `--match-head-commit <SHA-validado> --delete-branch`), confirme o fechamento da issue, remova `status:in-progress` (e eventual `status:ready` residual) da issue fechada e rode `git fetch --prune origin`. Notifique e libere imediatamente workers que aguardavam essa dependência (espera por serialização de merge não caracteriza stall).
4. **Se o cluster do worker tiver próxima issue (`#B`):**
   - Faça o claim de `#B` no GitHub trocando `status:ready` por `status:in-progress`.
   - Instrua o **mesmo worker** a atualizar seu worktree para a nova `origin/main` (`git fetch --prune origin && git switch -c issue/<B>-<slug> origin/main`) e executar `#B` seguindo o mesmo contrato.
5. **Se o cluster terminou:** aplique a limpeza segura de `autonomous-batch` (§5) ao worktree/branch do worker (ou encerre o membro do swarm após confirmar estado limpo) e despache o próximo cluster `status:ready` disponível.

## 7. Bloqueios, Falhas e Encerramento

- Se um worker retornar `BLOCKED` ou `NEEDS_REFINEMENT`, registre a menor pergunta objetiva e atualize o label da issue (`status:blocked` ou `status:needs-refinement`). Se outras issues do mesmo cluster dependerem dela, marque-as como bloqueadas também; caso contrário, libere o slot para o próximo cluster independente.
- Ao final do lote, remova o worktree temporário de coordenação mantendo o checkout de origem intacto, e reporte objetivamente: issues mergeadas (com PRs), issues bloqueadas/para refinamento e eventuais falhas de CI ou infraestrutura.
