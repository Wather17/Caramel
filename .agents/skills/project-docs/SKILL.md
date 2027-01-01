---
name: project-docs
description: Documenta mudanças de uso e manutenção junto à implementação. Use ao entregar um comando, fluxo ou decisão com informação verificável que ajude a usar o projeto ou evite retrabalho.
---

# Documentação do projeto

Leia as instruções do projeto e a documentação da área. Confira no diff, no código, nos testes ou numa execução reproduzível o que merece ser registrado.

- **Uso.** Inclua pré-requisitos, um exemplo executável e o resultado esperado. Para um comando de importação, mostre uma entrada pequena e o que deve aparecer na saída.
- **Tentativa descartada.** Registre a condição em que a abordagem plausível falhou, o efeito observado e a alternativa verificada. Por exemplo, se o caminho relativo falha fora da raiz, registre em qual diretório isso acontece e o caminho que funciona.
- **Caso de borda.** Registre a entrada ou condição e o comportamento observado. Para uma fonte vazia, confirme se a importação cria um arquivo vazio, preserva o anterior ou reporta erro.
- **Decisão.** Explique o motivo que um futuro mantenedor precisa conhecer para evitar refazer a investigação. Identifique hipóteses ainda abertas como hipóteses.

Use a estrutura indicada pelo projeto. Atualize a página da área se já existir. Quando o projeto ainda não tiver local para documentação, abra `docs/` ao produzir o primeiro conteúdo concreto. Um refactor interno que mantém uso e manutenção pode terminar sem edição documental.

Antes de concluir a tarefa ou abrir o PR, verifique se a implementação deixou alguma informação que passa pelo filtro acima. Inclua a edição pertinente no mesmo PR. Ao entregar algo utilizável no chat, mostre como começar e o que observar para confirmar que funcionou.
