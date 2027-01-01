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
- O lote deve continuar até não haver mais issues prontas.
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

Classifique cada issue:

- `status:ready`: contrato completo, sem bloqueios e com critérios verificáveis.
- `status:needs-refinement`: faltam contexto, decisão ou critério de aceite.
- `status:blocked`: depende de outra issue, acesso, decisão ou recurso indisponível.
- `status:in-progress`: verifique a reivindicação e aplique as regras de retomada.

Uma issue sem label de estado pode ser considerada pronta somente se passar o gate da skill `refine-issues`.

Ordene issues prontas por:

1. Dependências satisfeitas.
2. `priority:critical`, `priority:high`, `priority:medium`, `priority:low`.
3. Menor risco e menor escopo.
4. Data de criação mais antiga.

### Trabalho existente e retomada

Antes de reivindicar, criar uma branch ou abrir um PR:

1. Releia a issue no GitHub, incluindo comentários de reivindicação. Procure PRs associados, inclusive rascunhos e PRs já integrados. Confira os vínculos com a issue, o corpo dos PRs e branches compatíveis com `issue/<numero>-*`. Use `gh pr list --state all` na busca.
2. Compare com branches locais e remotas e com `git worktree list --porcelain`. Se o PR já foi integrado, consulte o estado da issue, registre qualquer discrepância e siga a fila.
3. Retome uma branch existente quando registros do lote ou orientação explícita do usuário confirmarem a posse, e o worktree estiver livre para uso. Se houver PR, reutilize-o. Confira base, diff, estado da CI para o HEAD, conflitos, revisões e comentários pendentes para continuar da etapa alcançada.
4. Se outra sessão estiver ativa ou a posse for incerta, preserve o checkout, a branch e o PR e siga para a próxima issue. A reivindicação pode estar registrada em comentário ou PR mesmo quando o repositório usa apenas labels de tipo.
5. Para trabalho novo, registre a reivindicação com `status:in-progress` ou um comentário no GitHub. Crie a branch no próprio worktree da issue com `git worktree add -b issue/<numero>-<slug> <diretório> origin/main`.

## 4. Execução de Cada Issue

Para a issue escolhida:

1. Leia corpo, comentários, dependências e critérios de aceite.
2. Verifique no repositório se os arquivos e símbolos descritos existem.
3. Consulte o histórico antes de decidir uma alteração relevante.
4. Trabalhe na branch e no worktree decididos na etapa de reivindicação ou retomada.
5. Implemente somente o escopo da issue.
6. Adicione testes para sucesso, erro e bordas relevantes.
7. Execute os comandos de validação da issue e os padrões do projeto.
8. Revise o diff e os secrets antes de commitar. Aplique o filtro de `project-docs` e inclua no mesmo PR a documentação pertinente.
9. Faça commits pequenos e descritivos.
10. Faça push e abra o PR para `main` contendo `Resolves #<numero>` quando ainda não houver um PR. Se estiver retomando, faça push para atualizar o PR existente.

Não agrupe issues diferentes no mesmo PR. Se a implementação revelar trabalho adicional, registre uma nova issue e mantenha a atual limitada ao contrato aprovado.

## 5. Gates de Integração

O merge automático só é permitido quando todos os gates forem verdadeiros:

- Critérios de aceite atendidos.
- Testes, formatação, lint/vet e build locais aplicáveis passaram.
- Diff revisado e limitado ao escopo.
- PR sem conflitos.
- CI verde, verificada com `gh pr checks --watch`.
- Nenhuma revisão ou comentário pendente que exija mudança.

Com todos os gates atendidos, execute `gh pr merge <PR> --merge --match-head-commit <SHA-validado>` e confirme o fechamento da issue. Atualize `origin/main` com `git fetch --prune origin` para a próxima issue.

Remova apenas worktrees e branches locais criados pelo lote. Verifique o estado limpo do worktree (índice, arquivos e itens não rastreados), confirme a integração do HEAD e use `git worktree remove <diretório>` e `git branch -d <branch>`, sem forçar a limpeza. Faça a limpeza a partir de um worktree controlado pelo lote ou consulte o repositório sem alternar o checkout de origem.

## 6. Bloqueios e Falhas

Se a issue estiver incompleta, registre a menor pergunta necessária e marque `status:needs-refinement` ou `status:blocked`. Continue para a próxima issue pronta.

Se um teste falhar por causa da implementação, corrija o código. Se a falha for preexistente ou externa ao escopo, confirme com histórico/testes, documente no PR e bloqueie apenas essa issue quando necessário.

Se houver conflito com alterações do usuário, não faça stash, reset ou checkout destrutivo. Preserve o worktree e peça orientação.

## 7. Encerramento do Lote

Continue até que não existam issues `status:ready`. Ao final, reporte de forma objetiva:

- Issues implementadas e PRs mergeados.
- Issues bloqueadas e o motivo exato.
- Issues que precisam de refinamento.
- Falhas de infraestrutura ou CI ainda pendentes.

Não declare o lote concluído enquanto houver uma issue pronta que possa ser executada com segurança.
