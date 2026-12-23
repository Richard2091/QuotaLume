const form = document.querySelector("form"),
  pass = document.querySelector("#password"),
  reveal = document.querySelector("#reveal");
document.documentElement.classList.toggle("dark", localStorage.dark === "true");
reveal.onclick = () => {
  const show = pass.type === "password";
  pass.type = show ? "text" : "password";
  reveal.setAttribute("aria-label", show ? "隐藏密码" : "显示密码");
  document.querySelector("#slash").style.display = show ? "none" : "block";
};
form.onsubmit = async (e) => {
  e.preventDefault();
  const submit = form.querySelector("[type=submit]"),
    err = form.querySelector("[role=alert]");
  submit.disabled = true;
  submit.textContent = "正在登录…";
  err.textContent = "";
  try {
    const r = await fetch("/login", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-QuotaLume": "1" },
      body: JSON.stringify({
        Username: document.querySelector("#username").value.trim(),
        Password: pass.value,
      }),
    });
    if (r.status === 204) {
      location.replace("/");
      return;
    }
    err.textContent =
      r.status === 429
        ? "尝试次数过多，请稍后再试"
        : r.status === 401
          ? "用户名或密码错误"
          : "登录失败，请稍后再试";
    pass.select();
  } catch {
    err.textContent = "无法连接服务，请稍后重试";
  }
  submit.disabled = false;
  submit.textContent = "登录";
};
