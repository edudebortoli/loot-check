---
n: 0001
slug: discovery-loot-check
title: Discovery — Loot Check para Path of Exile
type: spec
status: approved
author: Edu
date: 2026-11-26
supersedes: null
---

# Spec 0001 — Discovery: Loot Check para Path of Exile

> Spec de arranque (ver hub [[Loot Check — Spec Driven Dev]]). Q-1..Q-13 respondidas
> em 2026-11-27 (ver §11). **Aprovada** — quick-add no MVP confirmado; o atalho
> é do **próprio app** (grab, FR-13/FR-14, ADR-7 v2), não do compositor.

## 1. Problema

O jogador roda mapas, identifica itens e joga no stash. Enquanto isso, não há
uma checagem rápida e objetiva de quanto cada item do stash *pode* valer em
chaos — avaliar manualmente custa tempo e drops relevantes passam despercebidos.

## 2. Contexto

- **Path of Exile 1 apenas** (Q-2). PoE 2 fica para spec futura.
- A GGG expõe API de conta (OAuth 2.1, escopo `account:stashes`)
  e API de trade (`pathofexile.com/trade`) com rate limits próprios (Q-4).
- poe.ninja fornece preços de uniques, bulk e economia de league.
- Já existe ecossistema (Awakened PoE Trade, loot filters) — coexistimos,
  não substituímos (Q-1).
- Arquitetura escolhida (Q-8): **serviço local expondo UI web em localhost**,
  cross-platform desde o dia 1.
- Contexto de league/build em [[2026-11-22-chains-of-command-poe330]].

## 3. Objetivos

- OBJ-1: em < 5 s, o usuário obtém um veredito `PEGAR | VERIFICAR | IGNORAR`
  com valor estimado para qualquer item do stash.
- OBJ-2: zero impacto no desempenho do jogo (nada roda no processo do PoE).
- OBJ-3: uma aba do stash é precificada completa sem violar rate limit, com
  progresso visível e resultados persistidos.

### Non-goals (nesta spec)

- NG-1: substituir o loot filter (coexistimos com ele).
- NG-2: automatizar compras/vendas na trade site.
- NG-3: indicador de "potencial" (`+1 mod → 100c`) — ideia registrada,
  feature para depois; o veredito de v1 é sobre o valor **atual** do item (Q-11).
- NG-4: PoE 2 (Q-2).

## 4. Histórias de usuário

- **U-1** — Como jogador em mapping, eu quero que o app acompanhe meu stash
  e precifique os itens enquanto eu jogo, para não interromper o farm.
- **U-2** — Como jogador experiente, eu quero configurar meus pesos por mod
  (ex.: max mana = lixo) e importar/compartilhar perfis, para o veredito
  refletir meu estilo (Q-5).
- **U-3** — Como jogador em mapa lotado, eu quero que a ferramenta respeite
  rate limits e continue útil offline, para não quebrar no meio do farm.
- **U-4** — Como jogador, eu quero uma UI que espelhe o stash do jogo com os
  valores à direita, para ler sem aprender uma ferramenta nova.

## 5. Requisitos funcionais (FR)

> Congelados em 2026-11-27. FR-1 reescrito de captura manual para OAuth
> (Q-3/Q-6) antes de qualquer tarefa/commit referenciar os IDs.

- **FR-1** — Entrada de itens (MVP = cópia/colagem + quick-add): o usuário
  copia o item no jogo (Ctrl+C) e o submete ao app por (a) colagem explícita
  na UI ou (b) **atalho global** → o app **envia o Ctrl+C sozinho**
  (auto-copy, ADR-7) e lê a clipboard (FR-13), sem abrir a UI e sem o
  jogador copiar antes. Pós-MVP: escuta passiva de clipboard (v1.1) e
  sincronização OAuth (FR-12). O escopo OAuth original de FR-1 vive em FR-12.
- **FR-2** — Sincronização de stash: leitura de abas e itens via API,
  polling ~60 s enquanto o app está aberto. _(pós-MVP — depende de FR-12)_
- **FR-3** — Valoração **híbrida** (Q-9):
  - (a) Rares: pesos estáticos sobre os affixes (tier do mod, item level,
    presença de mod valioso), usando **pesos default em cache + pesos do usuário**;
  - (b) Confirmação: busca de comparáveis na trade API para os itens que o
    motor de pesos marcar como relevantes;
  - (c) Uniques: preço via poe.ninja, com a rolagem (rolls) considerada.
- **FR-4** — Veredito: `PEGAR | VERIFICAR | IGNORAR` + confiança + razões +
  valor estimado (range em chaos).
- **FR-5** — Configuração de pesos: o usuário edita pesos por mod **e por combo
  de mods** (ex.: vida + res); perfis são importáveis/exportáveis/compartilháveis;
  pesos do usuário sobrescrevem os default (Q-5). Combos: definidos pelo usuário
  + conjunto padrão curado — sem enumeração automática em v1 (ADR-5).
- **FR-6** — Sweep de aba: ação manual **"Precificar esta aba"**; fila
  respeitando rate limit com progresso; resultados **persistidos**; sweep
  posterior não re-busca itens já precificados — só novos/pendentes, ou
  re-price explícito do usuário (Q-10). _(pós-MVP — depende de FR-2)_
- **FR-7** — Histórico: os últimos N vereditos ficam registrados para revisão
  pós-mapa.
- **FR-8** — UI: MVP = campo de colagem + painel de veredito/valores à direita
  + lista de sessão + config de pesos; grid espelhando o stash do jogo fica
  **pós-MVP** com FR-12 (Q-3/Q-8).
- **FR-9** — Serviço local: backend local servindo a UI em `localhost:<porta>`,
  cross-platform (Q-8).
- **FR-10** — Divergência previsão × mercado: para cada item com estimativa,
  comparar a banda prevista (calibrada pelos pesos) com a mediana dos
  comparáveis e sinalizar `barato demais / caro demais`; a divergência alimenta
  o veredito (`VERIFICAR` + razão) e a vista de revisão — o usuário ajusta os
  pesos e o loop confirma na próxima sweep (U-2, ADR-5).
- **FR-11** — Lista de sessão (MVP): cada item colado entra numa lista de
  sessão com veredito, valor estimado e total corrente — a "stash virtual" da
  run (U-1 adaptado: valor do mapa acumulado).
- **FR-12** — Sincronização OAuth (futura, pós-MVP): conexão de conta
  `pathofexile.com` (escopo `account:stashes`), token em arquivo criptografado,
  leitura de abas + polling 60 s; herda o escopo original de FR-1 e habilita
  FR-2/FR-6/FR-8 completo. Blocker: registro de app junto ao GGG (ADR-4).
- **FR-13** — Quick-add: o **próprio app registra o atalho global** (grab de
  tecla, estilo Awakened PoE Trade); ao disparar, lê a clipboard do sistema
  (cadeia `wl-paste` → `pbpaste` → `powershell`) e roda o mesmo pipeline de
  avaliação/pilha da colagem, com feedback por notificação desktop (ADR-7).
- **FR-14** — Atalho configurável na UI: o usuário muda o combo (default
  `Ctrl+F`) num campo de captura na UI; o app **re-registra o grab na hora**
  e persiste a escolha; status (ativo / tecla em uso / indisponível) visível
  na UI. Grab X11 cobre o caso de uso — jogo em XWayland (verificado
  2026-11-28); com foco em janela Wayland nativa o combo não dispara (usar
  colagem) — v1.1 avalia o protocolo `hyprland-global-shortcuts`.

## 6. Requisitos não funcionais (NFR)

- **NFR-1** — Latência p95 do veredito < 5 s (rede saudável, cache quente).
- **NFR-2** — Respeitar rate limit da trade API; backoff exponencial em 429;
  modo offline serve cache com `fetched_at` visível e confiança reduzida.
- **NFR-3** — Não bloquear a gameplay: RAM < 300 MB, zero hooks no processo do jogo.
- **NFR-4** — Interface PT-BR e EN.
- **NFR-5** — Operação normal sem 429: orçamento ≤ 70% do limite observado
  (sweep e polling cabem nele).

## 7. Modelo de dados

| Entidade | Campo | Tipo | Obrigatório | Notas |
|---|---|---|---|---|
| Account | oauth_token, scopes, fetched_at | ... | sim | FR-1 |
| StashTab | id, name, type, items[] | ... | sim | FR-2 |
| Item | id, name, base, rarity, ilvl, mods[], tab_id | ... | sim | FR-2/FR-3 |
| WeightsProfile | name, mod_weights{}, combo_weights{}, category_thresholds, shared | ... | sim | FR-5 |
| Calibration | score → price band, samples, fitted_at, listing_discount | ... | sim | camada 2 do ADR-5 (FR-10) |
| Quote | price, currency, source (ninja/trade), fetched_at | ... | sim | cache TTL — Q-12 |
| PricedItem | item_id, estimate_low, estimate_high, priced_at, source | ... | sim | persistência do sweep (FR-6) |
| Sweep | tab_id, status, queue, started_at, finished_at | ... | sim | FR-6 |
| Verdict | item_id, decision, confidence, reasons[], estimate | ... | sim | saída de FR-4 |
| Config | active profile, league, poll interval | ... | sim | FR-5/FR-2 |

## 8. Interfaces / contratos

- Entrada (MVP): texto do item copiado no jogo — (a) campo de colagem da UI ou
  (b) atalho global → `POST /api/quick-add` lendo a clipboard (FR-13).
  Callback OAuth `http://127.0.0.1:7391/callback` + JSON da API de stash
  valem **pós-MVP (FR-12)**. _(escopo alterado 2026-11-27/28 — ver histórico)_
- Saída: `{"decision": "PEGAR|VERIFICAR|IGNORAR", "confidence": 0..1, "reasons": [...], "estimate": {"low": .., "high": .., "currency": "chaos"}, "priced_at": .., "source": "weights|trade|ninja"}`
- Erros: `AUTH_REQUIRED`, `RATE_LIMITED`, `OFFLINE_CACHE`, `ITEM_UNPARSED`.

## 9. Regras de negócio e edge cases

- **R-1** — Item sem preço na league atual → `VERIFICAR`, nunca `PEGAR` por default.
- **R-2** — Item já precificado não é re-buscado em sweep futuro; re-price só
  por ação explícita (FR-6).
- **R-3** — Perfil compartilhado é importado como cópia local — nunca edita o
  perfil de terceiros nem sobrescreve silenciosamente pesos do usuário.
- **E-1** — API fora do ar → servir cache com `fetched_at` exposto e confiança reduzida.
- **E-2** — Item não parseável → erro `ITEM_UNPARSED` com instrução, sem crash.
- **E-3** — Token expirado/sem escopo → `AUTH_REQUIRED` + fluxo de reconexão,
  polling suspenso até reconectar.

## 10. Fora de escopo

- Ver NG-1..NG-4. Trade automático, price fixing awareness, indicador de
  potencial de mods e PoE 2 ficam para specs futuras.

## 11. Decisões (Q respondidas) e pendências

- **Q-1** — _resposta: produto independente; não é overlay na trade site;
  pode reaproveitar features/abordagens do Awakened PoE Trade (2026-11-27)_
- **Q-2** — _resposta: apenas PoE 1 (2026-11-27)_
- **Q-3** — _resposta: o usuário conecta a conta; o app lê o stash via API,
  sem overlay e sem colagem (2026-11-27)_
- **Q-4** — _resposta: híbrido — poe.ninja fornece o que puder (uniques, bulk),
  trade API o resto, usando o rate limit do usuário; precificar aba inteira
  demora e está ok (2026-11-27)_
- **Q-5** — _resposta: pesos default em cache + pesos customizados pelo usuário,
  experiente pode configurar e compartilhar (2026-11-27)_
- **Q-6** — _resposta: conexão de conta; tabs privadas da própria conta são
  legíveis via `account:stashes` — fallback de "aba pública" não se aplica
  (2026-11-27)_
- **Q-7** — _resposta: threshold baseado no mercado atual, ex.: "1c–10c, com
  mais um mod iria para 100c" — em v1 apenas o valor atual; o "+1 mod" é
  feature futura (NG-3) (2026-11-27)_
- **Q-8** — _resposta: cross-platform desde o dia 1 — serviço local + UI web
  em localhost (2026-11-27)_
- **Q-9** — _resposta: híbrido — pesos estáticos dão o veredito, trade API
  confirma com comparáveis (2026-11-27)_
- **Q-10** — _resposta: ação manual "precificar esta aba"; resultados salvos;
  sweeps futuros só buscam pendentes, re-price só se o usuário pedir (2026-11-27)_
- **Q-11** — _resposta: potencial "+1 mod → 100c" fica para futuro; v1 avalia
  valor atual (2026-11-27)_

- **Q-12** — _resposta: TTL/offline conforme proposta — ninja/bulk **10 min**;
  comparáveis de trade **30 min** (cache por hash de query); polling de stash
  **60 s**; offline = cache com idade visível + confiança descontada, sem
  estimativa sem mercado (2026-11-27)_
- **Q-13** — _resposta: offline / trade API indisponível → veredito apenas com
  os pesos, **sem** valor previsto — mantém Q-12 strict; a banda calibrada só
  aparece com dados de mercado (2026-11-27)_

### Perguntas em aberto

- Nenhuma — todas as Q respondidas.

## 12. Critérios de aceitação (AC)

- **AC-1** (FR-1) — **Dado** um item válido copiado no jogo, **quando** o
  usuário cola no app, **então** o texto é parseado sem erro e o veredito é
  retornado. _(AC do fluxo OAuth: reavaliar na spec de pós-MVP com FR-12)_
- **AC-2** (FR-3, FR-4, NFR-1) — **Dado** item com cotação disponível e cache
  quente, **quando** avaliado, **então** veredito + razões + range em chaos
  aparecem em < 5 s.
- **AC-3** (FR-2, E-1) — **Dado** API indisponível, **quando** o usuário abre
  a UI, **então** valores vêm do cache com `fetched_at` e confiança reduzida.
- **AC-4** (FR-3, R-1) — **Dado** item sem cotação, **quando** avaliado,
  **então** veredito é `VERIFICAR`.
- **AC-5** (FR-5) — **Dado** peso ou combo alterado pelo usuário, **quando**
  novo item é avaliado, **então** o novo peso é aplicado.
- **AC-6** (FR-6, R-2) — **Dado** aba já precificada, **quando** o usuário roda
  sweep de novo, **então** itens precificados são reapresentados do cache e
  apenas pendentes são buscados; **e quando** pede re-price, **então** busca é
  refeita.
- **AC-7** (FR-8, pós-MVP) — **Dado** usuário conectado (FR-12), **quando**
  abre a UI, **então** vê grid de abas/itens espelhando o stash, com painel de
  valores à direita.
- **AC-11** (FR-1, FR-11) — **Dado** item colado, **quando** avaliado, **então**
  o veredito aparece **e** o item entra na lista de sessão com o total
  atualizado.
- **AC-12** (FR-13) — **Dado** item na clipboard, **quando** o atalho global é
  pressionado, **então** o item entra na pilha (sessão) com veredito, sem
  abrir a UI.
- **AC-13** (FR-14) — **Dado** atalho alterado na UI, **quando** salvo, **então**
  o app re-registra o grab: o combo antigo não dispara e o novo dispara.
- **AC-8** (FR-3c) — **Dado** um unique, **quando** avaliado, **então** preço
  vem de poe.ninja com a rolagem considerada.
- **AC-9** (FR-10) — **Dado** item cuja banda prevista diverge da mediana dos
  comparáveis além do limiar, **quando** é avaliado, **então** aparece a flag
  `barato demais` ou `caro demais` e o veredito vira `VERIFICAR` com a razão.
- **AC-10** (FR-3, Q-13) — **Dado** app offline, **quando** item é avaliado,
  **então** veredito vem só dos pesos e a resposta não tem campo de valor.

## 13. Plano de testes

- Unitários: parser de texto de item colado (FR-1, E-2), motor de pesos/veredito
  com combos (FR-3, FR-5), calibração previsão×mercado e flags (FR-10),
  regra R-2 de skip de re-busca (FR-6), validação de config/perfis.
- Integração: clientes trade/ninja com mock de 429/offline (FR-3, NFR-2, NFR-5);
  fluxo OAuth com mock (FR-1, E-3).
- Manual: fluxo completo de um mapa + sweep de aba com latência medida
  (NFR-1, OBJ-3), UI side-by-side com o stash real (AC-7).

## 14. Definição de pronto (DoD)

- [x] Q-12/Q-13 respondidas; todas as decisões com linha no histórico
- [x] FR/NFR/AC revisados e `status: approved` — quick-add no MVP confirmado (2026-11-28, mecanismo: grab in-app)
- [x] Design doc criado (OAuth, sweep queue, contrato localhost — Q-3/Q-4/Q-8)
- [x] Tarefas geradas a partir deste doc
- [ ] `status: implemented` ao final da implementação

## 15. Histórico de mudanças

| Data | Mudança | Autor |
|---|---|---|
| 2026-11-26 | Spec criada (draft, discovery) | Edu |
| 2026-11-27 | Q-1..Q-11 respondidas; FR-1 reescrito (capture → OAuth); FR-6/FR-8/FR-9, NFR-5, R-2/R-3, E-3 adicionados; status → in-review | Edu |
| 2026-11-27 | Q-12 confirmada (TTL/offline); status → approved | Edu |
| 2026-11-27 | Escopo: FR-5 estendida (combos), FR-10 (divergência previsão×mercado), Q-13 (offline sem valor); status → in-review p/ re-review | Edu |
| 2026-11-27 | Re-review concluído → approved; escopo corrigido para `account:stashes` (docs GGG) | Edu |
| 2026-11-27 | MVP = cópia/colagem: FR-1/FR-8/AC-1/AC-7 amendados, FR-11 (lista de sessão) e FR-12 (OAuth futuro) novos, FR-2/FR-6 marcados pós-MVP; status → in-review | Edu |
| 2026-11-27 | Re-review concluído → approved ("start coding") | Edu |
| 2026-11-28 | MVP + quick-add por atalho global (FR-13) e atalho configurável na UI (FR-14), AC-12/AC-13; Ctrl+F default; status → in-review | Edu |
| 2026-11-28 | Autor corrige mecanismo: atalho do **próprio app** (grab estilo Awakened), não bind do compositor — FR-13/FR-14/AC-13 reescritos (ADR-7 v2); status → approved | Edu |
| 2026-11-28 | FR-1: **auto-copy** — o atalho envia Ctrl+C (XTEST) antes de ler a clipboard; jogador só aperta Ctrl+F (ADR-7 v3, pedido do autor) | Edu |
