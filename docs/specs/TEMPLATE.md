---
n: NNNN
slug: kebab-case-do-recurso
title: Título do recurso
status: draft          # draft | in-review | approved | implemented | deprecated
author: Edu
date: YYYY-MM-DD
supersedes: null       # id de spec anterior, se houver
---

# Spec NNNN — <Título>

## 1. Problema

<Qual dor real do usuário existe hoje? Em uma frase. Por que agora?>

## 2. Contexto

<O que já existe (jogo, API, ferramentas, restrições)? Referências/link úteis?>

## 3. Objetivos

- OBJ-1: <resultado mensurável>

### Non-goals (explicitamente fora)

- NG-1: <o que NÃO faremos nesta spec e por quê>

## 4. Histórias de usuário

- **U-1** — Como <persona>, eu quero <desejo> para que <valor>.
- **U-2** — ...

## 5. Requisitos funcionais (FR)

> Cada FR é testável e tem ID estável.

- **FR-1** — <o sistema deve ...>
- **FR-2** — <o sistema deve ...>

## 6. Requisitos não funcionais (NFR)

- **NFR-1** — <performance: ex.: resposta < 2 s p95>
- **NFR-2** — <confiabilidade/limites de API/offline>
- **NFR-3** — <usabilidade/idioma/a11y>

## 7. Modelo de dados

<Entidades, campos, formatos. Exemplo em tabela ou schema JSON curto.>

| Entidade | Campo | Tipo | Obrigatório | Notas |
|---|---|---|---|---|
| ... | ... | ... | ... | ... |

## 8. Interfaces / contratos

<Como o usuário ou outro sistema se comunica com isto: CLI, API, UI, arquivo.>

- Entrada: `<formato/exemplo>`
- Saída: `<formato/exemplo>`
- Erros: `<códigos/comportamento>`

## 9. Regras de negócio e edge cases

- **R-1** — <regra>
- **E-1** — <caso-limite e comportamento esperado>: ...

## 10. Fora de escopo

- <lista curta; remetem a spec futura se necessário>

## 11. Perguntas em aberto

> Bloqueiam `approved`. Resolver e mover para "Decisões" ou remover.

- **Q-1** — <pergunta> — _resposta: ... (data)_

## 12. Critérios de aceitação (AC)

> Formato Given/When/Then, um por cenário importante. Referenciar FR.

- **AC-1** (FR-1) — **Dado** ..., **quando** ..., **então** ...
- **AC-2** (FR-2) — **Dado** ..., **quando** ..., **então** ...

## 13. Plano de testes

- Unitários: <áreas>
- Integração: <áreas>
- Manual/exploratório: <cenários>

## 14. Definição de pronto (DoD)

- [ ] Todos os AC-1..N automatizados ou verificados manualmente com evidência
- [ ] NFR-1..N medidos ou justificados
- [ ] Docs/README atualizados
- [ ] `status: implemented` + linha no histórico

## 15. Histórico de mudanças

| Data | Mudança | Autor |
|---|---|---|
| YYYY-MM-DD | Spec criada (draft) | Edu |
