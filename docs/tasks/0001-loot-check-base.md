---
n: 0001
slug: loot-check-base
title: Tarefas — Loot Check MVP (cópia/colagem)
status: planned
spec: specs/0001 — Discovery Loot Check.md
design: design/0001 — Design Loot Check Base.md
date: 2026-11-27
---

# Tarefas 0001 — Loot Check MVP (cópia/colagem)

> Regeneradas em 2026-11-27 após aprovação do MVP por cópia/colagem (ADR-6).
> Cada tarefa ≤ 1 dia, referencia FR/AC/ADR. Fases pós-MVP (OAuth) ficam no
> fim, bloqueadas pelo registro junto ao GGG (FR-12, ADR-4).

## Fase 0 — Setup

- [x] **T-0.1** — Esqueleto: Go module, diretórios, `embed.FS`, Makefile.
  _(sem FR; infra)_
- [x] **T-0.2** — Schema SQLite: `session_item`, `verdict`, `weights_profile`,
  `calibration`, `quote`. _(FR-11, FR-5; contrato ADR-2)_
- [ ] **T-0.3** — CI: gofmt/vet/test + cross-compile linux/windows/darwin.
  _(sem FR; infra)_

## Fase 1 — Input MVP (cópia/colagem)

- [x] **T-1.1** — Parser do texto do item (Ctrl+C): raridade, nome/base, ilvl,
  mods; falha como `ITEM_UNPARSED`, nunca crash. _(FR-1, AC-1, E-2)_
- [x] **T-1.2** — Fixtures de itens reais (raro/unique/mágico/normal/garbage)
  para o parser. _(FR-1; infra de teste)_
- [x] **T-1.3** — Endpoint `POST /api/evaluate`: cola → parse → veredito.
  _(FR-1, FR-4, AC-2)_
- [x] **T-1.4** — Lista de sessão: append + total corrente. _(FR-11, AC-11)_
- [x] **T-1.5** — Quick-add: `POST /api/quick-add` + cadeia de clipboard
  (`wl-paste`→`pbpaste`→`powershell`) + `notify-send`. _(FR-13, AC-12)_
- [x] **T-1.6** — Grab X11 do atalho (combo parse, variants Caps/NumLock,
  re-grab, status). _(FR-13, FR-14; ADR-7) + `tools/xtestkey` p/ teste_

## Fase 2 — Valoração

- [ ] **T-2.1** — Motor de pesos: mods + combos, perfis (load/save/import/export).
  _(FR-5, AC-5)_
  _parcial: load/save + troca ao vivo com lock feitos (GET/POST /api/weights,
  AC-5 verificada ao vivo: score 79→99→79); pendente: import/export de perfil_
- [x] **T-2.2** — Pesos default curados (seed) para rares e uniques. _(FR-5)_
- [x] **T-2.3** — Motor de veredito: `PEGAR|VERIFICAR|IGNORAR` + confiança +
  razões + range. _(FR-4, AC-2, AC-4)_
- [x] **T-2.4** — Cliente trade + rate limiter adaptativo por headers +
  fallback estático + backoff. _(NFR-2, NFR-5; ADR-3)_
- [ ] **T-2.5** — Uniques: poe.ninja ⚠️ (API 404 em 2026-11-27 — investigar)
  com fallback para trade API. _(FR-3c, AC-8)_
  _parcial: trade API precifica uniques em chaos ✓; pendente: conversão
  divine→chaos (Headhunter sai em divine) e ninja_
- [x] **T-2.6** — Camada de calibração + flags `barato demais / caro demais`.
  _(FR-10, AC-9; ADR-5)_

## Fase 3 — Cache/offline

- [ ] **T-3.1** — TTLs (ninja 10 min / comparáveis 30 min) + offline = veredito
  sem valor. _(NFR-2, AC-3, AC-10; Q-12/Q-13)_

## Fase 4 — UI

- [x] **T-4.1** — Servidor localhost + endpoints REST. _(FR-9)_
- [x] **T-4.2** — UI: campo de colagem + painel de veredito/valores + lista de
  sessão. _(FR-8 MVP, AC-11)_
- [ ] **T-4.3** — UI de pesos/combos + vista de divergência. _(FR-5, FR-10)_
  _parcial: clique no item da sessão abre os mods com peso atual + edição
  inline (padrão derivado do mod quando não existe); pendente: UI de combos,
  limiares e vista de divergência_
- [ ] **T-4.4** — i18n PT-BR/EN. _(NFR-4)_
- [x] **T-4.5** — UI de configuração do atalho: campo de captura de combo +
  status (ativo/em uso/indisponível). _(FR-14, AC-13)_

## Fase 5 — Pós-MVP (bloqueadas)

- [ ] **T-5.1** — OAuth PKCE + loopback `127.0.0.1:7391/callback` + token
  criptografado. _(FR-12; ADR-4) ⚠️ blocker: registro GGG pausado_
- [ ] **T-5.2** — Sync de stash + sweep de aba com fila persistida.
  _(FR-2, FR-6, AC-6; ADR-2) — pós T-5.1_
- [ ] **T-5.3** — Grid espelho do stash + painel de valores. _(FR-8, AC-7) — pós T-5.1_
- [ ] **T-5.4** — Hotkey global + escuta passiva de clipboard (Wayland:
  `wl-paste --watch`). _(v1.1; ADR-6)_

## Fase 6 — Release

- [ ] **T-6.1** — README/docs finais + `status: implemented` na spec. _(DoD)_

## Progresso

- [ ] Fase 0 · [x] Fase 1 · [ ] Fase 2 · [ ] Fase 3 · [ ] Fase 4 · [ ] Fase 5 · [ ] Fase 6
  _(fase 2: só T-2.1 e T-2.5 em aberto)_

## Registro

| Data | Tarefa | Nota |
|---|---|---|
| 2026-11-27 | — | plano criado (v1, ordem OAuth) |
| 2026-11-27 | — | regenerado p/ MVP cópia/colagem (ADR-6) |
| 2026-11-27 | T-0.1, T-1.1, T-1.2 | esqueleto + parser de texto com fixtures; `make` green |
| 2026-11-27 | T-0.2, T-1.3, T-1.4 | SQLite (5 tabelas), POST /api/evaluate, GET /api/session; motor de pesos v0 (score+combos+limites); e2e ao vivo: PEGAR 79, ITEM_UNPARSED 400 |
| 2026-11-27 | T-2.2..T-2.4, T-2.6 | trade client + limiter adaptativo (ADR-3), calibração/flags (ADR-5); 3 bugs reais pego em live: policy≠state (backoff 1h), AND de 4 T1s = 0 resultados, status filter matando busca de unique; e2e: estimate [2,23] chaos, cache 39ms |
| 2026-11-27 | T-4.1, T-4.2 | UI TS+esbuild embutida (colagem, painel de veredito à direita, sessão com total); bug: FileServer só em `/` dava 404 nos assets; sessão restaura do db após restart |
| 2026-11-28 | T-1.5, T-1.6, T-4.5 | quick-add + grab X11 in-app (ADR-7 v2) + UI do atalho; AC-12/AC-13 verificadas ao vivo via XTEST; 3 bugs reais: formato real começa com `Item Class:` (parser rejeitava), auto-repeat do X (debounce 500ms), botão do mouse no state (260 ≠ 4 → buttonMask) |
| 2026-11-28 | — | rodada de ajustes p/ uso real: magic de linha única + anotações `{...}` + ranges `(51-55)` no parser; quick-add c/ mercado de 15s (adds em rajada ficavam sem valor); busca stats-only p/ magic sem base; stat id degenerado `"#"` escolhido pelo matcher (longest-match + sem letras + decimal no `#`); notify-send também em erro; UI auto-refresh (2.5s) |
| 2026-11-28 | T-2.1 parcial, T-4.3 parcial | clique no item → mods com peso atual + edição inline (FR-5); GET/POST /api/weights com profileMu; AC-5 ao vivo (79→99→79); poll pausa enquanto edita |
| 2026-11-28 | — | polling → **SSE push** (`GET /api/events`): snapshot inicial + evento por mutação; EventSource no cliente (reconecta sozinho), atualização adiada enquanto edita peso; verificado ao vivo: snapshot + push (counts 33→34) |
| 2026-11-28 | — | **auto-copy**: quick-add envia Ctrl+C (XTEST) → só Ctrl+F no jogo (ADR-7 v3); `WaitForChange` 800ms + bloqueio `CLIPBOARD_UNCHANGED` p/ não duplicar; verificado ao vivo com o jogo rodando (copiou itens em hover reais) |
| 2026-11-29 | — | docs live do GGG revisados: registro **ainda pausado**; overlay rules confirmam auto-copy (1 leitura/keypress) e **matam a escuta passiva** (ADR-6/ADR-7 v3.1); UA obrigatório + disclaimer GGG na UI + regra de 4xx no ADR-3/ADR-4 |
