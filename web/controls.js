// 保留原控件的值与 change 事件，键盘与指针共用选择逻辑。
function enhance(select, above = false) {
  const box = document.createElement("details");
  box.className = "picker" + (above ? " above" : "");
  const label = document.createElement("summary"),
    menu = document.createElement("div");
  menu.className = "menu";
  const inDialog = Boolean(select.closest("dialog"));
  if (inDialog) menu.classList.add("floating");
  box.append(label, menu);
  select.hidden = true;
  select.after(box);
  function positionMenu() {
    if (!inDialog || !box.open) return;
    const rect = label.getBoundingClientRect();
    const spaceBelow = window.innerHeight - rect.bottom - 12;
    const spaceAbove = rect.top - 12;
    const openUp = spaceBelow < 220 && spaceAbove > spaceBelow;
    const maxH = Math.min(
      300,
      Math.max(140, (openUp ? spaceAbove : spaceBelow) - 8),
    );
    menu.style.left = rect.left + "px";
    menu.style.width = rect.width + "px";
    menu.style.maxHeight = maxH + "px";
    if (openUp) {
      menu.style.top = "auto";
      menu.style.bottom = window.innerHeight - rect.top + 4 + "px";
      menu.style.transformOrigin = "bottom";
    } else {
      menu.style.bottom = "auto";
      menu.style.top = rect.bottom + 4 + "px";
      menu.style.transformOrigin = "top";
    }
  }
  if (inDialog) {
    box.addEventListener("toggle", positionMenu);
  }
  function draw() {
    const active = select.selectedOptions[0];
    label.innerHTML =
      "<span>" + esc(active.textContent) + "</span>" + svg("M6 9l6 6 6-6", 16);
    label.setAttribute(
      "aria-label",
      (select.getAttribute("aria-label") || "选择") + "，" + active.textContent,
    );
    menu.replaceChildren();
    for (const opt of select.options) {
      const b = document.createElement("button");
      b.type = "button";
      b.className = opt.selected ? "on" : "";
      b.setAttribute("aria-pressed", String(opt.selected));
      b.innerHTML =
        (select.id === "provider" ? logo(opt.index + 1) : "") +
        "<span>" +
        esc(opt.textContent) +
        "</span>" +
        (opt.selected ? svg("M5 12l4 4L19 6", 16) : "");
      b.onclick = () => {
        select.value = opt.value;
        box.open = false;
        draw();
        label.focus();
        select.dispatchEvent(new Event("change", { bubbles: true }));
      };
      menu.append(b);
    }
  }
  draw();
}
document.addEventListener(
  "keydown",
  (e) => {
    const d = e.target.closest("details");
    if (!d) return;
    if (e.key === "Escape") {
      if (d.open) {
        e.preventDefault();
        d.open = false;
        d.querySelector("summary").focus();
      }
      return;
    }
    if (!["ArrowDown", "ArrowUp", "Home", "End"].includes(e.key)) return;
    const list = [...d.querySelectorAll(".menu button,.menu input")];
    if (!list.length) return;
    e.preventDefault();
    const old = list.indexOf(e.target);
    d.open = true;
    const n =
      e.key === "Home"
        ? 0
        : e.key === "End"
          ? list.length - 1
          : old < 0
            ? Math.max(
                0,
                list.findIndex((b) => b.classList.contains("on")),
              )
            : (old + (e.key === "ArrowDown" ? 1 : -1) + list.length) %
              list.length;
    list[n].focus();
  },
  true,
);
document.addEventListener("focusin", (e) => {
  for (const d of document.querySelectorAll("details[open]"))
    if (!d.contains(e.target)) d.open = false;
});
function closeFloatingPickers(e) {
  for (const d of document.querySelectorAll("dialog details.picker[open]")) {
    if (e && e.target instanceof Node && d.contains(e.target)) continue;
    d.open = false;
  }
}
window.addEventListener("resize", () => closeFloatingPickers());
document.addEventListener("scroll", closeFloatingPickers, true);
let current = 1,
  size = [5, 10, 20, 50].includes(Number(localStorage.pageSize))
    ? Number(localStorage.pageSize)
    : 10;
function paginate(total) {
  const pages = Math.max(1, Math.ceil(total / size));
  current = Math.min(pages, Math.max(1, current));
  const start = (current - 1) * size;
  const nav = document.querySelector("#pager");
  const button = (n, t, attr = "") =>
    "<button " +
    attr +
    ' data-pg="' +
    n +
    '" ' +
    (n < 1 || n > pages ? "disabled" : "") +
    ">" +
    t +
    "</button>";
  let items = "";
  for (let i = 1; i <= pages; i++) {
    if (i === 1 || i === pages || Math.abs(i - current) <= 1)
      items += button(i, i, i === current ? 'aria-current="page"' : "");
    else if (Math.abs(i - current) === 2) items += "<span>…</span>";
  }
  nav.innerHTML =
    "<span>" +
    (total ? start + 1 + "–" + Math.min(total, start + size) + " 条，" : "") +
    "共 " +
    total +
    ' 条</span><div class="paging">' +
    button(current - 1, svg("M15 6l-6 6 6 6", 16), 'aria-label="上一页"') +
    items +
    button(current + 1, svg("M9 6l6 6-6 6", 16), 'aria-label="下一页"') +
    '</div><select aria-label="每页条数">' +
    [5, 10, 20, 50]
      .map(
        (n) =>
          '<option value="' +
          n +
          '" ' +
          (n === size ? "selected" : "") +
          ">每页 " +
          n +
          " 条</option>",
      )
      .join("") +
    "</select>";
  const per = nav.querySelector("select");
  per.onchange = () => {
    size = Number(per.value);
    localStorage.pageSize = size;
    current = 1;
    rows();
  };
  enhance(per, true);
  nav.querySelectorAll("button[data-pg]").forEach(
    (b) =>
      (b.onclick = () => {
        current = Number(b.dataset.pg);
        rows();
        if (document.querySelector("#table").getBoundingClientRect().top < 0)
          document.querySelector("#table").scrollIntoView({ block: "start" });
      }),
  );
  return start;
}
function emptyAccounts() {
  const unsupported = filter === 3,
    first = !state.Accounts.length && !unsupported;
  return (
    '<div class="empty"><svg aria-hidden="true" viewBox="0 0 160 114" width="156" height="111"><ellipse cx="80" cy="99" rx="60" ry="7" fill="#657aec" opacity=".1"/><circle cx="79" cy="54" r="51" fill="#8198ff" opacity=".1"/><g transform="rotate(-12 75 60)"><rect x="29" y="22" width="87" height="65" rx="12" fill="#b1c0ff"/></g><rect x="39" y="31" width="87" height="65" rx="12" fill="var(--paper)" stroke="#98adff" stroke-width="2"/><circle cx="62" cy="55" r="9" fill="#849cff"/><path d="M46 79q16-29 32 0" fill="#849cff"/><path d="M86 51h26M86 63h16" stroke="#b9c7fa" stroke-width="5" stroke-linecap="round"/><circle cx="118" cy="82" r="18" fill="#4664ef"/><path d="' +
    (first
      ? "M110 82h16m-8-8v16"
      : "M112 80a5 5 0 1 0 10 0 5 5 0 1 0-10 0m9 4 5 5") +
    '" fill="none" stroke="white" stroke-linecap="round" stroke-width="3"/><path d="M19 47v10m-5-5h10M133 14v12m-6-6h12" stroke="#9bacff" stroke-width="3" stroke-linecap="round"/></svg><h2>' +
    (first
      ? "还没有账号"
      : unsupported
        ? "Claude 暂未接入"
        : "没有符合条件的账号") +
    "</h2><p>" +
    (first
      ? "添加账号并完成官方登录后，即可查看额度和重置时间。"
      : unsupported
        ? "当前可使用 ChatGPT 和 Antigravity。"
        : "试试其他关键词，或清空已有的筛选条件。") +
    "</p>" +
    (first
      ? '<button class="primary" data-add>＋ 新增账号</button>'
      : '<button class="reset">清空筛选</button>') +
    "</div>"
  );
}
