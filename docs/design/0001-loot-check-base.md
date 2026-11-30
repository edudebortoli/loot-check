---
n: 0001
slug: loot-check-base
title: Design — Loot Check (arquitetura base)
status: draft
date: 2026-11-27
spec: specs/0001 — Discovery Loot Check.md
---

# Design 0001 — Loot Check (arquitetura base)

> Responde "como/por quê" da spec [[0001 — Discovery Loot Check]].
> ADR-1..5 decididos em 2026-11-27 — aguarda aprovação do autor (status `draft`).

## 1. Visão geral

Serviço local em Go servindo uma UI web (stash espelhado + painel de valores)
em `localhost:<porta>`. O backend faz polling do stash via OAuth, executa
sweeps de precificação sequenciais com rate limiting por host, e avalia itens
com pesos estáticos + confirmação por comparáveis (híbrido, FR-3). Tudo
persiste em SQLite (single file, pure Go).

```mermaid
flowchart LR
  UI[UI web — espelho do stash] --> API[Servidor localhost]
  API --> SYNC[Stash sync — poll 60s]
  API --> SW[Sweep queue — worker único]
  API --> VAL[Motor de valoração]
  SW --> LIM[Limiter por host]
  LIM --> TRADE[Trade API]
  LIM --> NINJA[poe.ninja]
  VAL --> W[Pesos default + usuário]
  SYNC --> DB[(SQLite)]
  SW --> DB
  VAL --> DB
  API --> DB
```

## 2. Stack e dependências

| Camada | Escolha | Justificativa |
|---|---|---|
| Backend | Go 1.x | binário estático único, cross-compile p/ win/mac (Q-8), NFR-3, goroutines p/ fila |
| UI | TS + esbuild, assets embutidos via `embed.FS` | UI espelhando stash é o complexo; reaproveita TS; sem runtime separado |
| Dados/cache | SQLite via `modernc.org/sqlite` (pure Go, sem cgo) | build limpo em win/mac; TTLs (Q-12) e estado de sweep em tabelas |
| Contrato | HTTP + JSON em `localhost:<porta>` | Q-8; front/back desacoplados |
| HTTP client | `net/http` + `golang.org/x/time/rate` | rate limiter maduro, sem dependência pesada |

## 3. Contratos

> A definir na fase de tarefas: endpoints localhost (REST), formato do
> bundle de config de pesos. O contrato de saída do veredito já está
> congelado na spec §8; o estado de sweep no ADR-2.
> **Já definido:** `GET /api/events` — SSE (`text/event-stream`): snapshot
> inicial + um evento `data: <sessionView JSON>` por mutação da sessão
> (evaluate/quick-add/hotkey); estado completo, não delta; cliente lento
> perde evento e recebe o próximo estado inteiro (2026-11-28).

## 4. Decisões (ADR curto)

### ADR-1: Go + TS embarcado + SQLite (linguagem e runtime)

- **Contexto:** escolha de linguagem para o serviço local; autor usa TS no
  dia a dia mas considerou Go; requisito duro é cross-platform (Q-8) com
  distribuição simples e RAM < 300 MB (NFR-3).
- **Opções:** (a) TypeScript/Node; (b) Go; (c) Rust; (d) Electron + TS.
- **Escolha:** (b) Go para o backend, TS (esbuild) só para a UI embutida.
- **Por quê:** performance **não** é o argumento (o gargalo é o rate limit da
  API, I/O bound) — o argumento é distribuição: binário único sem runtime,
  `GOOS=windows/darwin` cross-compile limpo, RAM mínima, e manutenção de um
  binário só. Electron rejeitado por NFR-3. Rust rejeitado por velocidade de
  desenvolvimento sem ganho para este I/O-bound.
- **Consequências:** curva inicial em Go para o autor; UI mantém TS (skill do
  autor aproveitada onde a complexidade está).

### ADR-2: Sweep sequencial com fila persistida em SQLite (Option A)

- **Contexto:** FR-6 exige sweep manual por aba, progresso, persistência e
  re-busca só de pendentes (R-2). NFR-5 exige operar ≤ 70% do limite observado.
- **Opções:** (A) worker único sequencial com limiter; (B) worker pool de 3-4
  com limiter compartilhado; (C) sweep automático em background — já rejeitado
  por Q-10 (ação manual).
- **Escolha:** (A), com **buckets de rate limit separados por host**
  (trade ∥ ninja), e contrato SQLite estável para permitir migrar p/ (B) depois.
- **Por quê:** com o limiter como gargalo, pool não reduz wall-clock de uma
  aba (~100 itens ≈ 15–20 s em ambos); (A) é ~50 linhas sem bugs de
  concorrência e falha exatamente onde NFR-5 protege. Decisão registrada
  em 2026-11-27.
- **Consequências:** item lento/retry atrasa o resto da fila — mitigado por
  timeout por requisição; se sessões reais mostrarem estagnação, migrar p/
  (B) sem mudar R-2/FR-6 (mesmas tabelas `sweep_item`/`priced_item`).

**Estado do sweep (contrato pinado, vale para A e B):**

```sql
sweep(id, tab_id, started_at, finished_at, status)
sweep_item(sweep_id, item_id, status)   -- pending | priced | skipped | error
priced_item(item_id, estimate_low, estimate_high, source, priced_at)  -- R-2
```

"Price this tab" = enquadra itens sem linha em `priced_item`; re-price =
limpar `priced_item` da aba e re-enquadrar; progresso = contagem de statuses.

### ADR-3: Rate limiter adaptativo via headers (Side B), com fallback estático

- **Contexto:** NFR-5 (≤ 70% do limite observado) + risco de ban; GGG não
  publica o limite exato e ele pode mudar por league/IP. A trade API expõe
  headers `X-Rate-Limit*` nas respostas; poe.ninja não expõe nada.
- **Opções:** (A) bucket estático fixo por host (palpite conservador);
  (B) calibração do bucket pelos headers da resposta; (A+híbrido).
- **Escolha:** **(B) para trade** — ler os headers e calibrar o bucket na
  janela observada a cada resposta; **estático** para ninja e stash (não há
  headers); **fallback estático conservador** quando o header está ausente ou
  não parseia (fail-safe = operar *mais* lento, nunca mais rápido);
  backoff exponencial + espera de reset em 429/ban como rede de segurança
  final. Decisão registrada em 2026-11-27.
- **Por quê:** o autor apontou que se adaptar ao limite real é a melhor forma
  de não ser banido — um palpite estático só é seguro se for abaixo do limite
  verdadeiro, que não conhecemos. O risco de B (parser de formato não
  documentado) é neutralizado pelo fallback: parser quebrado ⇒ comportamento
  de A, não hammering.
- **Consequências:** formato **documentado** na seção Rate Limits dos docs GGG
  (três números separados por `:` = hits atuais / janela em s / tempo ativo
  restrito, + `Retry-After`), mas sujeito a mudança — teste com fixtures de
  respostas reais; se mudar, o sistema cai no teto estático e continua
  correto, só mais lento; logs alertam quando header e fallback divergem.
  Reforço: clients públicos OAuth compartilham rate limit entre si (ADR-4),
  então a calibração protege não só nós.
- **Verificado ao vivo (2026-11-27):** os headers reais são
  `x-rate-limit-ip` (**policy** = `max:window:ban`) e `x-rate-limit-ip-state`
  (**state** = `hits:window:restricted`). Ler o ban da policy como restricted
  armou um backoff de 1 h — bug real, corrigido; policy calibra o teto para
  ≤70% (NFR-5: search = 5/10 s ⇒ 0.35 rps calibrado), state manda o backoff.
  Limites observados: trade-search `5:10:60,15:60:300,30:300:1800`;
  trade-fetch `12:4:10,16:12:300`.
- **Docs live 2026-11-29 confirmam o desenho:** o padrão é genérico —
  `X-Rate-Limit-{$rule}` / `-State` com `rule ∈ {ip, account, client}`
  (policy = `max:period:restricted`, state = `hits:period:active`) e
  `Retry-After`. Nosso parser casa qualquer nome de regra ✓; com OAuth
  (FR-12) a regra vira `client`/`account` — **orçamento compartilhado entre
  todos os public clients**, então o teto conservador fica ainda mais
  justificado. Novo: **Invalid Requests Threshold** — 4xx demais em pouco
  tempo restringem o acesso; nosso cliente não deve retryar erros 4xx.

### ADR-4: OAuth oficial (auth-code + loopback); token em arquivo criptografado

- **Contexto:** FR-1 exige leitura do stash próprio (tabs privadas) com
  escopo `account:stashes`; E-3 define o comportamento de reconexão; o app
  precisa ser registrado no GGG (client id) — prerequisite do usuário.
- **Opções:** fluxo — (A) OAuth oficial auth-code com servidor loopback em
  `localhost:<porta>` vs (B) colar cookie `POESESSID`; storage — (i) keyring
  do OS vs (ii) arquivo criptografado vs (iii) arquivo `0600` simples.
- **Escolha:** **(A) + (ii) arquivo criptografado**. Decisão registrada em 2026-11-27.
- **Por quê:** (A) dá escopo limitado, revogação independente e falhas
  explícitas (`AUTH_REQUIRED`); (B) expõe a sessão **completa** da conta
  (blast radius), morre em logout/troca de senha e é área cinza de ToS —
  "não vale a pena" (autor). Arquivo criptografado escolhido pelo autor por
  UX igual em todas as plataformas e segurança suficiente para o threat
  model local; keyring descartado por complexidade e dependência de keyring
  ativo no Linux.
- **Consequências:** chave de criptografia derivada de identidade da máquina/usuário,
  **não** guardada junto do arquivo (migrar p/ outro PC = re-auth, aceitável);
  public client **não tem secret** — só PKCE (verificado nos docs, abaixo).
- **Verificado nos docs GGG (snapshot Wayback 2026-11-04):** nosso caso é
  **Public Client** (app desktop): só Authorization Code + **PKCE (S256)**,
  **sem client secret**, redirect URI **local** registrado em exact-match →
  **porta fixa**: `http://127.0.0.1:7391/callback` (usar `127.0.0.1`, não
  `localhost`); access token **10 h**, refresh token **7 dias** → refresh
  automático no meio, re-auth semanal obrigatória (UX do E-3); authorization
  code expira em **30 s**; scope correto: **`account:stashes`** (corrigido
  nesta rodada); User-Agent obrigatório: `OAuth {clientId}/{version} (contact: ...)`;
  o GGG exibe aviso de "authenticity unverifiable" no consent — esperado na UX;
  tokens de public clients **compartilham rate limit** entre todos os clients
  públicos (reforça ADR-3); usuário pode revogar em profile → applications.
- **Blocker:** o GGG está **sem novas aplicações** ("unable to process new
  applications") — checar "Manage applications" no perfil;
  sem app registrado, FR-1 espera o GGG reabrir.
  _(re-checado ao vivo 2026-11-29: **ainda pausado**)_
- **Formato exigido de User-Agent** (docs live): `OAuth {clientId}/{version}
  (contact: {contact})` em toda chamada autenticada — implementar em T-5.1.
- **Escopo mínimo:** pedir só `account:stashes` (não `account:profile` etc.)
  — privacidade do usuário + principio do menor escopo.
- **Status 2026-11-27:** escopo movido para **FR-12 (futura)** — o MVP não
  depende de OAuth (ADR-6: entrada por cópia/colagem).

### ADR-5: Valoração em três camadas — pesos (usuário) × calibração (mercado) × comparação

- **Contexto:** Q-9 fixou "pesos dão o veredito, trade confirma". Side A
  (pesos calibrados) sofre por tabela de calibração estática; Side B (mercado
  manda) perde triagem offline. O autor propôs combinar: triage local com
  pesos editáveis (mods **e combos**), mercado calibrando a previsão, e vista
  de divergência para o usuário corrigir pesos — "item barato demais / caro
  demais" como feature (2026-11-27).
- **Opções:** (A) pesos calibrados estáticos + veto de mercado; (B) mercado
  manda, pesos só filtram; (C) híbrido proposto.
- **Escolha:** **(C)** — três camadas com donos claros:

  ```go
  // 1. Pesos — DONO: usuário (ordinal: rankeia, não precifica)
  score := Σ weight[mod] + Σ comboWeight[{modA,modB}]

  // 2. Calibração — DONO: sistema (fit nos comparáveis já buscados)
  band := calibrate(score, base, ilvl)   // score → faixa chaos + listing discount
                                          // refit a cada sweep (amostra nova)

  // 3. Comparação — veredito e flags (FR-10)
  delta := band.mid − median(comparables)
  // weights PEGAR + mercado 1c → VERIFICAR "pesos superestimam"
  // weights lixo + mercado 90c → flag "barato demais — mod subestimado"
  ```

- **Por quê:** cada comparável já buscado (custo já pago, FR-6) vira amostra
  `(features → preço)`, então a calibração se refaz sozinha — elimina a
  fraqueza de A (tabela que envelhece); offline mantém triagem sem número
  (Q-13/Q-12); a divergência vira sinal para o usuário, não erro (loop U-2).
- **Guardrails:** sempre banda + confiança, nunca número preciso falso;
  listing discount vive na camada 2; combos = usuário + curados, sem enumeração
  automática em v1; o sistema refit **só** a calibração, nunca pesos do
  usuário (R-3); auto-sugestão de pesos = v2; sem amostras suficientes ⇒
  Q-13: veredito sem valor, ou banda de confiança baixa explícita.
- **Consequências:** qualidade do veredito de preço depende do query de
  comparáveis (mods de maior peso entram no query — o mesmo peso, então
  ajustar pesos melhora triagem e busca); calibração precisa de amostras
  mínimas por arquétipo de item.

### ADR-6: Input MVP = colagem explícita; escuta e OAuth pós-MVP

- **Contexto:** probe 2026-11-27 fecha todas as rotas de stash sem OAuth
  (`/public-stash-tabs` 403, `/stash/<id>` 401, `get-stashes` 404) e o
  registro GGG está pausado; o MVP precisa de itens reais hoje. Autor decidiu:
  primeira versão por cópia/colagem, OAuth vira feature futura (2026-11-27).
- **Opções:** (A) escuta passiva de clipboard; (B) colagem explícita na UI;
  (C) hotkey global que lê a clipboard; (D) esperar OAuth.
- **Escolha:** **(B) no MVP**; (C) e (A) como v1.1; (D) → FR-12 (futura).
- **v1.1 corrigido (2026-11-29, docs live):** a **escuta passiva (C) está
  morta** — as overlay rules da GGG permitem ler clipboard *"only once per
  manual key press"*: sem leituras em background. O padrão-sanctionado é
  exatamente o nosso (uma leitura por pressionamento). v1.1 = refinamentos
  do hotkey (latência, feedback), não listener.
- **Por quê:** (B) = um endpoint + parser, sem leitura de clipboard pelo
  backend (o navegador colona — zero permissão de SO; em Wayland a escuta
  passiva exigiria `wl-paste --watch`), zero falsos positivos; precedente
  ToS-safe (Awakened PoE Trade — cópia iniciada pelo usuário). (A) herda o
  mesmo parser, só muda o gatilho.
- **Consequências:** MVP parseia o **texto** do item (Ctrl+C) enquanto FR-12
  consumirá JSON da API — dois formatos, mesmo modelo interno; spec §8,
  FR-1/FR-8/AC-1/AC-7 amendados e FR-11/FR-12 criados (re-review); a lista de
  sessão (FR-11) é a "stash virtual" até o OAuth chegar.

### ADR-7: Atalho global do **próprio app** (grab X11) — Ctrl+F default

- **Contexto:** o autor quer o hotkey **dentro do app**, como o Awakened PoE
  Trade faz (2026-11-28) — não bind no compositor. Ambiente verificado:
  `wl-paste` instalado; **jogo (Proton/Steam) roda em XWayland** (probe:
  `xwayland=true`), X socket `:0` acessível; Hyprland **não** expõe serviço
  D-Bus de global shortcuts; 0 binds CTRL no config do autor (Ctrl+F livre).
- **Opções:** (A) grab in-process — X11 `GrabKey` na root window (estilo
  APT/Electron `globalShortcut`); (B) bind do SO → endpoint (v1 desta ADR,
  rejeitado pelo autor); (C) protocolo Wayland `hyprland-global-shortcuts`
  (não verificado/disponível aqui).
- **Escolha:** **(A)** no MVP, com **re-registro ao vivo** pela UI (FR-14);
  (C) fica para v1.1 como evolução; (B) apenas como fallback documentado.
- **Por quê:** grabs X11 valem para qualquer cliente X do display — o jogo é
  XWayland, então `Ctrl+F` **dispara com o jogo em foco**, que é exatamente o
  caso de uso (hover → Ctrl+C → Ctrl+F), com a UX de "o app fornece o
  atalho" que o autor pediu. Grab é registrado pelo processo do app: a UI
  muda o combo → `Ungrab` + `Grab` novos — sem tocar em config de compositor.
- **Limitação conhecida:** com foco em janela **Wayland nativa** o X server
  não vê a tecla → o combo não dispara (o jogador está no jogo = irrelevante;
  fora dele, a colagem na UI cobre). v1.1: avaliar `hyprland-global-shortcuts`
  para fechar essa lacuna; Windows/macOS usarão `RegisterHotKey`/
  `RegisterEventHotKey` (model "app fornece o atalho" é nativo lá).
- **Detalhes:** combo persistido em `setting` (default `CTRL F`); grab cobre
  variantes CapsLock/NumLock; falha de grab (tecla já em uso por outro app)
  vira status `in_use` na UI; sem `DISPLAY` → status `unavailable` (o app
  segue funcionando pela colagem). Feedback do quick-add: `notify-send`
  best-effort do servidor (D-Bus Notifications, não depende de Wayland).
  Teste live: `tools/xtestkey` (XTEST) simula a tecla — AC-12 verificada de
  ponta a ponta sem precisar do jogo aberto.

- **v3 — auto-copy (2026-11-28, pedido do autor: "só Ctrl+F"):** o quick-add
  **envia o próprio Ctrl+C** (XTEST) para a janela focada antes de ler a
  clipboard — jogador passa a mouse + Ctrl+F, sem copiar antes. Encaixa nas
  regras de macro da GGG (invocado manualmente, uma função, uma ação — o
  keystroke). Fluxo: baseline da clipboard → `SendChord("CTRL+C")` →
  `WaitForChange(baseline, 800 ms)` → avalia; clipboard igual à última →
  `CLIPBOARD_UNCHANGED` (Ctrl+F sem item em hover não duplica na pilha);
  debounce de 500 ms do grab impede loop se o usuário escolher CTRL+C como
  atalho. Verificado ao vivo com o jogo rodando: chord copiou os itens em
  hover (Arcanist Gloves, Beast Scarab) direto para a pilha.
- **v3.1 — compliance com as overlay rules (docs live 2026-11-29):** leitura
  de clipboard *"only once per manual key press"* — o quick-add faz UMA
  operação de leitura limitada por Ctrl+F (baseline + espera de mudança,
  tudo disparado e terminado pelo pressionamento), sem leituras em
  background. O usuário está ciente (hint na UI + aviso de erro por
  notificação). A regra também **mata a escuta passiva** (ADR-6 v1.1).

## 5. Riscos e mitigações

| Risco | Impacto | Mitigation |
|---|---|---|
| Rate limit/ban da trade API | sweeps param, NFR-5 violado | limiter por host ≤ 70%, backoff, timeout por req (ADR-2/3) |
| Headers de rate limit da GGG mudam | limiter descalibrado | fallback estático conservador + fixtures de headers (ADR-3) |
| Formato de item/JSON da API muda | parse falha | `ITEM_UNPARSED` sem crash (E-2), fixtures de teste |
| Token OAuth vazado | conta | ver ADR-4 — nunca em log, storage local |
| Calibração com poucas amostras → número errado | estimativa/veredito ruins | banda + confiança sempre; limiar mínimo de amostras; sem amostras ⇒ Q-13, sem número (ADR-5) |
| Vault × repo divergindo | spec/design desatualizados | vault é fonte da verdade no dev; sync p/ repo a cada fechamento de decisão |

## 6. Alternativas rejeitadas

- **Node/TS p/ backend** — runtime/packaging (NFR-3, distribuição); ver ADR-1.
- **Electron** — RAM sozinho estouraria NFR-3; ver ADR-1.
- **Worker pool (Option B) agora** — ganho real só com contrato já pinado; ver ADR-2.
- **Sweep automático contínuo** — Q-10 fixou ação manual + persistência.
