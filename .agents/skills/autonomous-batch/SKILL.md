---
name: autonomous-batch
description: Organiza e executa a fila de issues prontas em lotes autônomos, uma issue por branch e PR, com gates de aceite e CI antes do merge. Use ao iniciar uma sessão de trabalho para sincronizar issues do GitHub, priorizar e resolver o backlog continuamente.
---

# Skill: Execução Autônoma em Lotes

Esta skill coordena a execução contínua de issues prontas. Um lote é uma fila de trabalho; cada issue continua isolada em sua própria branch, commits e PR.

## 1. Princípios

- `main` é a branch de integração.
- O GitHub é a fonte de verdade; `issues/` é apenas um cache local.
- Uma issue por branch e por PR é o padrão.
- O lote deve continuar até não haver mais issues prontas no escopo ativo. Quando o usuário informar explicitamente uma lista ou trilha de issues (ex.: `#A..#B`), restrinja a fila estritamente a esse subconjunto e imprima a fila planejada antes de iniciar.
- Uma issue bloqueada não deve impedir as demais.
- Nenhuma mudança deve ser executada em paralelo no mesmo worktree.

## 2. Preparação do Lote

Antes de selecionar trabalho:

1. No checkout de origem, consulte `git status --short --branch` e `git worktree list --porcelain`. Preserve a branch, o HEAD, o índice e os arquivos desse checkout.
2. Execute `git fetch --prune origin` e confirme que `origin/main` está atualizado.
3. Use um diretório vazio e exclusivo do lote para criar um worktree com `git worktree add --detach <diretório> origin/main`. Rode `./scripts/sync-issues.sh` nesse worktree.
4. Se a sincronização falhar, interrompa o lote e reporte o erro. Leia todas as issues sincronizadas antes de escolher a primeira.

Use o worktree de origem para consultar o repositório e atualizar referências. Faça a sincronização, a implementação e as verificações em worktrees do lote.

## 3. Classificação

Classifique cada issue mantendo exatamente uma label `status:*` ativa:

- `status:ready`: contrato completo e verificável, sem bloqueios externos — **inclusive quando depender de outra issue aberta da fila** (registrada em `Dependências`, respeitando ordem topológica antes de iniciar).
- `status:needs-refinement`: faltam contexto, decisão ou critério de aceite.
- `status:blocked`: bloqueio externo à fila (decisão humana pendente, acesso, credencial ou recurso indisponível), nunca mera dependência entre issues da própria fila.
- `status:in-progress`: verifique a reivindicação e aplique as regras de retomada.

Uma issue sem label de estado pode ser considerada pronta somente se passar o gate da skill `refine-issues`. Se as labels `status:*` ou `priority:*` não existirem no repositório alvo, provisione-as sob demanda com `gh label create --force` quando houver permissão (sem acoplar o `agent-init` ao `gh`).

Ordene issues prontas por:

1. Dependências satisfeitas.
2. `priority:critical`, `priority:high`, `priority:medium`, `priority:low`.
3. Menor risco e menor escopo.
4. Data de criação mais antiga.

Quando uma issue existente e desbloqueada configurar a primeira CI do repositório, priorize-a respeitando dependências e prioridades explícitas. Não crie nem configure CI automaticamente fora do escopo aprovado, nem exija CI como pré-condição universal de projetos experimentais.

### Trabalho existente e retomada

Antes de reivindicar, criar uma branch ou abrir um PR:

1. Releia a issue no GitHub, incluindo comentários de reivindicação. Procure PRs associados, inclusive rascunhos e PRs já integrados. Confira os vínculos com a issue, o corpo dos PRs e branches compatíveis com `issue/<numero>-*`. Use `gh pr list --state all` na busca.
2. Compare com branches locais e remotas e com `git worktree list --porcelain`. Se o PR já foi integrado, consulte o estado da issue, registre qualquer discrepância e siga a fila.
3. Retome uma branch existente quando registros do lote ou orientação explícita do usuário confirmarem a posse, e o worktree estiver livre para uso. Se houver PR, reutilize-o. Confira base, diff, estado da CI para o HEAD, conflitos, revisões e comentários pendentes para continuar da etapa alcançada.
4. Se outra sessão estiver ativa ou a posse for incerta, preserve o checkout, a branch e o PR e siga para a próxima issue. A reivindicação pode estar registrada em comentário ou PR mesmo quando o repositório usa apenas labels de tipo.
5. Para trabalho novo, registre a reivindicação trocando `status:ready` por `status:in-progress` (`gh issue edit <numero> --remove-label status:ready --add-label status:in-progress`) ou por comentário no GitHub se não houver permissão de labels. Crie a branch no próprio worktree da issue com `git worktree add -b issue/<numero>-<slug> <diretório> origin/main`.

## 4. Execução de Cada Issue

Para a issue escolhida:

1. Leia corpo, comentários, dependências e critérios de aceite.
2. Verifique no repositório se os arquivos e símbolos descritos existem.
3. Consulte o histórico antes de decidir uma alteração relevante.
4. Trabalhe na branch e no worktree decididos na etapa de reivindicação ou retomada.
5. Implemente somente o escopo da issue.
6. Adicione testes para sucesso, erro e bordas relevantes.
7. Execute os comandos de validação da issue e os padrões do projeto, respeitando a integridade de pós-condições de `AGENTS.md` §5 (nunca declare sucesso diante de `exit code != 0` sem diagnóstico; reporte validações impedidas pelo ambiente como `NOT RUN` com o motivo).
8. Revise o diff e aplique a guarda de privacidade pré-push de `AGENTS.md` §2 (secrets, arquivos sensíveis untracked e identidade Git) antes de commitar e enviar. Aplique o filtro de `project-docs` e inclua no mesmo PR a documentação pertinente.
9. Faça commits pequenos e descritivos.
10. Faça push e abra o PR para `main` contendo `Resolves #<numero>` quando ainda não houver um PR. Se estiver retomando, faça push para atualizar o PR existente.

Não agrupe issues diferentes no mesmo PR. Se a implementação revelar trabalho adicional, registre uma nova issue e mantenha a atual limitada ao contrato aprovado.

## 5. Gates de Integração

O merge automático só é permitido quando todos os gates forem verdadeiros:

- Critérios de aceite atendidos.
- Testes, formatação, lint/vet e build locais aplicáveis passaram (ou `NOT RUN` justificado quando impedido pelo ambiente, condicionando o merge à validação efetiva).
- Diff revisado e limitado ao escopo.
- PR sem conflitos.
- Estado da CI classificado no `HEAD` exato conforme a **Política de CI e Bootstrap** abaixo (nunca usar `--admin`, desabilitar proteções, alterar permissões ou mascarar resultados).
- Nenhuma revisão ou comentário pendente que exija mudança.

### Política de CI e Bootstrap

Antes de cada merge (inclusive de PRs preparados em bootstrap), consulte: a base remota atualizada, a configuração de CI conhecida (workflows e checks externos aplicáveis), histórico/evidência durável de CI anteriormente estabelecida (runs/PRs anteriores no remoto ou nota curta em `agents:memory`), regras de proteção/rulesets da branch base e os checks/status do `HEAD` exato do PR. Ausência de `.github/workflows` ou resposta vazia de `gh pr checks`, isoladamente, **não** comprova bootstrap. Exigências explícitas de CI na issue e políticas do repositório têm sempre precedência sobre a exceção de bootstrap.

| Estado | Evidência obrigatória | Ação e condição de merge |
| :--- | :--- | :--- |
| `PASSED` | Todos os checks aplicáveis concluídos com sucesso no `HEAD` exato (`gh pr checks --watch`). | Permite merge se os demais gates forem satisfeitos. |
| `PENDING` | Checks aplicáveis em execução ou na fila. | Aguarde conclusão com `gh pr checks --watch` antes de decidir. |
| `FAILED` | Um ou mais checks aplicáveis falharam. | Corrija na branch e revalide, ou bloqueie apenas essa issue se a causa for externa ao escopo. |
| `NOT_CONFIGURED` | Bootstrap confirmado: sem workflows/CI nem checks externos aplicáveis, sem evidência histórica de CI estabelecida, sem checks obrigatórios/rulesets exigindo CI e sem requisito explícito de CI na issue. | Permite merge normal mediante demais gates e validação local aplicável. Registre no PR/relatório o estado `NOT_CONFIGURED`, evidências consultadas, comandos, resultados, SHA validado e motivo. **Nunca** apresente CI ausente como CI verde. |
| `NOT_APPLICABLE` | Não aplicabilidade dos checks para aquele PR verificável por regra documentada (ex.: filtro de path/branch) e nenhum check obrigatório ou requisito explícito exige o check. | Permite merge se demais gates forem satisfeitos; registre a regra e a evidência no PR. |
| `UNAVAILABLE` | API indisponível, permissão insuficiente, check obrigatório omitido, ausência inesperada após CI estabelecida ou evidência inconclusiva. | Investigue e **bloqueie a integração** até resolver; nunca trate como `NOT_CONFIGURED` nem `NOT_APPLICABLE`. |

**Regras de transição e evidência durável:**

- **Primeira CI:** o PR que introduz a primeira CI deve comprovar `PASSED` nos checks aplicáveis no próprio `HEAD` antes do merge. Se a plataforma impedir execução pré-merge, bloqueie o PR e solicite decisão explícita sem alegar sucesso.
- **Fim do bootstrap (sem retorno silencioso):** após a integração da primeira CI (ou ao detectar CI estabelecida no histórico remoto / `agents:memory`), reavalie a base antes de cada merge seguinte. Regressões, remoções de workflow ou checks ausentes inesperadamente passam a ser `UNAVAILABLE`/`FAILED`, nunca `NOT_CONFIGURED`. Ao estabelecer a primeira CI, registre evidência auditável (PR/run remoto ou nota curta em `agents:memory`). Se o estado anterior não puder ser determinado com segurança, trate como `UNAVAILABLE`.

Com todos os gates atendidos, execute `gh pr merge <PR> --merge --match-head-commit <SHA-validado>` e confirme o fechamento da issue. Em seguida, remova `status:in-progress` (e eventual `status:ready` residual) da issue fechada de forma idempotente (`gh issue edit <numero> --remove-label status:in-progress`). Atualize `origin/main` com `git fetch --prune origin` para a próxima issue.

Remova apenas worktrees e branches locais criados pelo lote. Verifique o estado limpo do worktree (índice, arquivos e itens não rastreados), confirme a integração do HEAD e use `git worktree remove <diretório>` e `git branch -d <branch>`, sem forçar a limpeza. Faça a limpeza a partir de um worktree controlado pelo lote ou consulte o repositório sem alternar o checkout de origem.

## 6. Bloqueios e Falhas

Se a issue estiver incompleta, registre a menor pergunta necessária e marque `status:needs-refinement` ou `status:blocked`. Continue para a próxima issue pronta.

Se um teste falhar por causa da implementação, corrija o código. Se a falha for preexistente ou externa ao escopo, confirme com histórico/testes, documente no PR e bloqueie apenas essa issue quando necessário.

Se houver conflito com alterações do usuário, não faça stash, reset ou checkout destrutivo. Preserve o worktree e peça orientação. Em caso de vazamento de privacidade ou segredo já publicado, siga o protocolo de contenção redacionada de `AGENTS.md` §2, isolando apenas a issue/PR afetada e seguindo issues independentes quando seguro.

## 7. Encerramento do Lote

Continue até que não existam issues `status:ready` elegíveis no escopo ativo (toda a fila ou o subconjunto explicitamente delimitado pelo usuário). Ao final, reporte de forma objetiva:

- Issues implementadas e PRs mergeados.
- Issues bloqueadas e o motivo exato.
- Issues que precisam de refinamento.
- Falhas de infraestrutura ou CI ainda pendentes.

Não declare o lote concluído enquanto houver uma issue pronta que possa ser executada com segurança.
