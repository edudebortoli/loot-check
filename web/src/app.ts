// Loot Check MVP — UI de colagem + veredito + sessão (FR-1, FR-8 MVP, FR-11).

interface Verdict {
  decision: string;
  confidence: number;
  reasons: string[];
  score: number;
  estimate: { low: number; high: number; currency: string } | null;
  source: string;
  flag?: string;
}

interface SessionItem {
  id: number;
  name: string;
  base: string;
  rarity: string;
  decision: string;
  confidence: number;
  estimate_low: number | null;
  estimate_high: number | null;
  source: string;
}

interface SessionView {
  items: SessionItem[];
  count: number;
  total_value: number;
  currency: string;
}

interface EvaluateResponse {
  item: { name: string; base: string; rarity: string };
  verdict: Verdict;
  session: SessionView;
}

interface ShortcutState {
  status: string; // active | in_use | unavailable
  combo: string;
  error?: string;
}

interface WeightsProfile {
  name: string;
  mod_weights: Record<string, number>;
  combo_weights: Record<string, number>;
  pegar_min: number;
  verificar_min: number;
}

const $ = (id: string): HTMLElement => document.getElementById(id) as HTMLElement;

const RARITY_LABEL: Record<string, string> = {
  Normal: "normal", Magic: "mágico", Rare: "raro", Unique: "único",
};

function itemLabel(it: { name: string; base: string }): string {
  return it.name ? `${it.name} — ${it.base}` : it.base;
}

function estimateLabel(low: number | null, high: number | null): string {
  if (low == null || high == null) return "—";
  return low === high ? `${low} chaos` : `${low}–${high} chaos`;
}

function renderVerdict(item: EvaluateResponse["item"], v: Verdict): void {
  $("verdict-empty").hidden = true;
  const panel = $("verdict");
  panel.hidden = false;

  const name = $("item-name");
  name.textContent = itemLabel(item);
  name.className = `item-name rarity-${item.rarity.toLowerCase()}`;

  const dec = $("decision");
  dec.textContent = v.decision;
  dec.className = `decision ${v.decision}`;

  const flag = $("flag");
  if (v.flag) {
    flag.hidden = false;
    flag.textContent = v.flag === "barato_demais"
      ? "⚠ barato demais — pesos subestimam"
      : `⚠ ${v.flag}`;
  } else {
    flag.hidden = true;
  }

  $("estimate").textContent = v.estimate
    ? `${v.estimate.low}–${v.estimate.high} ${v.estimate.currency}`
    : "— (sem mercado)";
  $("confidence").textContent = `${Math.round(v.confidence * 100)}%`;
  ($("conf-bar") as HTMLElement).style.width = `${Math.round(v.confidence * 100)}%`;
  $("score").textContent = String(v.score);
  $("source").textContent = v.source === "trade" ? "mercado (trade)" : "pesos";

  const reasons = $("reasons");
  reasons.innerHTML = "";
  for (const r of v.reasons) {
    const li = document.createElement("li");
    li.textContent = r;
    reasons.appendChild(li);
  }
}

let weightsCache: WeightsProfile | null = null;
let openItemId: number | null = null;

function renderSession(view: SessionView): void {
  ($("total").querySelector("b") as HTMLElement).textContent =
    String(Math.round(view.total_value * 10) / 10);
  $("count").textContent = view.count ? `(${view.count})` : "";

  const list = $("session-list");
  list.innerHTML = "";
  $("session-empty").hidden = view.count > 0;

  const liById = new Map<number, HTMLElement>();
  for (const it of view.items) {
    const li = document.createElement("li");
    li.className = "session-item";

    const label = document.createElement("span");
    label.className = `si-name rarity-${it.rarity.toLowerCase()}`;
    label.textContent = itemLabel(it);
    label.title = it.rarity;

    const dec = document.createElement("span");
    dec.className = `si-decision ${it.decision}`;
    dec.textContent = it.decision;

    const est = document.createElement("span");
    est.className = "si-est";
    est.textContent = estimateLabel(it.estimate_low, it.estimate_high);

    li.append(label, dec, est);
    li.addEventListener("click", () => toggleDetail(li, it)); // FR-5: clique p/ editar pesos
    list.appendChild(li);
    liById.set(it.id, li);
  }

  // reabre o detalhe que estava aberto (o poll re-renderiza a lista)
  if (openItemId != null) {
    const li = liById.get(openItemId);
    const it = view.items.find((i) => i.id === openItemId);
    if (li && it) openDetail(li, it);
    else openItemId = null;
  }
}

// --- pesos: clique no item → mods com edição inline (FR-5, T-4.3) -----------

function toggleDetail(li: HTMLElement, item: SessionItem): void {
  const existing = li.querySelector(".item-detail");
  if (existing) {
    existing.remove();
    openItemId = null;
    return;
  }
  openDetail(li, item);
}

function openDetail(li: HTMLElement, item: SessionItem): void {
  document.querySelector(".item-detail")?.remove();
  openItemId = item.id;
  const div = document.createElement("div");
  div.className = "item-detail";
  const head = document.createElement("div");
  head.className = "detail-title";
  head.textContent = `${item.rarity} · ilvl ${item.ilvl || "?"} · clique para fechar`;
  div.appendChild(head);
  li.appendChild(div);

  if (item.mods.length === 0) {
    const none = document.createElement("div");
    none.className = "empty";
    none.textContent = "sem mods registrados";
    div.appendChild(none);
    return;
  }
  void loadWeights(true).then((p) => {
    if (!p) {
      const err = document.createElement("div");
      err.className = "empty";
      err.textContent = "não foi possível carregar os pesos";
      div.appendChild(err);
      return;
    }
    for (const mod of item.mods) div.appendChild(modRow(p, mod));
  });
}

// pattern "#" → regex (mesma convenção do motor Go)
function patternToRegex(pattern: string): RegExp {
  const esc = pattern.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
  return new RegExp(esc.replace(/#/g, "\\d+(?:\\.\\d+)?"), "i");
}

// "+54 to Strength" → "# to Strength" (padrão novo, se nenhum existir)
function derivePattern(mod: string): string {
  return mod.replace(/\d+(?:\.\d+)?/g, "#");
}

// melhor (maior peso) padrão do perfil que casa com o mod — espelha o motor
function findWeight(p: WeightsProfile, mod: string): { key: string; weight: number } | null {
  let best: { key: string; weight: number } | null = null;
  for (const [k, w] of Object.entries(p.mod_weights)) {
    try {
      if (patternToRegex(k).test(mod) && (!best || w > best.weight)) {
        best = { key: k, weight: w };
      }
    } catch {
      /* padrão inválido no perfil — ignora */
    }
  }
  return best;
}

async function loadWeights(force = false): Promise<WeightsProfile | null> {
  if (weightsCache && !force) return weightsCache;
  try {
    const resp = await fetch("/api/weights");
    if (resp.ok) {
      weightsCache = (await resp.json()) as WeightsProfile;
      return weightsCache;
    }
  } catch {
    /* servidor indisponível */
  }
  return null;
}

function modRow(p: WeightsProfile, mod: string): HTMLElement {
  const row = document.createElement("div");
  row.className = "mod-row";

  const text = document.createElement("span");
  text.className = "mod-text";
  text.textContent = mod;
  text.title = mod;

  const cur = findWeight(p, mod);
  const curSpan = document.createElement("span");
  curSpan.className = "mod-cur";
  curSpan.textContent = cur ? `${cur.weight} · ${cur.key}` : "— sem peso";

  const input = document.createElement("input");
  input.type = "number";
  input.step = "1";
  input.className = "mod-input";
  input.dataset.editing = "1";
  input.value = cur ? String(cur.weight) : "";
  input.placeholder = "peso";
  input.title = "novo peso deste mod";
  input.addEventListener("change", () => void saveModWeight(mod, parseFloat(input.value), curSpan));

  row.append(text, curSpan, input);
  return row;
}

async function saveModWeight(mod: string, val: number, curSpan: HTMLElement): Promise<void> {
  if (Number.isNaN(val)) return;
  const fresh = await loadWeights(true); // perfil fresco: não pisar em edição concorrente
  if (!fresh) {
    setStatus("não foi possível carregar os pesos");
    return;
  }
  const matched = findWeight(fresh, mod);
  const key = matched ? matched.key : derivePattern(mod);
  fresh.mod_weights[key] = val;
  try {
    const resp = await fetch("/api/weights", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(fresh),
    });
    if (!resp.ok) {
      setStatus("falha ao salvar o peso");
      return;
    }
    weightsCache = fresh;
    curSpan.textContent = `${val} · ${key}`;
    setStatus(`peso salvo: ${key} = ${val} (vale p/ próximos itens)`);
  } catch {
    setStatus("servidor indisponível");
  }
}

function setStatus(msg: string): void {
  $("status").textContent = msg;
}

// --- atalho global (FR-14, AC-13) -------------------------------------------

function renderShortcut(st: ShortcutState): void {
  ($("shortcut") as HTMLInputElement).value = st.combo || "—";
  const el = $("hotkey-status");
  const labels: Record<string, string> = {
    active: "✓ ativo",
    in_use: "⚠ tecla em uso",
    unavailable: "indisponível",
  };
  el.textContent = labels[st.status] ?? st.status;
  el.className = `hk-status ${st.status}`;
  el.title = st.error ?? "";
}

async function loadShortcut(): Promise<void> {
  try {
    const resp = await fetch("/api/shortcut");
    if (resp.ok) renderShortcut((await resp.json()) as ShortcutState);
  } catch {
    /* servidor subindo */
  }
}

async function saveShortcut(combo: string): Promise<void> {
  try {
    const resp = await fetch("/api/shortcut", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ combo }),
    });
    const data = (await resp.json()) as ShortcutState & {
      error?: string;
      detail?: string;
      state?: ShortcutState;
    };
    if (resp.ok) {
      renderShortcut(data);
      setStatus("");
    } else {
      if (data.state) renderShortcut(data.state);
      setStatus(data.detail ?? data.error ?? "atalho rejeitado");
    }
  } catch {
    setStatus("servidor indisponível");
  }
}

async function evaluate(): Promise<void> {
  const ta = $("paste") as HTMLTextAreaElement;
  const text = ta.value;
  if (!text.trim()) return;

  setStatus("avaliando…");
  try {
    const resp = await fetch("/api/evaluate", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text }),
    });
    const data = await resp.json();
    if (!resp.ok) {
      setStatus(data.error === "ITEM_UNPARSED"
        ? "Não reconheci o item — cole o texto completo do Ctrl+C."
        : `Erro: ${data.error}`);
      return;
    }
    renderVerdict(data.item, data.verdict);
    renderSession(data.session);
    ta.value = "";
    setStatus("");
    ta.focus();
  } catch {
    setStatus("servidor indisponível");
  }
}

async function loadSession(): Promise<void> {
  try {
    const resp = await fetch("/api/session");
    if (resp.ok) renderSession((await resp.json()) as SessionView);
  } catch {
    /* servidor ainda subindo — avaliação seguinte atualiza */
  }
}

$("evaluate").addEventListener("click", evaluate);
document.addEventListener("keydown", (e: KeyboardEvent) => {
  if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
    e.preventDefault();
    void evaluate();
  }
});

// captura do atalho: clique no campo, pressione a combinação (FR-14)
const shortcutInput = $("shortcut") as HTMLInputElement;
shortcutInput.addEventListener("focus", () => shortcutInput.select());
shortcutInput.addEventListener("keydown", (e: KeyboardEvent) => {
  e.preventDefault();
  e.stopPropagation();
  if (["Control", "Alt", "Shift", "Meta"].includes(e.key)) return; // espera a tecla
  const mods: string[] = [];
  if (e.ctrlKey) mods.push("CTRL");
  if (e.altKey) mods.push("ALT");
  if (e.shiftKey) mods.push("SHIFT");
  if (e.metaKey) mods.push("SUPER");
  if (mods.length === 0) {
    setStatus("atalho precisa de Ctrl/Alt/Shift/Super");
    return;
  }
  let key: string;
  if (/^Key[A-Z]$/.test(e.code)) key = e.code.slice(3);
  else if (/^Digit\d$/.test(e.code)) key = e.code.slice(5);
  else if (/^F\d{1,2}$/.test(e.key)) key = e.key;
  else if (e.key === " ") key = "SPACE";
  else if (/^Arrow/.test(e.key)) key = e.key.slice(5).toUpperCase();
  else if (e.key.length === 1) key = e.key;
  else {
    setStatus("tecla não suportada");
    return;
  }
  void saveShortcut([...mods, key].join("+"));
});

void loadShortcut();

// --- push: SSE substitui o polling (2026-11-28) -----------------------------
let pendingSession: SessionView | null = null;

function typingInDetail(): boolean {
  const ae = document.activeElement as HTMLElement | null;
  return !!ae && ae.tagName === "INPUT" && !!ae.closest(".item-detail");
}

function connectEvents(): void {
  const es = new EventSource("/api/events");
  es.onmessage = (ev) => {
    let data: SessionView;
    try {
      data = JSON.parse(ev.data) as SessionView;
    } catch {
      return;
    }
    if (typingInDetail()) {
      pendingSession = data; // editando peso? aplica quando soltar o foco
      return;
    }
    renderSession(data);
  };
  // EventSource reconecta sozinho; o servidor manda snapshot ao conectar
}

// aplica a atualização adiada quando você termina de editar um peso
document.addEventListener("focusout", () => {
  if (pendingSession && !typingInDetail()) {
    renderSession(pendingSession);
    pendingSession = null;
  }
});

void loadSession(); // paint imediato enquanto o SSE conecta
connectEvents();
