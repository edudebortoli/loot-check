---
n: NNNN
slug: kebab-case-do-recurso
title: Design — <Título>
status: draft          # draft | approved | superseded
date: YYYY-MM-DD
spec: docs/specs/NNNN-*.md
---

# Design NNNN — <Título>

> Só existe doc de design quando há decisão de arquitetura, stack, contrato ou trade-off.
> Spec responde "quê"; este doc responde "como" e "por quê".

## 1. Visão geral

<2-4 frases + diagrama em mermaid se ajudar.>

```mermaid
flowchart LR
  A[...] --> B[...]
```

## 2. Stack e dependências

| Camada | Escolha | Justificativa |
|---|---|---|
| Linguagem/runtime | ... | ... |
| UI/CLI | ... | ... |
| Dados/cache | ... | ... |
| Dependências-chave | ... | ... |

## 3. Contratos

<API endpoints, comandos CLI, schemas, formatos de arquivo — detalhados o suficiente para implementar sem adivinhar.>

## 4. Decisões (ADR curto)

### ADR-1: <decisão>

- **Contexto:** ...
- **Opções:** (a) ... (b) ... (c) ...
- **Escolha:** ...
- **Por quê:** ...
- **Consequências:** ...

## 5. Riscos e mitigações

| Risco | Impacto | Mitigação |
|---|---|---|
| ... | ... | ... |

## 6. Alternativas rejeitadas

- <o que não fazer e por quê — evita reabrir discussão>
