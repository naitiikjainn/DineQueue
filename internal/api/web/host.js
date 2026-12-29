const $ = (id) => document.getElementById(id);
const form = $("arrival");
const submit = form.querySelector("button[type=submit]");
let busy = false,
  revision = 0,
  lastBoard,
  retry,
  timer;

function node(tag, text, className) {
  const el = document.createElement(tag);
  if (className) el.className = className;
  if (text != null) el.textContent = text;
  return el;
}

function notify(text, error = false) {
  const msg = $("message");
  msg.textContent = text;
  msg.classList.toggle("error", error);
  msg.hidden = false;
  clearTimeout(timer);
  timer = setTimeout(() => (msg.hidden = true), error ? 7000 : 4000);
}

async function api(path, options = {}) {
  const response = await fetch("/api/" + path, {
    signal: AbortSignal.timeout(20000),
    ...options,
  });
  const expires = response.headers.get("X-Demo-Expires");
  if (expires) {
    $("demo").hidden = false;
    const deadline = new Date(expires).toLocaleTimeString([], {
      hour: "2-digit",
      minute: "2-digit",
    });
    $("expiry").textContent = "Resets at " + deadline;
  }
  const data = await response.json();
  if (!response.ok) throw new Error(data.error || "Request failed");
  return data;
}

function guests(n) {
  return n === 1 ? "1 guest" : n + " guests";
}

function elapsed(date) {
  const mins = Math.max(0, Math.floor((Date.now() - Date.parse(date)) / 60000));
  return mins < 1 ? "Just now" : mins + " min";
}

function actionButton(party, label, action) {
  const button = node("button", label, "action");
  button.setAttribute("aria-label", label + " · " + party.name);
  button.onclick = () => {
    const dialog = $("confirm");
    const checkout = action === "complete";
    $("question").textContent = checkout
      ? "Release table " + party.table_id + "?"
      : "Remove from waitlist?";
    $("detail").textContent =
      party.name +
      " · " +
      guests(party.size) +
      (checkout
        ? ". The next party that fits will be seated automatically."
        : ". This will cancel their visit.");
    $("yes").textContent = label;
    dialog.returnValue = "";
    dialog.onclose = () => {
      if (dialog.returnValue !== "yes") return;
      mutate(async () => {
        const result = await api("parties/" + party.id + "/" + action, {
          method: "POST",
        });
        const next = result.promoted;
        notify(
          next
            ? next.name + " seated at table " + next.table_id
            : checkout
              ? "Table " + party.table_id + " is available"
              : "Removed from waitlist",
        );
      });
    };
    dialog.showModal();
  };
  return button;
}

function tableCard(table) {
  const p = table.party;
  const card = node("article", null, p ? "card occupied" : "card");
  const top = node("div", null, "top");
  top.append(
    node("span", "TABLE " + String(table.id).padStart(2, "0")),
    node("span", table.seats + " seats"),
  );
  const icon = node("div", null, "diagram");
  icon.setAttribute("aria-hidden", "true");
  const desk = node("div", null, "desk");
  desk.style.width = 32 + table.seats * 8 + "px";
  for (let i = 0; i < table.seats; i++) {
    const seat = node("i");
    seat.style.left =
      (100 * (Math.floor(i / 2) + 0.5)) / Math.ceil(table.seats / 2) + "%";
    desk.append(seat);
  }
  icon.append(desk);
  card.append(top, icon);
  if (p) {
    card.append(
      node("h3", p.name),
      node("p", guests(p.size) + " · " + elapsed(p.seated_at)),
      actionButton(p, "Check out", "complete"),
    );
  } else {
    card.append(node("h3", "Available"), node("p", "Ready for walk-ins"));
  }
  return card;
}

function render(board) {
  const { tables, waiting } = board;
  const free = tables.filter((t) => !t.party).length;
  const empty = free === tables.length && !waiting.length;
  $("reset").disabled = empty;
  $("sample").textContent = empty ? "Try demo" : "Reload demo";
  $("hint").textContent = empty
    ? "Load seven sample parties or check in a walk-in with a fictional name."
    : waiting.some((p) => p.name === "Aditya") &&
        tables.some((t) => t.party?.name === "Diya")
      ? "Check out Diya at table 3. Watch Aditya move ahead while Sana waits for six seats."
      : "Only this browser can see your room. Use fictional names.";
  $("summary").textContent = free + " of " + tables.length + " available";
  $("tables").replaceChildren(...tables.map(tableCard));
  $("size").max = Math.max(...tables.map((t) => t.seats));
  $("count").textContent = waiting.length;
  $("empty").hidden = waiting.length > 0;
  $("waiting").replaceChildren(
    ...waiting.map((p, i) => {
      const item = node("li");
      const details = node("div");
      details.append(
        node("strong", p.name),
        node("p", guests(p.size) + " · " + elapsed(p.arrived_at)),
      );
      item.append(
        node("span", i + 1),
        details,
        actionButton(p, "Remove", "cancel"),
      );
      return item;
    }),
  );
}

async function refresh() {
  const ticket = ++revision;
  try {
    const board = await api("board");
    if (ticket !== revision) return;
    const snapshot = JSON.stringify(board) + Math.floor(Date.now() / 60000);
    if (snapshot !== lastBoard) render(board);
    lastBoard = snapshot;
    $("live").textContent = "Live";
    $("live").classList.add("online");
    submit.disabled = busy;
  } catch {
    if (ticket !== revision) return;
    $("live").textContent = "Offline · retrying";
    $("live").classList.remove("online");
    submit.disabled = true;
  }
}

async function mutate(fn) {
  if (busy) return;
  busy = true;
  revision++;
  submit.disabled = true;
  try {
    await fn();
  } catch (err) {
    notify(err.message, true);
  } finally {
    busy = false;
    await refresh();
  }
}

function demoAction(sample) {
  if (busy) return;
  const go = () =>
    mutate(async () => {
      await api(sample ? "demo/sample" : "demo/reset", { method: "POST" });
      retry = null;
      form.reset();
      notify(sample ? "Five seated, two waiting" : "Your room is empty");
    });
  if ($("reset").disabled) return go();
  const dialog = $("confirm");
  $("question").textContent = sample ? "Reload the demo?" : "Clear your room?";
  $("detail").textContent =
    "This removes all visits from your private room, including the waitlist.";
  $("yes").textContent = sample ? "Reload demo" : "Clear room";
  dialog.returnValue = "";
  dialog.onclose = () => {
    if (dialog.returnValue === "yes") go();
  };
  dialog.showModal();
}
$("sample").onclick = () => demoAction(true);
$("reset").onclick = () => demoAction(false);

$("minus").onclick = () => $("size").stepDown();
$("plus").onclick = () => $("size").stepUp();
form.onsubmit = (event) => {
  event.preventDefault();
  const body = JSON.stringify({
    name: $("name").value.trim(),
    size: Number($("size").value),
  });
  if (!retry || retry.body !== body) retry = { body, key: crypto.randomUUID() };
  mutate(async () => {
    const p = await api("parties", {
      method: "POST",
      body,
      headers: {
        "Content-Type": "application/json",
        "Idempotency-Key": retry.key,
      },
    });
    retry = null;
    form.reset();
    $("name").focus();
    notify(
      p.table_id
        ? p.name + " seated at table " + p.table_id
        : p.name + " joined the waitlist",
    );
  });
};

$("date").textContent = new Date().toLocaleDateString("en-GB", {
  weekday: "long",
  day: "numeric",
  month: "long",
});
refresh();
setInterval(() => {
  if (!busy && !document.hidden) refresh();
}, 5000);
document.addEventListener("visibilitychange", () => {
  if (!document.hidden && !busy) refresh();
});
