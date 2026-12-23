const $ = (s) => document.querySelector(s),
  $$ = (s) => [...document.querySelectorAll(s)];
let tag = "",
  state,
  page = 0,
  filter = 0,
  last = "",
  timer,
  loading = false;
const esc = (x) =>
  String(x)
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;");
const svg = (d, w = 18) =>
  '<svg aria-hidden="true" width="' +
  w +
  '" height="' +
  w +
  '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-linecap="round" stroke-linejoin="round" stroke-width="1.8"><path d="' +
  d +
  '"/></svg>';
const refresh = svg("M21 10a9 9 0 1 0-2 8M21 4v6h-6");
const clock = svg("M12 7v5l3 2M21 12a9 9 0 1 1-18 0 9 9 0 0 1 18 0");
function theme(dark) {
  document.documentElement.classList.toggle("dark", dark);
  $("#theme").innerHTML = svg(
    dark
      ? "M17 12a5 5 0 1 1-10 0 5 5 0 1 1 10 0M12 1v2M12 21v2M1 12h2M21 12h2M4 4l2 2M18 18l2 2M4 20l2-2M18 6l2-2"
      : "M21 13A9 9 0 0 1 11 3a9 9 0 1 0 10 10",
    20,
  );
  localStorage.dark = dark;
}
theme(localStorage.dark === "true");
$("#theme").onclick = () => theme(localStorage.dark !== "true");
function icon(a) {
  return a.Provider === "gemini"
    ? '<span class="icon g"><svg width="25" height="25" viewBox="0 0 24 24"><path fill="#526bfa" d="M12 0Q14 10 24 12Q14 14 12 24Q10 14 0 12Q10 10 12 0"/></svg></span>'
    : '<span class="icon">' + svg("M5 7l5 5-5 5M12 17h7", 23) + "</span>";
}
const brand = (a) => (a.Provider === "gemini" ? "Gemini" : "Codex");
const identity = (a) =>
  '<div class="identity">' +
  icon(a) +
  "<div><b>" +
  esc(a.Name) +
  "</b><br><small>" +
  brand(a) +
  "</small></div></div>";
const limits = (a) => a.History?.at(-1)?.Limits || [];
const min = (l) => l.reduce((x, y) => (x && x.Left <= y.Left ? x : y), null);
const now = () => Math.floor(Date.now() / 1000);
const date = (t) =>
  t
    ? new Date(t * 1000).toLocaleString("zh-CN", {
        timeZone: state.Zone,
        hour12: false,
      })
    : "暂无";
const countdown = (t) =>
  t
    ? '<time data-reset="' + t + '" title="' + date(t) + '"></time>'
    : "<small>暂无重置时间</small>";
function update() {
  $$("[data-reset]").forEach((el) => {
    const s = el.dataset.reset - now(),
      h = Math.floor(s / 3600),
      m = Math.floor((s % 3600) / 60);
    el.textContent =
      s <= 0
        ? "待复查"
        : h > 23
          ? Math.floor(h / 24) + " 天 " + (h % 24) + " 小时"
          : h
            ? h + " 小时 " + m + " 分"
            : m + " 分 " + (s % 60) + " 秒";
  });
}
function chart(a, label) {
  const large = !!label;
  const list = (a.History || [])
    .slice(-25)
    .map((h) =>
      label ? h.Limits.find((l) => l.Name === label)?.Left : min(h.Limits).Left,
    )
    .filter((v) => v != null);
  if (list.length < 2) return '<small class="trend">采集中</small>';
  const d = list
    .map(
      (v, i) =>
        (i ? "L" : "M") + (i * 200) / (list.length - 1) + "," + (55 - v * 0.5),
    )
    .join(" ");
  const col = a.Provider === "gemini" ? "#9970ee" : "#5274fa";
  return (
    '<svg aria-label="剩余额度趋势" class="' +
    (large ? "large" : "spark") +
    '" viewBox="0 0 200 60"><path d="' +
    d +
    'V60H0Z" fill="' +
    col +
    '" opacity=".09"/><path d="' +
    d +
    '" stroke="' +
    col +
    '" stroke-width="' +
    (large ? 1.3 : 3) +
    '" fill="none" stroke-linejoin="round"/></svg>'
  );
}
function meter(l) {
  return l
    ? '<div class="amount ' +
        (l.Left <= 40 ? "warn" : "") +
        '"><b>' +
        l.Left +
        "%</b> <small>" +
        esc(l.Name) +
        '</small><div class="meter"><i style="width:' +
        l.Left +
        '%"></i></div></div>'
    : '<small class="amount">暂无读数</small>';
}
function period(a, label) {
  const rows = limits(a).filter(
    (l) => l.Name === label || l.Name.endsWith(" · " + label),
  );
  const title = '<small class="mobileLabel">' + label + "剩余</small>";
  return (
    '<div class="period">' +
    title +
    (rows.length
      ? rows
          .map((l) => {
            const group =
              rows.length > 1
                ? "<small>" + esc(l.Name.split(" · ")[0]) + "</small>"
                : "";
            return (
              '<div class="' +
              (l.Left <= 40 ? "warn" : "") +
              '">' +
              group +
              '<div class="pair"><b>' +
              l.Left +
              "%</b>" +
              countdown(l.Reset) +
              '</div><div class="meter"><i style="width:' +
              l.Left +
              '%"></i></div></div>'
            );
          })
          .join("")
      : "<small>未返回</small>") +
    "</div>"
  );
}
function row(a, i) {
  const l = min(limits(a));
  const status = a.Busy
    ? "刷新中"
    : a.Problem
      ? "异常"
      : !l
        ? "待采集"
        : l.Left === 0
          ? "已耗尽"
          : l.Left <= 40
            ? "偏低"
            : "正常";
  return (
    '<div class="row">' +
    identity(a) +
    period(a, "5 小时") +
    period(a, "每周") +
    '<button class="plan" data-edit="' +
    i +
    '" title="编辑预热计划">' +
    clock +
    (a.Schedule
      ? esc(a.Schedule.split(",")[0]) +
        (a.Schedule.includes(",")
          ? " +" + (a.Schedule.split(",").length - 1)
          : "")
      : "未开启") +
    "</button>" +
    '<span class="dot ' +
    (status === "正常" ? "" : "warn") +
    '">' +
    status +
    '</span><div class="actions"><button aria-label="刷新额度" data-refresh="' +
    i +
    '" ' +
    (a.Busy ? "disabled" : "") +
    ">" +
    refresh +
    '</button><button data-detail="' +
    i +
    '">详情</button></div></div>'
  );
}
let query = "",
  sort = 0,
  dir = 1;
const group = (a, label) =>
  limits(a).filter((l) => l.Name === label || l.Name.endsWith(" · " + label));
const soon = (a) =>
  Math.min(
    ...limits(a)
      .map((l) => l.Reset)
      .filter((t) => t > now()),
  );
const filters = [
  ["全部账号", () => true],
  ["需关注", (a) => a.Problem || min(limits(a))?.Left <= 40],
  ["一小时内重置", (a) => !a.Problem && soon(a) <= now() + 3600],
  ["已启用预热", (a) => !!a.Schedule],
];
function rows() {
  const data = state.Accounts.map((a, i) => ({ a, i })).filter(
    ({ a }) =>
      filters[filter][1](a) &&
      (a.Name + " " + brand(a))
        .toLowerCase()
        .includes(query.trim().toLowerCase()),
  );
  if (sort) {
    const value = (a) =>
      sort === 3
        ? soon(a)
        : min(group(a, sort === 1 ? "5 小时" : "每周"))?.Left;
    data.sort(({ a }, { a: b }) => {
      const x = value(a),
        y = value(b);
      if (!Number.isFinite(x)) return Number.isFinite(y) ? 1 : 0;
      if (!Number.isFinite(y)) return -1;
      return dir * (x - y);
    });
  }
  $("#results").innerHTML =
    data.map(({ a, i }) => row(a, i)).join("") ||
    '<div class="title">没有匹配的账号</div>';
  $("#count").textContent =
    "显示 " + data.length + " / " + state.Accounts.length + " 个账号";
  update();
}
function sortButton(label, id) {
  return (
    '<button class="sort ' +
    (sort === id ? "active" : "") +
    '" data-sort="' +
    id +
    '">' +
    label +
    " " +
    (sort === id ? (dir === 1 ? "↑" : "↓") : "⇅") +
    "</button>"
  );
}
function render() {
  const previous = new Map(
    $$(".period i").map((el) => [el.dataset.key, el.style.width]),
  );
  const all = state.Accounts;
  $("#mode").textContent = state.Demo ? "演示模式" : "本地服务";
  $("#top").innerHTML =
    "<div><h1>" +
    ["额度总览", "定时预热", "运行记录"][page] +
    "</h1><p>" +
    [
      "每 " +
        state.Interval +
        " 分钟采集 · 最近更新 " +
        date(Math.max(...all.map((a) => a.Checked))),
      "每天按 " + esc(state.Zone) + " 时间执行，消耗真实额度",
      "最近 200 条记录 · " + esc(state.Zone),
    ][page] +
    "</p></div>" +
    (page === 0
      ? '<button class="primary" id="all" ' +
        (all.some((a) => a.Busy) ? "disabled" : "") +
        ">" +
        refresh +
        (all.some((a) => a.Busy) ? "正在刷新" : "刷新全部") +
        "</button>"
      : "");
  if (page === 0) {
    const focused = document.activeElement.id === "search",
      caret = $("#search")?.selectionStart;
    $("#view").innerHTML =
      '<article><div class="title toolbar"><div class="filters">' +
      filters
        .map(
          ([name, p], i) =>
            '<button class="' +
            (filter === i ? "on" : "") +
            '" aria-pressed="' +
            (filter === i) +
            '" data-filter="' +
            i +
            '">' +
            name +
            " <b>" +
            all.filter(p).length +
            "</b></button>",
        )
        .join("") +
      '</div><label class="search">' +
      svg("M18 18l4 4M19 11a8 8 0 1 1-16 0 8 8 0 1 1 16 0") +
      '<input id="search" type="search" aria-label="搜索账号或平台" placeholder="搜索账号或平台" value="' +
      esc(query) +
      '"></label></div>' +
      '<div class="row head"><div>账号名称</div>' +
      sortButton("5 小时剩余", 1) +
      sortButton("每周剩余", 2) +
      '<span class="trend">预热计划</span><span>状态</span><span>操作</span></div>' +
      '<div class="mobileSort">' +
      sortButton("5 小时", 1) +
      sortButton("每周", 2) +
      sortButton("重置时间", 3) +
      '</div><div id="results"></div><footer><span id="count"></span><div class="desktopSort">' +
      sortButton("按最近重置排序", 3) +
      "</div><small>倒计时表示各窗口距离重置的时间</small></footer></article>";
    $("#search").oninput = (e) => {
      query = e.target.value;
      rows();
    };
    if (focused) {
      $("#search").focus();
      $("#search").setSelectionRange(caret, caret);
    }
    rows();
  } else if (page === 1) {
    $("#view").innerHTML =
      '<article><div class="title"><h2>每日计划</h2><small>' +
      (state.Demo
        ? "演示设置仅在本次服务运行期间保留，不执行任务"
        : "任一窗口耗尽时自动跳过") +
      "</small></div>" +
      all
        .map(
          (a, i) =>
            '<div class="row list">' +
            identity(a) +
            "<span>" +
            esc(a.Schedule.replaceAll(",", "  ·  ") || "未启用") +
            '</span><button data-edit="' +
            i +
            '">设置计划</button></div>',
        )
        .join("") +
      "</article>";
  } else {
    $("#view").innerHTML =
      '<article><div class="title"><h2>采集与预热</h2></div>' +
      ((state.Events || [])
        .map(
          (e) =>
            '<div class="row list"><b>' +
            esc(e.Name) +
            "</b><span>" +
            esc(e.Text.replace(/\d{10}/g, (t) => date(Number(t)))) +
            "</span><small>" +
            date(e.At) +
            "</small></div>",
        )
        .join("") || '<div class="title">暂无记录</div>') +
      "</article>";
  }
  $$(".row:not(.head,.list)").forEach((row) => {
    const index = row.querySelector("[data-refresh]").dataset.refresh;
    row.querySelectorAll(".period i").forEach((el, j) => {
      const key = index + "-" + j;
      el.dataset.key = key;
      const old = previous.get(key);
      if (
        old &&
        old !== el.style.width &&
        !matchMedia("(prefers-reduced-motion: reduce)").matches
      )
        el.animate([{ width: old }, { width: el.style.width }], {
          duration: 420,
          easing: "ease-out",
        });
    });
  });
  update();
}
function toast(s) {
  const a = $("aside");
  a.textContent = s;
  a.classList.add("show");
  clearTimeout(timer);
  timer = setTimeout(() => a.classList.remove("show"), 3200);
}
async function load() {
  if (loading) return;
  loading = true;
  try {
    const r = await fetch("/state", { headers: { "If-None-Match": tag } });
    if (r.status === 304) return;
    if (!r.ok) throw Error();
    const raw = await r.text();
    if (raw !== last) {
      state = JSON.parse(raw);
      render();
      last = raw;
      tag = r.headers.get("etag");
    }
  } catch {
    toast("无法连接服务，正在重试");
  } finally {
    loading = false;
  }
}
async function send(path, Index, Schedule) {
  const r = await fetch(path, {
    method: "POST",
    headers: { "X-QuotaLume": "1", "Content-Type": "application/json" },
    body: JSON.stringify({ Index, Schedule }),
  });
  if (!r.ok)
    throw Error(
      r.status === 429
        ? "距离上次采集不足一分钟"
        : r.status === 400
          ? "请输入最多四个不重复的有效时间"
          : "请求失败，请稍后再试",
    );
}
function modal(a, content) {
  $("#modal").innerHTML =
    '<div class="line">' +
    identity(a) +
    '<button aria-label="关闭" data-close>' +
    svg("M6 6l12 12M18 6L6 18") +
    "</button></div>" +
    content;
  $("dialog").showModal();
  update();
}
$$("nav button").forEach(
  (b, i) =>
    (b.onclick = () => {
      if (!state) return;
      $("nav .on").classList.remove("on");
      b.classList.add("on");
      page = i;
      render();
      $("#view").classList.remove("enter");
      void $("#view").offsetWidth;
      $("#view").classList.add("enter");
    }),
);
document.addEventListener("click", async (e) => {
  const b = e.target.closest("button");
  if (!b || !state) return;
  const d = b.dataset,
    all = state.Accounts;
  try {
    if ("close" in d) $("dialog").close();
    if ("sort" in d) {
      const id = +d.sort;
      if (sort === id && dir === -1) {
        sort = 0;
        dir = 1;
      } else {
        dir = sort === id ? -1 : 1;
        sort = id;
      }
      render();
    }
    if ("filter" in d) {
      filter = +d.filter;
      render();
    }
    if ("detail" in d) {
      const a = all[d.detail];
      modal(
        a,
        "<p>" +
          esc(a.Problem || "最近成功采集") +
          " · " +
          date(a.History?.at(-1)?.At) +
          "</p>" +
          limits(a)
            .map(
              (l) =>
                "<h3>" +
                meter(l) +
                "</h3><small>重置时间 " +
                date(l.Reset) +
                "</small>" +
                chart(a, l.Name),
            )
            .join(""),
      );
    }
    if ("edit" in d) {
      const a = all[d.edit];
      modal(
        a,
        '<h2>每日预热时间</h2><p>用逗号分隔，最多四次。清空即关闭。</p><input aria-label="每日预热时间" placeholder="06:00,16:00" maxlength="23" value="' +
          esc(a.Schedule) +
          '"><p>时区 ' +
          esc(state.Zone) +
          '。执行会消耗模型额度，无法保证启动新的重置周期。</p><p id="error" class="warn"></p><button class="primary" data-save="' +
          d.edit +
          '">保存计划</button>',
      );
    }
    if ("save" in d) {
      await send(
        "/schedule",
        +d.save,
        $("#modal input").value.replaceAll("，", ",").replace(/\s/g, ""),
      );
      $("dialog").close();
      toast("计划已保存");
      await load();
    }
    if (b.id === "all" || "refresh" in d) {
      const ids = b.id === "all" ? all.map((_, i) => i) : [+d.refresh];
      const results = await Promise.allSettled(
        ids.map((i) => send("/refresh", i)),
      );
      const failed = results.filter((r) => r.status === "rejected");
      toast(
        failed.length
          ? failed.length + " 个未刷新，" + failed[0].reason.message
          : "已加入刷新队列",
      );
      await load();
    }
  } catch (err) {
    if ($("#error") && $("dialog").open) $("#error").textContent = err.message;
    else toast(err.message);
  }
});
load();
setInterval(update, 1000);
setInterval(() => {
  if (!document.hidden) load();
}, 3000);
