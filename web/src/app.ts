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

function renderSession(view: SessionView): void {
  ($("total").querySelector("b") as HTMLElement).textContent =
    String(Math.round(view.total_value * 10) / 10);
  $("count").textContent = view.count ? `(${view.count})` : "";

  const list = $("session-list");
  list.innerHTML = "";
  $("session-empty").hidden = view.count > 0;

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
    list.appendChild(li);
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

void loadSession();
void loadShortcut();

// a página se atualiza sozinha enquanto você joga (FR-11/AC-11 — sem F5)
setInterval(() => void loadSession(), 2500);
document.addEventListener("visibilitychange", () => {
  if (!document.hidden) void loadSession();
});
