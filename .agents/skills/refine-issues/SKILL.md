---
name: refine-issues
description: Refina ideias brutas, bugs e demandas técnicas em issues autossuficientes com critérios de aceite verificáveis. Use quando o usuário trouxer uma ideia vaga, ao auditar o código em busca de problemas ou ao preparar issues para execução autônoma.
---

# Skill: Refinamento de Issues Autossuficientes

Esta skill transforma ideias brutas, bugs encontrados e demandas técnicas em issues prontas para execução autônoma. Ela também pode ser usada para auditar o repositório e separar problemas em tarefas atômicas.

## 1.1. Contrato no Modo Plan

Quando esta skill for usada dentro do modo plan, o objetivo da execução é refinar e planejar a issue, não implementar a mudança descrita nela. Nesse contexto:

- A execução do agente consiste em investigar o repositório e o histórico, eliminar ambiguidades essenciais, definir escopo e não-escopo, preencher a issue e deixá-la pronta para um executor posterior.
- Pesquisa no repositório e rascunhos/artefatos locais são permitidos antes da aprovação, mas **mutações remotas no GitHub** (`gh issue create`, `gh issue edit`, criação de labels) podem ocorrer somente depois de obter consenso, aprovação explícita do plano e aprovação no gate de prontidão da seção 4. Responder perguntas de alinhamento não substitui a aprovação do plano.
- Se o plano incluir pontos de revisão (*User Review Required*), declare explicitamente o default assumido caso o usuário aprove o documento sem ressalvas, ou bloqueie a publicação até confirmação explícita — nunca publique com decisões ambíguas.
- O plano de implementação da seção 8 é o plano do trabalho futuro; ele não autoriza alterar código de produção, testes ou configuração durante o refinamento.
- O resultado esperado é uma issue autossuficiente com estado `status:ready`, `status:needs-refinement` ou `status:blocked`, conforme o gate da seção 4.
- Não trate a permanência no modo plan como motivo para executar a implementação. Se o usuário mudar explicitamente o objetivo para implementação, encerre o fluxo de refinamento e siga o fluxo de implementação apropriado.

## 1. Quando Usar

Use esta skill quando:

- O usuário apresentar uma ideia, feature ou correção ainda vaga.
- Uma auditoria encontrar bugs, riscos, gargalos ou dívida técnica.
- Uma issue existente não tiver contexto suficiente para execução sem perguntas.

Não implemente código durante o refinamento, salvo se o usuário delegar explicitamente essa função. O resultado principal desta skill é uma especificação pronta e verificável.

## 2. Investigação Antes da Escrita

Antes de fazer perguntas ou propor uma solução:

1. Leia o código, testes e configuração relacionados.
2. Consulte o histórico com `git log`, `git blame` ou commits relevantes.
3. Procure padrões existentes e soluções semelhantes no repositório.
4. Identifique dependências, efeitos colaterais e limites de compatibilidade.
5. Separe fatos observados de hipóteses e decisões ainda abertas.

Não invente arquivos, símbolos, comandos ou causas. Quando o caminho exato não puder ser confirmado, registre isso como uma investigação necessária.

## 3. Perguntas de Prontidão

Faça perguntas curtas e desafiadoras somente sobre decisões que mudam a implementação. Agrupe decisões independentes em uma única rodada sempre que a ferramenta permitir (reservando rodadas adicionais apenas para decisões dependentes) e apresente sempre uma **opção recomendada** com justificativa breve ancorada no código investigado:

- Qual comportamento atual reproduz o problema?
- Qual comportamento observável deve existir depois da mudança?
- Quais são os casos de erro, limites e concorrência?
- O que está explicitamente fora do escopo?
- Há impacto em compatibilidade, segurança, performance, dados ou custo externo?
- Quais dependências precisam estar prontas antes?
- Como cada critério será validado automaticamente ou manualmente?

Depois que as respostas forem obtidas, não mantenha questões abertas que alterem o comportamento. Questões residuais devem ser marcadas como bloqueio ou decisão não funcional.

## 4. Gate de Prontidão

Marque a issue como `status:ready` somente quando ela contiver contexto suficiente para outro agente executar sem nova entrevista — **mesmo quando depender de outra issue aberta da fila** (nesse caso, registre a dependência no campo `Dependências`; a execução respeitará a ordem topológica). A issue está pronta quando possui:

- Contexto e problema.
- Estado atual, evidência e reprodução para bugs.
- Comportamento esperado.
- Critérios de aceite observáveis.
- Escopo e não-escopo.
- Solução proposta e restrições.
- Localização por arquivos e símbolos.
- Passos de implementação.
- Validação com comandos e resultados esperados.
- Dependências, riscos e compatibilidade.
- Nenhuma questão aberta essencial.
- Definition of Done.

Se o gate falhar por especificação incompleta, use `status:needs-refinement`. Reserve `status:blocked` exclusivamente para bloqueios externos à fila (decisão humana pendente, acesso, credencial ou recurso indisponível), registrando o motivo objetivo e a menor pergunta necessária, sem entregar a issue ao executor.

## 5. Template Obrigatório de Issue

Use exatamente esta estrutura:

```markdown
# [Feature/Bug] Título claro e conciso

## 0. Metadados
- Tipo: Feature | Bug | Refactor | Docs
- Prioridade: critical | high | medium | low
- Escopo: [componente ou área]
- Tamanho: S | M | L
- Dependências: [issues ou "Nenhuma"]
- Bloqueia: [issues ou "Nenhuma"]
- Estado: status:ready | status:needs-refinement | status:blocked

## 1. Contexto e Problema
[Por que a mudança é necessária e qual problema técnico ou de negócio resolve.]

## 2. Comportamento Atual e Evidências
[Para bugs: reprodução, ambiente, logs e causa confirmada ou hipótese. Para features: comportamento existente e limitações.]

## 3. Comportamento Esperado
[Descrição observável, incluindo exemplos de entrada, saída e mensagens de erro quando aplicável.]

## 4. Critérios de Aceite
- [ ] Critério observável 1.
- [ ] Critério observável 2.
- [ ] Casos de erro e limites cobertos.

## 5. Escopo e Não-escopo
### Incluído
- [Mudanças que fazem parte desta issue.]

### Excluído
- [Mudanças que devem permanecer fora desta issue.]

## 6. Proposta de Solução e Restrições
[Abordagem recomendada, alternativas rejeitadas e restrições que não podem ser quebradas.]

## 7. Localização
- `caminho/arquivo.ext`: `SimboloOuFuncao`
- [Arquivos, testes, configurações e pontos de extensão afetados.]

## 8. Passo a Passo da Implementação
- [ ] Implementar [mudança concreta].
- [ ] Adicionar ou atualizar [teste concreto].
- [ ] Atualizar [documentação/configuração, se aplicável].

## 9. Validação
- Comando local: `[comando rápido/obrigatório no host]`
  - Resultado esperado: `[resultado]`
- Comando / CI: `[comando de teste/build local ou check de CI via gh pr checks --watch quando a bateria pesada for delegada à CI]`
  - Resultado esperado: `[resultado]`

## 10. Dependências, Riscos e Compatibilidade
[Dependências, riscos de regressão, segurança, performance, migração e compatibilidade.]

## 11. Decisões e Questões Abertas
- Decisões tomadas: [lista]
- Questões abertas: Nenhuma questão que altere o comportamento.

## 12. Instrução de Autonomia
> Execute a issue de ponta a ponta após confirmar os arquivos no repositório. Busque contexto no código e no histórico antes de perguntar. Não expanda o escopo silenciosamente; crie uma nova issue para problemas descobertos fora dele.

## 13. Definition of Done
- [ ] Critérios de aceite atendidos.
- [ ] Testes de sucesso, erro e borda relevantes adicionados ou atualizados.
- [ ] Formatação, testes, lint/vet e build aplicáveis passaram.
- [ ] Documentação atualizada quando necessário.
- [ ] Diff revisado sem alterações fora do escopo ou secrets.
- [ ] PR aberto para `main`, gate de CI atendido conforme a Política de CI e Bootstrap (`autonomous-batch` §5; exigências explícitas desta issue prevalecem) e merge concluído.
```

## 6. Regras por Tipo

Para um bug, não aceite a issue sem comportamento atual, reprodução e evidência. Se a causa ainda for hipótese, transforme a confirmação da causa em passo explícito e não a apresente como fato.

Para uma feature, não aceite a issue sem casos de uso, comportamento esperado, critérios de aceite e não-escopo. Diferencie necessidade do usuário de uma implementação específica.

Para QA, crie uma issue por falha independente ou por grupo que compartilhe causa e correção. Informe severidade, impacto e evidência.

## 7. Criação no GitHub

Após consenso e gate de prontidão, prefira preservar a formatação com `--body-file`:

```bash
gh issue create \
  --title "[Feature/Bug] Título" \
  --body-file /caminho/para/issue.md
```

Aplique exatamente uma label de estado (`status:ready`, `status:needs-refinement` ou `status:blocked`), `priority:*` e o label de área. Se as labels padrão (`status:ready`, `status:in-progress`, `status:blocked`, `status:needs-refinement`, `priority:critical`, `priority:high`, `priority:medium`, `priority:low`) não existirem no repositório alvo, provisione o conjunto mínimo sob demanda via `gh label create --force` (após aprovação do plano quando em `/plan`); mantenha o estado apenas no corpo como fallback somente se não houver permissão para criar labels. O corpo da issue continua sendo a especificação; comentários servem para decisões e contexto posterior.
