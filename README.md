# Loot Check — Path of Exile

Projeto guiado por especificação (spec-driven development).

## Workflow

1. **Spec** — criar `docs/specs/NNNN-slug.md` a partir de `docs/specs/TEMPLATE.md`.
2. **Revisão** — discutir com o usuário até `status: approved`. Perguntas em aberto bloqueiam aprovação.
3. **Design** — se houver decisão de arquitetura/stack/contrato, gerar `docs/design/NNNN-slug.md` a partir de `docs/design/TEMPLATE.md`.
4. **Tarefas** — quebrar em `docs/tasks/NNNN-slug.md` a partir de `docs/tasks/TEMPLATE.md`, cada tarefa referenciando IDs de requisito (FR/NFR) e critérios de aceitação (AC).
5. **Implementar** — cada commit/PR referencia os FR/AC que satisfaz.
6. **Fechar** — marcar ACs como cumpridos, atualizar `status: implemented` e o histórico de mudanças.

## Regras

- Nenhum código de feature sem spec aprovada (`status: approved`).
- Requisitos têm IDs estável (`FR-1`, `NFR-2`, `AC-3`); nunca renomear, apenas deprecar.
- Mudança de escopo = nova linha no "Histórico de mudanças" + re-review.
- Tarefa sem FR/AC correspondente não entra no plano.
- Decisões técnicas ficam no doc de design (formato ADR curto), não no chat.

## Estrutura

```
loot-check/
├── README.md                  ← este arquivo (workflow)
├── docs/
│   ├── specs/                 ← requisitos (fonte da verdade do "quê")
│   │   ├── TEMPLATE.md
│   │   └── 0001-discovery-loot-check.md
│   ├── design/                ← arquitetura e decisões (o "como")
│   │   └── TEMPLATE.md
│   └── tasks/                 ← plano de execução (o "quando/quem")
│       └── TEMPLATE.md
└── (código aqui conforme specs aprovadas)
```

## Status possíveis de uma spec

`draft` → `in-review` → `approved` → `implemented` (+ `deprecated` se sobreviver outra spec)
