---
n: 0001
slug: loot-check-base
title: Tarefas — Loot Check Base
status: planned
spec: specs/0001 — Discovery Loot Check.md
design: design/0001 — Design Loot Check Base.md
date: 2026-11-27
---

# Tarefas 0001 — Loot Check Base

> Cada tarefa ≤ 1 dia, referencia FR/AC/ADR. Spec [[0001 — Discovery Loot Check]]
> (approved) e design [[0001 — Design Loot Check Base]] são pré-requisito.

## Fase 0 — Setup

- [ ] **T-0.1** — Esqueleto do projeto: Go module, `embed.FS`, build esbuild da
  UI, diretório de fixtures. _(sem FR; infra)_
- [ ] **T-0.2** — Schema SQLite: `sweep`, `sweep_item`, `priced_item`,
  `weights_profile`, `calibration`, `quote`. _(FR-5, FR-6; contrato ADR-2)_
- [ ] **T-0.3** — CI: lint, testes, cross-compile linux/windows/darwin.
  _(sem FR; infra)_

## Fase 1 — Auth e stash

- [ ] **T-1.1** — Cliente OAuth PKCE + loopback `127.0.0.1:7391/callback` +
  token em arquivo criptografado. _(FR-1, AC-1; ADR-4)_
  ⚠️ blocker: app registrado no GGG (docs: sem novas aplicações)
- [ ] **T-1.2** — Refresh automático (10 h/7 d) + fluxo de re-auth `AUTH_REQUIRED`.
  _(FR-1, E-3; ADR-4)_
- [ ] **T-1.3** — Sync de stash: leitura de abas/itens + polling 60 s.
  _(FR-2; ADR-3 bucket stash)_
- [ ] **T-1.4** — Fixtures das APIs (stash, trade search/fetch, ninja) + mocks.
  _(infra de teste p/ FR-2, FR-3)_

## Fase 2 — Núcleo de valoração

- [ ] **T-2.1** — Motor de pesos: mods + combos, perfis (load/save/import/export).
  _(FR-5, AC-5)_
- [ ] **T-2.2** — Pesos default curados (seed) p/ rares e uniques. _(FR-5)_
- [ ] **T-2.3** — Motor de veredito: `PEGAR|VERIFICAR|IGNORAR` + confiança +
  razões + range. _(FR-4, AC-2, AC-4)_
- [ ] **T-2.4** — Cliente trade com rate limiter adaptativo por headers +
  fallback estático + backoff. _(NFR-2, NFR-5; ADR-3)_
- [ ] **T-2.5** — Cliente poe.ninja p/ uniques com rolagem. _(FR-3c, AC-8)_
- [ ] **T-2.6** — Camada de calibração (score → banda) + flags de divergência
  `barato demais / caro demais`. _(FR-10, AC-9; ADR-5)_

## Fase 3 — Sweep

- [ ] **T-3.1** — Fila sequencial persistida + ação "Precificar esta aba"
  (skip de `priced_item`). _(FR-6, AC-6, R-2; ADR-2)_
- [ ] **T-3.2** — Progresso do sweep + re-price explícito. _(FR-6, AC-6)_
- [ ] **T-3.3** — Comportamento offline/cache TTL (10/30/60 s) + veredito sem
  valor. _(NFR-2, AC-3, AC-10; Q-12/Q-13)_

## Fase 4 — UI

- [ ] **T-4.1** — Servidor localhost + endpoints REST. _(FR-9, FR-8)_
- [ ] **T-4.2** — Grid espelho do stash + painel de valores à direita.
  _(FR-8, AC-7)_
- [ ] **T-4.3** — UI de pesos/combos + vista de divergência. _(FR-5, FR-10)_
- [ ] **T-4.4** — i18n PT-BR/EN. _(NFR-4)_

## Fase 5 — Release

- [ ] **T-5.1** — README/docs finais + `status: implemented` na spec. _(DoD)_

## Progresso

- [ ] Fase 0 · [ ] Fase 1 · [ ] Fase 2 · [ ] Fase 3 · [ ] Fase 4 · [ ] Fase 5

## Registro

| Data | Tarefa | Nota |
|---|---|---|
| 2026-11-27 | — | plano criado | |
