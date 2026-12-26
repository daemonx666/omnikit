import { encrypt, decrypt, compare, validate } from "./core.js";
const $ = (s) => document.querySelector(s),
  status = $("#status");
let entries = [],
  pending = [],
  db = null,
  registration = null;
function msg(e) {
  status.dataset.error = "true";
  status.textContent =
    e?.name === "OperationError" ? "密码不正确或快照已损坏，请重新选择文件。" : e?.message || String(e) || "无法完成操作，请重试。";
}
function feedback(text) {
  status.dataset.error = "false";
  status.textContent = text;
}
function el(tag, text) {
  const e = document.createElement(tag);
  e.textContent = text;
  return e;
}
function button(label, fn) {
  const b = el("button", label);
  b.type = "button";
  b.onclick = () => Promise.resolve().then(fn).catch(msg);
  return b;
}
function timestamp(old) {
  return Math.max(Date.now(), old.updatedAt + 1);
}
async function read() {
  return new Promise((resolve, reject) => {
    const r = db.transaction("state").objectStore("state").get("entries");
    r.onsuccess = () => resolve(r.result || []);
    r.onerror = () => reject(r.error);
  });
}
async function persist(next) {
  if (!db) throw Error("本地存储不可用，无法保存");
  validate(next);
  await new Promise((resolve, reject) => {
    const tx = db.transaction("state", "readwrite");
    tx.objectStore("state").put(next, "entries");
    tx.oncomplete = () => resolve();
    tx.onerror = () => reject(tx.error || Error("本地保存失败"));
    tx.onabort = () => reject(tx.error || Error("本地保存已中止"));
  });
  entries = next;
  render();
}
async function update(old, changes) {
  if (changes.kind && changes.kind !== old.kind) {
    const at = timestamp(old);
    const original = { ...old, archived: true, nextAt: 0, updatedAt: at };
    const converted = {
      ...old,
      ...changes,
      id: crypto.randomUUID(),
      createdAt: at,
      updatedAt: at,
      data: { ...old.data, sourceId: old.id },
    };
    await persist(entries.map((e) => (e.id === old.id ? original : e)).concat(converted));
    feedback(changes.kind === "task" ? "已转为任务" : "已转为笔记");
    return;
  }
  const next = { ...old, ...changes, updatedAt: timestamp(old) };
  await persist(entries.map((e) => (e.id === old.id ? next : e)));
  feedback("已保存到本机");
}
function render() {
  $("#count").textContent = `${entries.filter((x) => !x.archived).length} 条`;
  for (const [kind, target] of [
    ["inbox", "#inbox-list"],
    ["task", "#tasks"],
    ["note", "#notes"],
  ]) {
    const container = $(target);
    container.replaceChildren();
    const list = entries.filter((x) => !x.archived && x.kind === kind).sort((a, b) => b.updatedAt - a.updatedAt);
    if (!list.length) container.append(el("p", "暂无记录"));
    for (const e of list) {
      const card = el("article", "");
      card.append(el("strong", e.title), el("p", e.body));
      if (kind === "task") card.append(button(e.done ? "恢复任务" : "完成", () => update(e, { done: !e.done, nextAt: 0 })));
      if (kind === "inbox") {
        card.append(
          button("转为任务", () => update(e, { kind: "task", done: false })),
          button("转为笔记", () => update(e, { kind: "note", done: false, nextAt: 0 })),
        );
      }
      if (kind === "note") {
        if (e.dueAt) card.append(el("small", `下次回顾：${new Date(e.dueAt).toLocaleDateString()}`));
        for (const [label, days] of [
          ["再看一次 · 1 天", 1],
          ["记得 · 3 天", 3],
          ["熟悉 · 7 天", 7],
        ])
          card.append(
            button(label, () => {
              const d = new Date();
              d.setDate(d.getDate() + days);
              return update(e, {
                dueAt: +d,
                nextAt: e.data.remind ? +d : 0,
                data: { ...e.data, reviewGrade: days, lastReview: Date.now(), mode: "fixed", interval: days },
              });
            }),
          );
      }
      card.append(
        button("编辑", async () => {
          const title = prompt("标题", e.title);
          if (title === null) return;
          const body = prompt("内容", e.body);
          if (body === null) return;
          if (!title.trim()) throw Error("标题不能为空");
          await update(e, { title, body });
        }),
      );
      container.append(card);
    }
  }
}
try {
  db = await new Promise((resolve, reject) => {
    const r = indexedDB.open("omnikit-companion", 1);
    r.onupgradeneeded = () => r.result.createObjectStore("state");
    r.onsuccess = () => resolve(r.result);
    r.onerror = () => reject(r.error || Error("无法打开本地存储"));
  });
  entries = validate(await read());
  render();
} catch (e) {
  db = null;
  msg(e);
}
const navButtons = [...document.querySelectorAll("nav button")];
navButtons[0].setAttribute("aria-current", "page");
for (const b of navButtons)
  b.onclick = () => {
    navButtons.forEach((tab) => tab.removeAttribute("aria-current"));
    b.setAttribute("aria-current", "page");
    feedback("");
    for (const s of document.querySelectorAll("main > section")) s.hidden = s.id !== b.dataset.page;
  };
$("#add").onsubmit = async (e) => {
  e.preventDefault();
  try {
    const f = new FormData(e.target),
      now = Date.now(),
      remind = f.get("remind") ? new Date(String(f.get("remind"))).getTime() : 0;
    const item = {
      id: crypto.randomUUID(),
      kind: String(f.get("kind")),
      title: String(f.get("title")).trim(),
      body: String(f.get("body")),
      data: { remind: !!remind },
      createdAt: now,
      updatedAt: now,
      dueAt: remind,
      nextAt: remind,
      done: false,
      archived: false,
    };
    if (!item.title) throw Error("标题不能为空");
    await persist([...entries, item]);
    e.target.reset();
    feedback("已保存到本机");
  } catch (err) {
    msg(err);
  }
};
$("#export").onclick = async () => {
  try {
    if (!db) throw Error("本地存储不可用，无法导出");
    const raw = await encrypt(entries, $("#password").value);
    const a = document.createElement("a");
    a.href = URL.createObjectURL(new Blob([raw], { type: "application/json" }));
    a.download = "omnikit-encrypted.json";
    a.click();
    setTimeout(() => URL.revokeObjectURL(a.href), 1000);
    feedback("已生成加密快照");
  } catch (e) {
    msg(e);
  }
};
$("#file").onchange = async (e) => {
  pending = [];
  $("#merge").hidden = true;
  $("#preview").textContent = "";
  try {
    const file = e.target.files[0];
    e.target.value = "";
    feedback("");
    if (!file || file.size > 20 * 1024 * 1024) throw Error("文件不存在或超过 20 MiB");
    const imported = await decrypt(await file.text(), $("#password").value);
    const result = compare(entries, imported);
    pending = result.accepted;
    $("#preview").textContent =
      `快照 ${imported.length} 条，可合并 ${pending.length} 条；同时间不同内容冲突 ${result.conflicts.length} 条${result.conflicts.length ? "：" + result.conflicts.join("、") : ""}`;
    $("#merge").hidden = false;
  } catch (err) {
    msg(err);
  }
};
$("#merge").onclick = async () => {
  try {
    pending = compare(entries, pending).accepted;
    const changed = new Map(pending.map((x) => [x.id, x]));
    await persist(entries.filter((x) => !changed.has(x.id)).concat(pending));
    pending = [];
    $("#merge").hidden = true;
    feedback("已合并，冲突记录未更改");
  } catch (e) {
    msg(e);
  }
};
let reminderTimer;
$("#notifications").onclick = async () => {
  try {
    if (!("Notification" in window) || !("serviceWorker" in navigator)) throw Error("此浏览器不支持通知");
    if ((await Notification.requestPermission()) !== "granted") throw Error("通知权限未开启");
    registration = registration || (await navigator.serviceWorker.ready);
    const shown = new Set();
    clearInterval(reminderTimer);
    reminderTimer = setInterval(async () => {
      const now = Date.now();
      for (const x of entries) {
        const key = x.id + ":" + x.nextAt;
        if (!x.archived && !x.done && x.nextAt > 0 && x.nextAt <= now && !shown.has(key)) {
          try {
            await registration.showNotification(x.title, { body: x.body.slice(0, 120), tag: key });
            shown.add(key);
          } catch (e) {
            msg(e);
          }
        }
      }
    }, 30000);
    feedback("页面打开期间提醒已启用");
  } catch (e) {
    msg(e);
  }
};
if ("serviceWorker" in navigator)
  navigator.serviceWorker
    .register("./sw.js")
    .then((r) => (registration = r))
    .catch(msg);
