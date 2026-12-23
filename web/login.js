const form = document.querySelector("form"),
  pass = document.querySelector("#password"),
  confirmPass = document.querySelector("#confirm-password"),
  inviteInput = document.querySelector("#invite"),
  reveal = document.querySelector("#reveal"),
  revealConfirm = document.querySelector("#reveal-confirm"),
  tabLogin = document.querySelector("#tab-login"),
  tabRegister = document.querySelector("#tab-register"),
  regFields = document.querySelector("#register-fields"),
  title = document.querySelector("#auth-title"),
  sub = document.querySelector("#auth-sub"),
  submit = form.querySelector("[type=submit]"),
  err = form.querySelector("[role=alert]");
let mode = "login";

document.documentElement.classList.toggle("dark", localStorage.dark === "true");

function setMode(next) {
  mode = next;
  const reg = mode === "register";
  tabLogin.classList.toggle("on", !reg);
  tabLogin.setAttribute("aria-selected", String(!reg));
  tabRegister.classList.toggle("on", reg);
  tabRegister.setAttribute("aria-selected", String(reg));
  regFields.hidden = !reg;
  confirmPass.required = reg;
  inviteInput.required = reg;
  pass.autocomplete = reg ? "new-password" : "current-password";
  pass.placeholder = reg ? "请设置密码（至少 8 位）" : "请输入密码";
  document.querySelector("#username").placeholder = reg
    ? "3-32 位字母/数字/._-"
    : "请输入用户名";
  title.textContent = reg ? "邀请码注册" : "登录额度中心";
  sub.textContent = reg ? "凭管理员发放的一次性邀请码开通账号" : "使用已有账号登录";
  submit.textContent = reg ? "注册并登录" : "登录";
  err.textContent = "";
  resetReveal(reveal, pass, "密码");
  resetReveal(revealConfirm, confirmPass, "确认密码");
}
tabLogin.onclick = () => setMode("login");
tabRegister.onclick = () => setMode("register");

function resetReveal(btn, input, label) {
  input.type = "password";
  btn.setAttribute("aria-label", "显示" + label);
  const slash = btn.querySelector(".slash");
  if (slash) slash.style.display = "block";
}
function bindReveal(btn, input, label) {
  btn.onclick = () => {
    const show = input.type === "password";
    input.type = show ? "text" : "password";
    btn.setAttribute("aria-label", (show ? "隐藏" : "显示") + label);
    const slash = btn.querySelector(".slash");
    if (slash) slash.style.display = show ? "none" : "block";
  };
}
bindReveal(reveal, pass, "密码");
bindReveal(revealConfirm, confirmPass, "确认密码");

form.onsubmit = async (e) => {
  e.preventDefault();
  const username = document.querySelector("#username").value.trim();
  err.textContent = "";
  if (mode === "register") {
    if (pass.value.length < 8) {
      err.textContent = "密码长度至少需要 8 位";
      pass.focus();
      return;
    }
    if (pass.value !== confirmPass.value) {
      err.textContent = "两次输入的密码不一致";
      confirmPass.focus();
      return;
    }
  }
  submit.disabled = true;
  submit.textContent = mode === "register" ? "正在注册…" : "正在登录…";
  try {
    const endpoint = mode === "register" ? "/register" : "/login";
    const payload =
      mode === "register"
        ? {
            Username: username,
            Password: pass.value,
            InviteCode: inviteInput.value.trim(),
          }
        : { Username: username, Password: pass.value };
    const r = await fetch(endpoint, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-QuotaLume": "1" },
      body: JSON.stringify(payload),
    });
    if (r.status === 204) {
      location.replace("/");
      return;
    }
    const text = (await r.text()).trim();
    err.textContent =
      r.status === 429
        ? "尝试次数过多，请稍后再试"
        : mode === "register"
          ? text || "注册失败，请检查信息后重试"
          : r.status === 401
            ? "用户名或密码错误"
            : "登录失败，请稍后再试";
    if (mode === "login") pass.select();
  } catch {
    err.textContent = "无法连接服务，请稍后重试";
  }
  submit.disabled = false;
  submit.textContent = mode === "register" ? "注册并登录" : "登录";
};
