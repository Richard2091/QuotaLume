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
// Simple Icons 13.21.0 · CC0
const paths = [
  "M22.2819 9.8211a5.9847 5.9847 0 0 0-.5157-4.9108 6.0462 6.0462 0 0 0-6.5098-2.9A6.0651 6.0651 0 0 0 4.9807 4.1818a5.9847 5.9847 0 0 0-3.9977 2.9 6.0462 6.0462 0 0 0 .7427 7.0966 5.98 5.98 0 0 0 .511 4.9107 6.051 6.051 0 0 0 6.5146 2.9001A5.9847 5.9847 0 0 0 13.2599 24a6.0557 6.0557 0 0 0 5.7718-4.2058 5.9894 5.9894 0 0 0 3.9977-2.9001 6.0557 6.0557 0 0 0-.7475-7.0729zm-9.022 12.6081a4.4755 4.4755 0 0 1-2.8764-1.0408l.1419-.0804 4.7783-2.7582a.7948.7948 0 0 0 .3927-.6813v-6.7369l2.02 1.1686a.071.071 0 0 1 .038.052v5.5826a4.504 4.504 0 0 1-4.4945 4.4944zm-9.6607-4.1254a4.4708 4.4708 0 0 1-.5346-3.0137l.142.0852 4.783 2.7582a.7712.7712 0 0 0 .7806 0l5.8428-3.3685v2.3324a.0804.0804 0 0 1-.0332.0615L9.74 19.9502a4.4992 4.4992 0 0 1-6.1408-1.6464zM2.3408 7.8956a4.485 4.485 0 0 1 2.3655-1.9728V11.6a.7664.7664 0 0 0 .3879.6765l5.8144 3.3543-2.0201 1.1685a.0757.0757 0 0 1-.071 0l-4.8303-2.7865A4.504 4.504 0 0 1 2.3408 7.872zm16.5963 3.8558L13.1038 8.364 15.1192 7.2a.0757.0757 0 0 1 .071 0l4.8303 2.7913a4.4944 4.4944 0 0 1-.6765 8.1042v-5.6772a.79.79 0 0 0-.407-.667zm2.0107-3.0231l-.142-.0852-4.7735-2.7818a.7759.7759 0 0 0-.7854 0L9.409 9.2297V6.8974a.0662.0662 0 0 1 .0284-.0615l4.8303-2.7866a4.4992 4.4992 0 0 1 6.6802 4.66zM8.3065 12.863l-2.02-1.1638a.0804.0804 0 0 1-.038-.0567V6.0742a4.4992 4.4992 0 0 1 7.3757-3.4537l-.142.0805L8.704 5.459a.7948.7948 0 0 0-.3927.6813zm1.0976-2.3654l2.602-1.4998 2.6069 1.4998v2.9994l-2.5974 1.4997-2.6067-1.4997Z",
];
function logo(n, size = 18) {
  if (!n)
    return svg("M3 3h7v7H3zM14 3h7v7h-7zM3 14h7v7H3zM14 14h7v7h-7z", size);
  if (n === 1)
    return (
      '<svg aria-hidden="true" viewBox="0 0 24 24" width="' +
      size +
      '" height="' +
      size +
      '"><path fill="currentColor" d="' +
      paths[0] +
      '"/></svg>'
    );
  return (
    '<img alt="" width="' +
    size +
    '" height="' +
    size +
    '" src="/' +
    (n === 2 ? "antigravity" : "claude") +
    '.svg">'
  );
}
function icon(a) {
  return a.Provider === "gemini"
    ? '<span class="icon g">' + logo(2, 26) + "</span>"
    : '<span class="icon">' + logo(1, 24) + "</span>";
}
const brand = (a) => (a.Provider === "gemini" ? "Antigravity" : "ChatGPT");
const isCron = (s) => !!s && s.trim().split(/\s+/).length === 5;
const formatSchedule = (s) => {
  if (!s) return "未开启";
  if (isCron(s)) return s;
  return s.split(",")[0] + (s.includes(",") ? " +" + (s.split(",").length - 1) : "");
};
const identity = (a) =>
  '<div class="identity">' +
  icon(a) +
  "<div><b>" +
  esc(a.Name) +
  '</b> <span class="planBadge">' +
  esc(a.Plan || "未识别") +
  "</span><br><small>" +
  brand(a) +
  (a.Group ? " · " + esc(a.Group) : "") +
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
function windowSpan(name) {
  const part = String(name || "").split(" · ").pop().trim();
  if (part === "每周") return 7 * 86400;
  if (part === "每日") return 86400;
  const h = part.match(/^(\d+)\s*小时$/);
  if (h) return Number(h[1]) * 3600;
  const m = part.match(/^(\d+)\s*分钟$/);
  if (m) return Number(m[1]) * 60;
  return 0;
}
function paceMark(l) {
  const span = windowSpan(l?.Name);
  if (!l?.Reset || !span) return "";
  const left = l.Reset - now();
  if (left <= 0) return "";
  const pct = Math.max(0, Math.min(100, (left / span) * 100)).toFixed(2);
  return (
    '<span class="mark" data-mark-reset="' +
    l.Reset +
    '" data-mark-span="' +
    span +
    '" style="left:' +
    pct +
    '%" title="刷新时间进度"></span>'
  );
}
function update() {
  const ts = now();
  $$("[data-reset]").forEach((el) => {
    const s = el.dataset.reset - ts,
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
  $$("[data-mark-reset]").forEach((el) => {
    const left = el.dataset.markReset - ts,
      span = Number(el.dataset.markSpan);
    if (left <= 0 || !span) {
      el.hidden = true;
      return;
    }
    el.hidden = false;
    el.style.left = Math.max(0, Math.min(100, (left / span) * 100)).toFixed(2) + "%";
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
        '%"></i>' +
        paceMark(l) +
        "</div></div>"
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
              '%"></i>' +
              paceMark(l) +
              "</div></div>"
            );
          })
          .join("")
      : "<small>未返回</small>") +
    "</div>"
  );
}
function statusOf(a) {
  const l = min(limits(a));
  const status = a.Disabled
    ? "已暂停"
    : a.Busy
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
  return status;
}
function row(a, i) {
  const status = statusOf(a);
  return (
    '<div class="row">' +
    identity(a) +
    period(a, "5 小时") +
    period(a, "每周") +
    '<button class="plan" data-edit="' +
    i +
    '" title="配置预热计划与模型">' +
    clock +
    esc(formatSchedule(a.Schedule)) +
    "</button>" +
    '<span class="dot ' +
    (status === "正常" ? "" : "warn") +
    '">' +
    status +
    '</span><div class="actions"><button aria-label="刷新额度" data-refresh="' +
    i +
    '"' +
    (a.Busy ? ' class="busy"' : "") +
    (a.Busy || a.Disabled ? " disabled" : "") +
    ">" +
    refresh +
    '</button><button data-detail="' +
    i +
    '">详情</button><button data-user="' +
    i +
    '">管理</button></div></div>'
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
  ["全部账号类型", () => true],
  ["ChatGPT", (a) => a.Provider === "codex"],
  ["Antigravity", (a) => a.Provider === "gemini"],
  ["Claude", () => false],
];
let selectedStatus = "",
  selectedGroup = "";
const columns = ["5 小时剩余", "每周剩余", "预热计划", "状态"];
let hidden = JSON.parse(localStorage.getItem("hiddenV1") || "[]");
function match(a) {
  return (
    filters[filter][1](a) &&
    (!selectedStatus || statusOf(a) === selectedStatus) &&
    (!selectedGroup || (a.Group || "未分组") === selectedGroup) &&
    [a.Name, brand(a), a.Provider, a.Binding, a.Group, a.Plan]
      .join(" ")
      .toLowerCase()
      .includes(query.trim().toLowerCase())
  );
}
function toolbar(all) {
  const groups = [...new Set(all.map((a) => a.Group || "未分组"))];
  if (!groups.includes(selectedGroup)) selectedGroup = "";
  const dropdown = (id, label, list, current) =>
    '<select id="' +
    id +
    '" aria-label="' +
    label +
    '"><option value="">' +
    label +
    "</option>" +
    list
      .map(
        (x) =>
          "<option " +
          (current === x ? "selected" : "") +
          ">" +
          esc(x) +
          "</option>",
      )
      .join("") +
    "</select>";
  return (
    '<div class="tools"><label class="search">' +
    svg("M18 18l4 4M19 11a8 8 0 1 1-16 0 8 8 0 1 1 16 0") +
    '<input id="search" type="search" aria-label="搜索账号" placeholder="搜索账号、编号或套餐" value="' +
    esc(query) +
    '"></label>' +
    '<details class="types"><summary>' +
    logo(filter) +
    filters[filter][0] +
    svg("M6 9l6 6 6-6", 16) +
    '</summary><div class="menu">' +
    filters
      .map(
        ([name, p], i) =>
          '<button data-filter="' +
          i +
          '" class="' +
          (filter === i ? "on" : "") +
          '">' +
          logo(i) +
          name +
          "<small>" +
          (i === 3 ? "未接入" : all.filter(p).length) +
          "</small></button>",
      )
      .join("") +
    "</div></details>" +
    dropdown(
      "status",
      "全部状态",
      ["正常", "偏低", "已耗尽", "异常", "待采集", "刷新中", "已暂停"],
      selectedStatus,
    ) +
    dropdown("groups", "全部分组", groups, selectedGroup) +
    '<button id="clear">清空筛选</button><details class="columns"><summary>' +
    logo(0) +
    '列设置</summary><div class="menu">' +
    columns
      .map(
        (name, i) =>
          '<label><input type="checkbox" data-col="' +
          i +
          '" ' +
          (hidden.includes(i) ? "" : "checked") +
          ">" +
          name +
          "</label>",
      )
      .join("") +
    '</div></details><button id="all" title="刷新筛选结果" aria-label="刷新筛选结果">' +
    refresh +
    "</button></div>"
  );
}
function layout() {
  const table = $("#table");
  columns.forEach((_, i) =>
    table.classList.toggle("hide" + i, hidden.includes(i)),
  );
  const nameCol =
    hidden.includes(0) && hidden.includes(1) ? "1fr" : "minmax(230px, 310px)";
  table.style.setProperty(
    "--cols",
    [
      nameCol,
      ...["1fr", "1fr", "168px", "84px"].filter((_, i) => !hidden.includes(i)),
      "128px",
    ].join(" "),
  );
  localStorage.setItem("hiddenV1", JSON.stringify(hidden));
}
document.addEventListener("click", (e) => {
  for (const d of $$("details[open]"))
    if (!d.contains(e.target)) d.open = false;
});
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") for (const d of $$("details[open]")) d.open = false;
});
function rows() {
  const data = state.Accounts.map((a, i) => ({ a, i })).filter(({ a }) =>
    match(a),
  );
  $("#clear").disabled = !(query || selectedStatus || selectedGroup || filter);
  $("#all").disabled =
    !data.some(({ a }) => !a.Disabled) || state.Accounts.some((a) => a.Busy);
  $("#all").classList.toggle(
    "busy",
    state.Accounts.some((a) => a.Busy),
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
  const start = paginate(data.length);
  $("#table").classList.toggle("vacant", !data.length);
  $("#results").innerHTML =
    data
      .slice(start, start + size)
      .map(({ a, i }) => row(a, i))
      .join("") || emptyAccounts();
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
let adminData = null,
  adminUserFilter = "",
  mustChangePrompted = false;
async function loadAdmin() {
  if (!state?.Admin) return;
  try {
    const r = await fetch("/admin/overview");
    if (r.status === 401) {
      location.replace("/login");
      return;
    }
    if (!r.ok) {
      toast("加载管理后台失败");
      return;
    }
    adminData = await r.json();
    if (page === 2) renderAdmin();
  } catch {
    toast("无法连接管理接口");
  }
}
async function adminPost(path, body) {
  const r = await fetch(path, {
    method: "POST",
    headers: { "X-QuotaLume": "1", "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (r.status === 401) {
    location.replace("/login");
    throw Error("登录已过期");
  }
  if (!r.ok) {
    const msg = (await r.text()).trim();
    throw Error(msg || "操作失败，请稍后重试");
  }
  return r.status === 204 ? null : r.json();
}
function openPasswordModal(forced = false) {
  modal(
    null,
    "<h2>" +
      (forced ? "请先修改临时密码" : "修改密码") +
      '</h2><p>新密码需 8-128 位字符，修改后其他设备会话将失效。</p><label>当前密码<input id="old-pass" type="password" autocomplete="current-password" placeholder="请输入当前密码"></label><label>新密码<input id="new-pass" type="password" autocomplete="new-password" placeholder="请设置新密码（至少 8 位）"></label><label>确认新密码<input id="new-pass2" type="password" autocomplete="new-password" placeholder="请再次输入新密码"></label><p id="error" class="warn"></p><button type="button" class="primary" data-save-pass>确认修改</button>',
  );
  if (forced) {
    $("#modal h2").textContent = "请先修改临时密码";
  } else {
    $("#modal .line h2").textContent = "账户安全";
  }
}
function renderAdmin() {
  if (!adminData) {
    $("#view").innerHTML = '<article><div class="title"><h2>正在加载管理后台…</h2></div></article>';
    return;
  }
  const users = adminData.Users || [];
  const invites = adminData.Invites || [];
  const accs = (adminData.Accounts || []).filter(
    (x) => !adminUserFilter || x.Owner === adminUserFilter,
  );
  const invRows =
    invites
      .map((inv) => {
        const used = !!inv.UsedBy;
        const st = used
          ? '<span class="dot">已使用 · ' + esc(inv.UsedBy) + "</span>"
          : inv.Revoked
            ? '<span class="dot badge-muted">已作废</span>'
            : '<span class="dot warn">未使用</span>';
        return (
          '<div class="admin-row">' +
          '<code class="inv-code">' +
          esc(inv.Code) +
          "</code>" +
          "<span>配额 " +
          inv.MaxAccounts +
          " 个" +
          (inv.Note ? " · " + esc(inv.Note) : "") +
          "</span>" +
          st +
          '<div class="actions">' +
          (!used && !inv.Revoked
            ? '<button type="button" class="outline mini" data-copy-inv="' +
              esc(inv.Code) +
              '">复制</button><button type="button" class="outline mini danger-txt" data-revoke-inv="' +
              esc(inv.Code) +
              '">作废</button>'
            : "<small>" + date(inv.UsedAt || inv.CreatedAt) + "</small>") +
          "</div></div>"
        );
      })
      .join("") || '<div class="title"><small>暂无邀请码</small></div>';

  const userRows =
    users
      .map((u) => {
        const st = u.Disabled
          ? '<span class="dot badge-danger">已冻结</span>'
          : u.MustChangePass
            ? '<span class="dot warn">待改密</span>'
            : '<span class="dot">正常</span>';
        return (
          '<div class="admin-row">' +
          "<div><b>" +
          esc(u.Username) +
          "</b><br><small>最近活跃 " +
          date(u.LastActiveAt) +
          "</small></div>" +
          "<span>已挂 " +
          u.AccountCount +
          " / " +
          u.MaxAccounts +
          " 个" +
          (u.ProblemCount ? ' · <span class="warn">异常 ' + u.ProblemCount + "</span>" : "") +
          "</span>" +
          st +
          '<div class="actions">' +
          '<button type="button" class="outline mini" data-adm-quota="' +
          esc(u.Username) +
          '" data-cur-quota="' +
          u.MaxAccounts +
          '">改配额</button>' +
          '<button type="button" class="outline mini" data-adm-toggle="' +
          esc(u.Username) +
          '" data-cur-dis="' +
          (u.Disabled ? "1" : "0") +
          '">' +
          (u.Disabled ? "解冻" : "冻结") +
          "</button>" +
          '<button type="button" class="outline mini" data-adm-reset="' +
          esc(u.Username) +
          '">重置密码</button>' +
          '<button type="button" class="outline mini danger-txt" data-adm-deluser="' +
          esc(u.Username) +
          '">删除</button>' +
          "</div></div>"
        );
      })
      .join("") || '<div class="title"><small>暂无注册用户</small></div>';

  const accRows =
    accs
      .map((a) => {
        const st = a.Disabled
          ? '<span class="dot badge-muted">已暂停</span>'
          : a.Busy
            ? '<span class="dot warn">刷新中</span>'
            : a.Problem
              ? '<span class="dot warn">异常</span>'
              : '<span class="dot">正常</span>';
        return (
          '<div class="admin-row">' +
          "<div><b>" +
          esc(a.Name) +
          '</b> <span class="planBadge">' +
          esc(a.Owner) +
          "</span><br><small>" +
          (a.Provider === "gemini" ? "Antigravity" : "ChatGPT") +
          (a.Plan ? " · " + esc(a.Plan) : "") +
          (a.Schedule ? " · " + esc(a.Schedule) : "") +
          "</small></div>" +
          "<small>最近采集 " +
          date(a.Checked) +
          "</small>" +
          st +
          '<div class="actions">' +
          '<button type="button" class="outline mini" data-adm-acc="' +
          esc(a.Binding) +
          '" data-adm-act="' +
          (a.Disabled ? "resume" : "pause") +
          '">' +
          (a.Disabled ? "恢复" : "强制暂停") +
          "</button>" +
          '<button type="button" class="outline mini danger-txt" data-adm-acc="' +
          esc(a.Binding) +
          '" data-adm-act="remove" data-adm-name="' +
          esc(a.Name) +
          '" data-adm-owner="' +
          esc(a.Owner) +
          '">移除清理</button>' +
          "</div></div>"
        );
      })
      .join("") || '<div class="title"><small>暂无其他用户的托管账号</small></div>';

  const filterOpts =
    '<option value="">全部用户</option>' +
    users
      .map(
        (u) =>
          '<option value="' +
          esc(u.Username) +
          '" ' +
          (adminUserFilter === u.Username ? "selected" : "") +
          ">" +
          esc(u.Username) +
          "</option>",
      )
      .join("");

  $("#view").innerHTML =
    '<div class="admin-grid">' +
    '<article><div class="title"><h2>一次性邀请码</h2><small>每个邀请码仅限注册一次</small></div>' +
    '<div class="admin-form">' +
    '<input id="inv-quota" type="number" min="1" max="50" value="3" aria-label="默认账号配额" placeholder="配额">' +
    '<input id="inv-note" maxlength="48" aria-label="邀请码备注" placeholder="备注（可选，例如：给张三）">' +
    '<button type="button" class="primary" data-create-inv>生成邀请码</button></div>' +
    invRows +
    "</article>" +
    '<article><div class="title"><h2>注册用户管理</h2><small>共 ' +
    users.length +
    " 位用户 · 冻结会立即下线并暂停名下账号</small></div>" +
    userRows +
    "</article>" +
    '<article><div class="title"><h2>其他用户托管账号</h2><select id="adm-user-filter" aria-label="按用户筛选">' +
    filterOpts +
    "</select></div>" +
    accRows +
    "</article>" +
    "</div>";

  $("#adm-user-filter").onchange = (e) => {
    adminUserFilter = e.target.value;
    renderAdmin();
  };
}
function render() {
  const previous = new Map(
    $$(".period i").map((el) => [el.dataset.key, el.style.width]),
  );
  const all = state.Accounts;
  const isAdmin = !!state.Admin;
  if ($("#adminTab")) $("#adminTab").hidden = !isAdmin || state.Demo;
  if (page === 2 && (!isAdmin || state.Demo)) page = 0;
  $("#logout").hidden = state.Demo;
  if ($("#whoami")) {
    $("#whoami").hidden = state.Demo || !state.User;
    $("#whoami").textContent = state.User || "";
  }
  if ($("#passwdBtn")) $("#passwdBtn").hidden = state.Demo || isAdmin;
  $("#mode").textContent = state.Demo ? "演示模式" : "服务在线";
  const atQuota = !isAdmin && !state.Demo && state.MaxAccounts > 0 && all.length >= state.MaxAccounts;
  const quotaPill =
    !isAdmin && !state.Demo && state.MaxAccounts > 0
      ? '<span class="quota-pill">已挂 ' + all.length + " / " + state.MaxAccounts + " 个</span>"
      : "";
  $("#top").innerHTML =
    "<div><h1>" +
    ["额度总览", "运行记录", "管理后台"][page] +
    "</h1><p>" +
    [
      "每 " +
        state.Interval +
        " 分钟采集 · 最近更新 " +
        date(Math.max(0, ...all.map((a) => a.Checked))),
      "最近 200 条记录 · " + esc(state.Zone),
      "管理一次性邀请码、注册用户配额与其他用户的托管账号（不展示对方凭据）",
    ][page] +
    "</p></div>" +
    (page === 0 && all.length
      ? '<div class="actions">' +
        quotaPill +
        '<div class="desktopSort">' +
        sortButton("最近重置", 3) +
        '</div><button data-add class="primary" ' +
        (atQuota ? "disabled title=\"已达账号数量上限\"" : "") +
        ">＋ 新增账号</button></div>"
      : page === 2
        ? '<div class="actions"><button type="button" class="outline" data-refresh-admin>刷新数据</button></div>'
        : "");
  if (page === 0) {
    const focused = document.activeElement.id === "search",
      caret = $("#search")?.selectionStart;
    $("#view").innerHTML =
      toolbar(all) +
      '<article id="table"><div class="row head"><div>账号名称</div>' +
      sortButton("5 小时剩余", 1) +
      sortButton("每周剩余", 2) +
      '<span class="trend">预热计划</span><span>状态</span><span>操作</span></div>' +
      '<div class="mobileSort">' +
      sortButton("5 小时", 1) +
      sortButton("每周", 2) +
      sortButton("重置时间", 3) +
      '</div><div id="results"></div><footer id="pager"></footer></article>';
    enhance($("#status"));
    enhance($("#groups"));
    $("#status").onchange = (e) => {
      selectedStatus = e.target.value;
      current = 1;
      rows();
    };
    $("#groups").onchange = (e) => {
      selectedGroup = e.target.value;
      current = 1;
      rows();
    };
    $("#clear").onclick = () => {
      query = selectedStatus = selectedGroup = "";
      current = 1;
      filter = 0;
      render();
    };
    $$("[data-col]").forEach(
      (c) =>
        (c.onchange = () => {
          const i = Number(c.dataset.col);
          hidden = c.checked ? hidden.filter((n) => n !== i) : [...hidden, i];
          layout();
        }),
    );
    layout();
    $("#search").oninput = (e) => {
      query = e.target.value;
      current = 1;
      rows();
    };
    if (focused) {
      $("#search").focus();
      $("#search").setSelectionRange(caret, caret);
    }
    rows();
  } else if (page === 2) {
    renderAdmin();
    if (!adminData) loadAdmin();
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
    if (r.status === 401) {
      location.replace("/login");
      return;
    }
    if (r.status === 304) return;
    if (!r.ok) throw Error();
    const raw = await r.text();
    if (raw !== last) {
      if ($("dialog").open || $("details[open]")) return;
      state = JSON.parse(raw);
      state.Accounts ??= [];
      render();
      last = raw;
      tag = r.headers.get("etag");
      if (state.MustChangePass && !mustChangePrompted) {
        mustChangePrompted = true;
        openPasswordModal(true);
      }
    }
  } catch {
    toast("无法连接服务，正在重试");
  } finally {
    loading = false;
  }
}
async function send(path, Index, Schedule, extra = {}) {
  const r = await fetch(path, {
    method: "POST",
    headers: { "X-QuotaLume": "1", "Content-Type": "application/json" },
    body: JSON.stringify({
      Index,
      Schedule,
      Binding: state.Accounts[Index]?.Binding,
      ...extra,
    }),
  });
  if (r.status === 401) {
    location.replace("/login");
    throw Error("登录已过期");
  }
  if (!r.ok) {
    const text = (await r.text()).trim();
    throw Error(
      text ||
        (r.status === 409
          ? "有任务正在执行或账号已变化，请稍后重试"
          : r.status === 507
            ? "账号已移除，目录清理未完成"
            : r.status === 400 && path !== "/schedule"
              ? "请核对账号名称和模型标识"
              : r.status === 429
                ? "距离上次采集不足一分钟"
                : r.status === 400
                  ? "请输入有效的 5 段 Cron（如 0 6,11,16,21 * * *）或旧格式时间（如 06:00,16:00）"
                  : "请求失败，请稍后再试"),
    );
  }
}
function modal(a, content) {
  $("#modal").innerHTML =
    '<div class="line">' +
    (a ? identity(a) : "<h2>新增账号</h2>") +
    '<button aria-label="关闭" data-close>' +
    svg("M6 6l12 12M18 6L6 18") +
    "</button></div>" +
    content;
  if (!$("dialog").open) $("dialog").showModal();
  update();
}
function pickLowestModelJS(list) {
  if (!list || !list.length) return "";
  const score = (m) => {
    const s = ((m.ID || "") + " " + (m.Label || "")).toLowerCase();
    let base = 45;
    if (/(flash-lite|flash_lite|nano|lite|micro)/.test(s)) base = 10;
    else if (/(flash|mini|luna|haiku|spark|hydrogen|small)/.test(s)) base = 20;
    else if (/(helium|carbon|sol|terra)/.test(s)) base = 30;
    else if (/sonnet/.test(s)) base = 40;
    else if (/(neon|astra|pro)/.test(s)) base = 50;
    else if (/(opus|orchestrator|ultra)/.test(s)) base = 60;
    let effort = 2;
    if (/(-low|\(low\))/.test(s)) effort = 0;
    else if (/(-medium|\(medium\))/.test(s)) effort = 3;
    else if (/(-high|\(high\))/.test(s)) effort = 6;
    else if (/(-xhigh|\(xhigh\))/.test(s)) effort = 8;
    return base + effort;
  };
  let best = list[0],
    bestScore = score(list[0]);
  for (let i = 1; i < list.length; i++) {
    const sc = score(list[i]);
    if (sc <= bestScore) {
      bestScore = sc;
      best = list[i];
    }
  }
  return best.ID;
}
function openScheduleModal(idx, expr, selectedModel) {
  const a = state.Accounts[idx];
  if (!a) return;
  const list = a.Models || [];
  let opts = "";
  if (list.length) {
    const effective = selectedModel || pickLowestModelJS(list);
    const hasSelected = list.some((m) => m.ID === effective);
    opts =
      list
        .map(
          (m) =>
            '<option value="' +
            esc(m.ID) +
            '" ' +
            (m.ID === effective ? "selected" : "") +
            ">" +
            esc(m.Label || m.ID) +
            "</option>",
        )
        .join("") +
      (!hasSelected && effective
        ? '<option value="' +
          esc(effective) +
          '" selected>' +
          esc(effective) +
          "（当前）</option>"
        : "");
  } else if (selectedModel) {
    opts =
      '<option value="' +
      esc(selectedModel) +
      '" selected>' +
      esc(selectedModel) +
      "</option>";
  } else {
    opts = '<option value="" selected>请先点击「刷新模型列表」获取</option>';
  }
  const presets = [
    ["默认（6/11/16/21）", "0 6,11,16,21 * * *"],
    ["早晚（6/16）", "0 6,16 * * *"],
    ["工作日 8 点", "0 8 * * 1-5"],
    ["关闭", ""],
  ]
    .map(
      ([label, val]) =>
        '<button type="button" data-cron-preset="' +
        val +
        '">' +
        label +
        "</button>",
    )
    .join("");
  modal(
    a,
    '<h2>定时预热配置</h2><label>预热计划（Cron 表达式）<input id="sched-expr" aria-label="定时预热计划" placeholder="0 6,11,16,21 * * *" maxlength="64" value="' +
      esc(expr || "") +
      '"></label><div class="cron-presets">' +
      presets +
      '</div><div class="field-head"><span>预热模型</span><button type="button" class="outline mini" data-fetch-models="' +
      idx +
      '">刷新模型列表</button></div><select id="sched-model" aria-label="预热模型">' +
      opts +
      "</select><p>" +
      (list.length
        ? "已加载 " + list.length + " 个真实可用模型，默认选中最低级并低推理执行。"
        : "尚未拉取模型列表，点击上方按钮获取真实可用模型。") +
      "</p><p>支持标准 5 段 Cron（分 时 日 月 周，每日最多 24 次）或旧格式 <code>06:00,16:00</code>，清空即关闭。时区 " +
      esc(state.Zone) +
      '，预留 12 秒，已启动的五小时窗口自动跳过。</p><p id="error" class="warn"></p><button class="primary" data-save="' +
      idx +
      '">保存预热配置</button>',
  );
  enhance($("#sched-model"));
}
let oauthTimer = null,
  oauthState = { index: -1, binding: "", mode: "oauth", session: null, sig: "" };
function stopOAuthPoll() {
  if (oauthTimer) {
    clearInterval(oauthTimer);
    oauthTimer = null;
  }
}
function cancelActiveOAuth() {
  const s = oauthState.session;
  oauthState.session = null;
  oauthState.sig = "";
  if (s?.Active && s.ID) {
    fetch("/oauth/cancel", {
      method: "POST",
      headers: { "X-QuotaLume": "1", "Content-Type": "application/json" },
      body: JSON.stringify({ ID: s.ID }),
      keepalive: true,
    }).catch(() => {});
  }
}
async function copyText(text, label) {
  try {
    await navigator.clipboard.writeText(text);
    toast(label);
    return;
  } catch {}
  const ta = document.createElement("textarea");
  ta.value = text;
  ta.style.position = "fixed";
  ta.style.opacity = "0";
  document.body.append(ta);
  ta.select();
  try {
    document.execCommand("copy");
    toast(label);
  } catch {
    toast("复制失败，请手动选中复制");
  }
  ta.remove();
}
async function oauthReq(path, body) {
  const r = await fetch(path, {
    method: "POST",
    headers: { "X-QuotaLume": "1", "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (r.status === 401) {
    location.replace("/login");
    throw Error("登录已过期");
  }
  if (!r.ok) {
    const msg = (await r.text()).trim();
    throw Error(msg || "登录请求失败，请稍后重试");
  }
  return r.status === 204 ? null : r.json();
}
function renderOAuthModal(force = false) {
  const a = state.Accounts[oauthState.index];
  if (!a || a.Binding !== oauthState.binding) return;
  const s = oauthState.session;
  const sig = s
    ? [s.ID, s.Status, s.Mode, s.AuthURL, s.UserCode, s.Message].join("|")
    : "loading|" + oauthState.mode;
  if (!force && sig === oauthState.sig) return;
  oauthState.sig = sig;
  const tabs =
    a.Provider === "codex"
      ? '<div class="oauth-tabs">' +
        '<button type="button" class="' +
        (oauthState.mode === "oauth" ? "on" : "") +
        '" data-oauth-mode="oauth">OAuth 链接 + 回调</button>' +
        '<button type="button" class="' +
        (oauthState.mode === "device" ? "on" : "") +
        '" data-oauth-mode="device">设备码登录</button></div>'
      : "";
  let body = "";
  if (!s || s.Status === "starting") {
    body =
      '<div class="oauth-box"><p>' +
      esc(s?.Message || "正在服务器内生成 OAuth 登录链接…") +
      "</p></div>";
  } else if (s.Status === "ready" && s.NeedsInput) {
    const ph =
      a.Provider === "codex"
        ? "粘贴浏览器跳转后的完整回调 URL（http://localhost:1455/auth/callback?...）"
        : "粘贴授权码或完整回调 URL";
    body =
      '<div class="oauth-box"><small>第一步：复制服务器生成的 OAuth 链接</small>' +
      '<div class="oauth-url">' +
      esc(s.AuthURL) +
      '</div><div class="oauth-row"><button type="button" class="outline" data-copy-url>复制 OAuth 链接</button>' +
      '<button type="button" class="outline" data-oauth-restart>重新生成</button></div>' +
      "<p>请在隔离的干净浏览器（配合代理）中打开上方链接并完成授权，避免暴露本地环境。</p>" +
      '<small>第二步：回填授权结果</small><textarea id="oauth-input" class="oauth-input" rows="3" placeholder="' +
      ph +
      '"></textarea><p id="error" class="warn"></p>' +
      '<button type="button" class="primary" data-oauth-submit>提交授权</button></div>';
  } else if (s.Status === "ready" && !s.NeedsInput) {
    body =
      '<div class="oauth-box"><small>第一步：在干净浏览器中打开验证链接</small>' +
      '<div class="oauth-url">' +
      esc(s.AuthURL) +
      '</div><div class="oauth-row"><button type="button" class="outline" data-copy-url>复制验证链接</button></div>' +
      '<small>第二步：输入一次性设备码</small><div class="oauth-code">' +
      esc(s.UserCode) +
      '</div><div class="oauth-row"><button type="button" class="outline" data-copy-code>复制设备码</button>' +
      '<button type="button" class="outline" data-oauth-restart>重新生成</button></div>' +
      "<p>在干净浏览器完成授权后，页面会自动检测登录成功。</p></div>";
  } else if (s.Status === "submitting") {
    body =
      '<div class="oauth-box"><p>' +
      esc(s.Message || "正在验证授权并保存凭据…") +
      '</p><button type="button" class="primary" disabled>验证中…</button></div>';
  } else if (s.Status === "succeeded") {
    body =
      '<div class="oauth-ok"><b>官方登录成功</b><p>凭据已保存至服务器独立账号目录。</p></div>' +
      (a.Disabled
        ? '<button type="button" class="primary" data-oauth-enable>立即启用并刷新额度</button>'
        : '<button type="button" class="primary" data-oauth-refresh>立即刷新额度</button>');
  } else {
    body =
      '<div class="oauth-box"><p class="warn">' +
      esc(s.Message || "登录未完成或已取消，请重试") +
      '</p><button type="button" class="primary" data-oauth-restart>重新生成链接</button></div>';
  }
  modal(a, "<h2>服务器 OAuth 登录</h2>" + tabs + body);
}
function startOAuthPoll() {
  stopOAuthPoll();
  oauthTimer = setInterval(async () => {
    if (!$("dialog").open || !oauthState.session) {
      stopOAuthPoll();
      return;
    }
    const st = oauthState.session.Status;
    if (st !== "starting" && st !== "ready" && st !== "submitting") {
      stopOAuthPoll();
      return;
    }
    try {
      const r = await fetch(
        "/oauth/status?binding=" + encodeURIComponent(oauthState.binding),
      );
      if (r.status === 401) {
        stopOAuthPoll();
        location.replace("/login");
        return;
      }
      if (!r.ok) return;
      const v = await r.json();
      if (v.ID && v.ID === oauthState.session?.ID) {
        oauthState.session = v;
        renderOAuthModal();
        if (!v.Active) stopOAuthPoll();
      }
    } catch {}
  }, 1500);
}
async function startOAuthFlow(index, mode = "oauth") {
  const a = state.Accounts[index];
  if (!a) return;
  stopOAuthPoll();
  oauthState = {
    index,
    binding: a.Binding,
    mode: a.Provider === "codex" ? mode : "oauth",
    session: null,
    sig: "",
  };
  renderOAuthModal(true);
  try {
    const v = await oauthReq("/oauth/start", {
      Index: index,
      Binding: a.Binding,
      Mode: oauthState.mode,
    });
    if (oauthState.binding !== a.Binding) return;
    oauthState.session = v;
    renderOAuthModal(true);
    if (v.Active) startOAuthPoll();
  } catch (err) {
    oauthState.session = {
      Status: "failed",
      Message: err.message,
      Active: false,
    };
    renderOAuthModal(true);
  }
}
$("dialog").addEventListener("close", () => {
  stopOAuthPoll();
  cancelActiveOAuth();
});
$$("nav button").forEach(
  (b, i) =>
    (b.onclick = () => {
      if (!state) return;
      $("nav .on").classList.remove("on");
      b.classList.add("on");
      page = i;
      render();
      if (page === 2) loadAdmin();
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
    if (b.classList.contains("reset")) {
      $("#clear").click();
      return;
    }
    if ("savePass" in d) {
      const oldPass = $("#old-pass")?.value || "",
        newPass = $("#new-pass")?.value || "",
        newPass2 = $("#new-pass2")?.value || "";
      if (newPass.length < 8) {
        if ($("#error")) $("#error").textContent = "新密码长度至少 8 位";
        return;
      }
      if (newPass !== newPass2) {
        if ($("#error")) $("#error").textContent = "两次输入的新密码不一致";
        return;
      }
      await adminPost("/password", { OldPassword: oldPass, NewPassword: newPass });
      state.MustChangePass = false;
      $("dialog").close();
      toast("密码已修改");
      return;
    }
    if ("refreshAdmin" in d) {
      await loadAdmin();
      toast("已刷新管理后台");
      return;
    }
    if ("createInv" in d) {
      const quota = Number($("#inv-quota")?.value || 3),
        note = ($("#inv-note")?.value || "").trim();
      const inv = await adminPost("/admin/invite", { MaxAccounts: quota, Note: note });
      await copyText(inv.Code, "已生成并复制邀请码 " + inv.Code);
      await loadAdmin();
      return;
    }
    if ("copyInv" in d) {
      await copyText(d.copyInv, "已复制邀请码");
      return;
    }
    if ("revokeInv" in d) {
      await adminPost("/admin/invite/revoke", { Code: d.revokeInv });
      toast("邀请码已作废");
      await loadAdmin();
      return;
    }
    if ("admQuota" in d) {
      modal(
        null,
        "<h2>调整账号配额</h2><p>用户：<b>" +
          esc(d.admQuota) +
          '</b></p><label>最大可挂账号数（1-50）<input id="adm-new-quota" type="number" min="1" max="50" value="' +
          esc(d.curQuota) +
          '"></label><p id="error" class="warn"></p><button type="button" class="primary" data-adm-save-quota="' +
          esc(d.admQuota) +
          '">保存配额</button>',
      );
      $("#modal .line h2").textContent = "用户配额";
      return;
    }
    if ("admSaveQuota" in d) {
      const quota = Number($("#adm-new-quota")?.value || 0);
      await adminPost("/admin/user/update", {
        Username: d.admSaveQuota,
        MaxAccounts: quota,
      });
      $("dialog").close();
      toast("配额已更新");
      await loadAdmin();
      return;
    }
    if ("admToggle" in d) {
      const willDisable = d.curDis !== "1";
      await adminPost("/admin/user/update", {
        Username: d.admToggle,
        Disabled: willDisable,
      });
      toast(willDisable ? "已冻结用户并暂停名下账号" : "已解冻用户");
      await loadAdmin();
      return;
    }
    if ("admReset" in d) {
      const res = await adminPost("/admin/user/reset-password", { Username: d.admReset });
      modal(
        null,
        "<h2>临时密码已生成</h2><p>用户 <b>" +
          esc(d.admReset) +
          '</b> 的旧会话已下线，对方登录后需立即修改密码。</p><div class="oauth-code">' +
          esc(res.Password) +
          '</div><div class="oauth-row"><button type="button" class="primary" data-copy-temp="' +
          esc(res.Password) +
          '">复制临时密码</button></div>',
      );
      $("#modal .line h2").textContent = "重置密码";
      await loadAdmin();
      return;
    }
    if ("copyTemp" in d) {
      await copyText(d.copyTemp, "已复制临时密码");
      return;
    }
    if ("admDeluser" in d) {
      modal(
        null,
        "<h2>删除用户 " +
          esc(d.admDeluser) +
          '？</h2><p class="warn">将立即踢下线并永久删除该用户名下全部账号及磁盘登录凭据，不可恢复。</p><p id="error" class="warn"></p><button type="button" class="primary" data-adm-confirm-del="' +
          esc(d.admDeluser) +
          '">确认彻底删除</button>',
      );
      $("#modal .line h2").textContent = "危险操作";
      return;
    }
    if ("admConfirmDel" in d) {
      await adminPost("/admin/user/delete", { Username: d.admConfirmDel });
      $("dialog").close();
      toast("用户及其托管账号已删除");
      await loadAdmin();
      return;
    }
    if ("admAcc" in d) {
      if (d.admAct === "remove") {
        modal(
          null,
          "<h2>移除并清理托管账号？</h2><p>所属用户：<b>" +
            esc(d.admOwner) +
            "</b> · 账号：<b>" +
            esc(d.admName) +
            '</b></p><p class="warn">将删除该账号及其磁盘登录凭据，不可恢复。</p><p id="error" class="warn"></p><button type="button" class="primary" data-adm-confirm-acc="' +
            esc(d.admAcc) +
            '">确认移除并清理</button>',
        );
        $("#modal .line h2").textContent = "账号治理";
        return;
      }
      await adminPost("/admin/account/action", {
        Binding: d.admAcc,
        Action: d.admAct,
      });
      toast(d.admAct === "pause" ? "已强制暂停该账号" : "已恢复该账号");
      await loadAdmin();
      return;
    }
    if ("admConfirmAcc" in d) {
      await adminPost("/admin/account/action", {
        Binding: d.admConfirmAcc,
        Action: "remove",
      });
      $("dialog").close();
      toast("已移除并清理该账号");
      await loadAdmin();
      return;
    }
    if ("close" in d) $("dialog").close();
    if ("add" in d || "user" in d) {
      const i = "add" in d ? -1 : +d.user,
        a = all[i];
      modal(
        a,
        '<label>账号昵称<input id="nickname" maxlength="30" ' +
          (a && !a.Managed ? "readonly" : "") +
          ' value="' +
          esc(a?.Name || "") +
          '"></label>' +
          (a
            ? ""
            : '<label>所属平台<select id="provider"><option value="codex">ChatGPT</option><option value="gemini">Antigravity</option></select></label>') +
          '<label>分组<input id="group" maxlength="24" placeholder="未分组" value="' +
          esc(a?.Group || "") +
          '"></label>' +
          (a
            ? '<label class="toggle"><input type="checkbox" id="enabled" ' +
              (a.Disabled ? "" : "checked") +
              ">启用采集和已设置的计划</label>"
            : "<p>创建后自动弹出登录窗口；登录完成将自动拉取可用模型并默认选择最低级模型，同时配置默认预热 Cron（<code>0 6,11,16,21 * * *</code>）。</p>") +
          (a?.Managed
            ? '<button type="button" class="outline full" data-oauth="' +
              i +
              '">网页 OAuth 登录 / 重新登录</button>' +
              (!state.Demo
                ? '<details class="cli-fallback"><summary>终端登录备用信息</summary><p>账号目录编号</p><code>' +
                  esc(a.Binding) +
                  "</code><p>或通过主机脚本执行</p><code>/srv/cloudcone/services/quotalume/login.sh " +
                  esc(a.Binding) +
                  "</code></details>"
                : "")
            : "") +
          '<p id="error" class="warn"></p><button class="primary" data-commit="' +
          i +
          '" data-key="' +
          esc(a?.Binding || "") +
          '">' +
          (a ? "保存设置" : "创建并去登录") +
          "</button>" +
          (a?.Managed
            ? '<button class="remove" data-delete="' + i + '">移除账号</button>'
            : ""),
      );
      if (!a) enhance($("#provider"));
    }
    if ("delete" in d) {
      $("dialog").close();
      const a = all[d.delete];
      modal(
        a,
        '<h2>移除此账号？</h2><p>将删除面板中的计划和额度历史。默认保留独立目录。</p><label class="toggle"><input type="checkbox" id="purge">同时永久删除此账号的本地登录文件与会话</label><p id="error" class="warn"></p><button class="primary" data-remove="' +
          d.delete +
          '" data-key="' +
          esc(a.Binding) +
          '">确认移除</button>',
      );
    }
    if ("oauth" in d) {
      await startOAuthFlow(+d.oauth, "oauth");
      return;
    }
    if ("oauthMode" in d) {
      await startOAuthFlow(oauthState.index, d.oauthMode);
      return;
    }
    if ("oauthRestart" in d) {
      await startOAuthFlow(oauthState.index, oauthState.mode);
      return;
    }
    if ("copyUrl" in d) {
      if (oauthState.session?.AuthURL)
        await copyText(oauthState.session.AuthURL, "已复制 OAuth 链接");
      return;
    }
    if ("copyCode" in d) {
      if (oauthState.session?.UserCode)
        await copyText(oauthState.session.UserCode, "已复制设备码");
      return;
    }
    if ("oauthSubmit" in d) {
      const val = ($("#oauth-input")?.value || "").trim();
      if (!val) {
        if ($("#error")) $("#error").textContent = "请先粘贴授权码或回调 URL";
        return;
      }
      b.disabled = true;
      if ($("#error")) $("#error").textContent = "";
      try {
        const v = await oauthReq("/oauth/submit", {
          ID: oauthState.session?.ID,
          Binding: oauthState.binding,
          Input: val,
        });
        oauthState.session = v;
        renderOAuthModal(true);
        if (v.Active) startOAuthPoll();
        else stopOAuthPoll();
      } catch (err) {
        b.disabled = false;
        if ($("#error")) $("#error").textContent = err.message;
      }
      return;
    }
    if ("oauthEnable" in d || "oauthRefresh" in d) {
      const idx = oauthState.index,
        acc = state.Accounts[idx];
      if (!acc) return;
      if ("oauthEnable" in d) {
        await send("/account", idx, undefined, {
          Binding: acc.Binding,
          Name: acc.Name,
          Group: acc.Group,
          Model: acc.Model,
          Disabled: false,
        });
      }
      await send("/refresh", idx);
      $("dialog").close();
      toast(
        "oauthEnable" in d ? "账号已启用并开始采集额度" : "已加入刷新队列",
      );
      await load();
      return;
    }
    if ("commit" in d || "remove" in d) {
      const i = +(d.commit ?? d.remove),
        del = "remove" in d,
        prevBindings = i < 0 ? new Set(all.map((x) => x.Binding)) : null;
      await send(del ? "/remove" : i < 0 ? "/add" : "/account", i, undefined, {
        Binding: d.key,
        Name: del ? all[i].Name : $("#nickname").value,
        Group: $("#group")?.value.trim(),
        Model: i < 0 ? "" : all[i].Model,
        Provider: $("#provider")?.value,
        Disabled: !$("#enabled")?.checked,
        Purge: $("#purge")?.checked,
      });
      $("dialog").close();
      if (i < 0) {
        current = 1;
        filter = 0;
        query = selectedStatus = selectedGroup = "";
        sort = 0;
      }
      await load();
      if (i < 0) {
        const nextIdx = state.Accounts.findIndex(
          (x) => !prevBindings.has(x.Binding),
        );
        if (nextIdx >= 0) {
          toast("账号已创建，正在生成服务器 OAuth 链接");
          await startOAuthFlow(nextIdx, "oauth");
          return;
        }
      }
      toast(del ? "账号已移除" : i < 0 ? "账号已创建" : "设置已保存");
    }
    if ("sort" in d) {
      current = 1;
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
      current = 1;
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
      const idx = +d.edit;
      const a = all[idx];
      openScheduleModal(idx, a.Schedule, a.Model);
    }
    if ("cronPreset" in d) {
      const input = $("#sched-expr");
      if (input) input.value = d.cronPreset;
      return;
    }
    if ("fetchModels" in d) {
      const idx = +d.fetchModels;
      const a = all[idx];
      const keepExpr = $("#sched-expr")?.value ?? a.Schedule;
      b.disabled = true;
      b.textContent = "获取中…";
      if ($("#error")) $("#error").textContent = "";
      try {
        const r = await fetch("/models", {
          method: "POST",
          headers: { "X-QuotaLume": "1", "Content-Type": "application/json" },
          body: JSON.stringify({ Index: idx, Binding: a.Binding }),
        });
        if (r.status === 401) {
          location.replace("/login");
          return;
        }
        if (!r.ok) {
          const msg = (await r.text()).trim();
          throw Error(msg || "获取模型列表失败");
        }
        const data = await r.json();
        a.Models = data.Models || [];
        a.Model = data.Model || a.Model;
        openScheduleModal(idx, keepExpr, a.Model);
        toast("已获取 " + a.Models.length + " 个可用模型");
      } catch (err) {
        b.disabled = false;
        b.textContent = "刷新模型列表";
        if ($("#error")) $("#error").textContent = err.message;
      }
      return;
    }
    if ("save" in d) {
      await send(
        "/schedule",
        +d.save,
        ($("#sched-expr")?.value || "").trim(),
        { Model: $("#sched-model")?.value || "", SetModel: true },
      );
      $("dialog").close();
      toast("预热配置已保存");
      await load();
    }
    if (b.id === "all" || "refresh" in d) {
      const ids =
        b.id === "all"
          ? all
              .map((_, i) => i)
              .filter((i) => !all[i].Disabled && match(all[i]))
          : [+d.refresh];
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
if ($("#passwdBtn")) $("#passwdBtn").onclick = () => openPasswordModal(false);
$("#logout").onclick = async () => {
  try {
    const r = await fetch("/logout", {
      method: "POST",
      headers: { "X-QuotaLume": "1" },
    });
    if (r.ok || r.status === 401) {
      location.replace("/login");
      return;
    }
  } catch {}
  toast("退出失败，请重试");
};
load();
setInterval(update, 1000);
setInterval(() => {
  if (!document.hidden) load();
}, 3000);
