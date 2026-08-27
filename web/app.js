(() => {
  const API = "/api/v1/auth";
  const STORAGE_KEY = "logic_auth_demo";

  const $ = (sel) => document.querySelector(sel);
  const authPanel = $("#authPanel");
  const appPanel = $("#appPanel");
  const logEl = $("#log");
  const toastEl = $("#toast");
  const connStatus = $("#connStatus");

  let state = loadState();

  function loadState() {
    try {
      return JSON.parse(localStorage.getItem(STORAGE_KEY) || "null") || {
        access_token: "",
        refresh_token: "",
        session_id: "",
        user: null,
        expires_at: "",
      };
    } catch {
      return { access_token: "", refresh_token: "", session_id: "", user: null, expires_at: "" };
    }
  }

  function saveState() {
    localStorage.setItem(STORAGE_KEY, JSON.stringify(state));
  }

  function clearState() {
    state = { access_token: "", refresh_token: "", session_id: "", user: null, expires_at: "" };
    saveState();
  }

  function log(msg, data) {
    const ts = new Date().toLocaleTimeString();
    const extra = data === undefined ? "" : "\n" + JSON.stringify(data, null, 2);
    logEl.textContent = `[${ts}] ${msg}${extra}\n\n` + logEl.textContent;
  }

  function toast(message, type = "ok") {
    toastEl.textContent = message;
    toastEl.className = `toast ${type}`;
    clearTimeout(toast._t);
    toast._t = setTimeout(() => toastEl.classList.add("hidden"), 2600);
  }

  async function api(path, { method = "GET", body, auth = false } = {}) {
    const headers = { "Content-Type": "application/json" };
    if (auth) {
      if (!state.access_token) throw new Error("未登录");
      headers.Authorization = `Bearer ${state.access_token}`;
    }
    const res = await fetch(`${API}${path}`, {
      method,
      headers,
      body: body ? JSON.stringify(body) : undefined,
    });
    let payload = null;
    try {
      payload = await res.json();
    } catch {
      payload = null;
    }
    log(`${method} ${path} -> ${res.status}`, payload);
    if (!res.ok) {
      const msg = (payload && payload.message) || res.statusText || "请求失败";
      throw new Error(msg);
    }
    return payload && payload.data !== undefined ? payload.data : payload;
  }

  function applyTokens(tokens, user) {
    state.access_token = tokens.access_token;
    state.refresh_token = tokens.refresh_token;
    state.session_id = tokens.session_id;
    state.expires_at = tokens.expires_at;
    if (user) state.user = user;
    saveState();
    render();
  }

  function renderTokenMeta() {
    const el = $("#tokenMeta");
    el.innerHTML = `
      <div><dt>session_id</dt><dd>${esc(state.session_id || "—")}</dd></div>
      <div><dt>access 过期</dt><dd>${esc(state.expires_at || "—")}</dd></div>
      <div><dt>access_token</dt><dd>${esc(short(state.access_token))}</dd></div>
      <div><dt>refresh_token</dt><dd>${esc(short(state.refresh_token))}</dd></div>
    `;
  }

  function short(s) {
    if (!s) return "—";
    return s.length <= 28 ? s : `${s.slice(0, 14)}…${s.slice(-10)}`;
  }

  function esc(s) {
    return String(s)
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;");
  }

  async function loadMeAndSessions() {
    const me = await api("/me", { auth: true });
    state.user = { id: me.id, username: me.username };
    $("#userLine").textContent = `${me.username} · ver=${me.ver}`;
    saveState();
    renderTokenMeta();
    await loadSessions();
  }

  async function loadSessions() {
    const data = await api("/sessions", { auth: true });
    const list = data.sessions || [];
    const box = $("#sessionList");
    if (!list.length) {
      box.innerHTML = `<p class="muted">暂无活跃会话</p>`;
      return;
    }
    box.innerHTML = list
      .map((s) => {
        const title = s.device_name || "未命名设备";
        const badge = s.current ? `<span class="badge">当前</span>` : "";
        const meta = `${s.ip || "-"} · ${s.user_agent || "-"}<br/>创建 ${fmt(s.created_at)} · 最近 ${fmt(s.last_seen_at)}`;
        const btn = s.current
          ? ""
          : `<button type="button" class="btn danger" data-revoke="${esc(s.id)}">踢下线</button>`;
        return `<div class="session ${s.current ? "current" : ""}">
          <div><strong>${esc(title)}${badge}</strong><div class="meta">${meta}</div></div>
          ${btn}
        </div>`;
      })
      .join("");
  }

  function fmt(v) {
    if (!v) return "-";
    try {
      return new Date(v).toLocaleString();
    } catch {
      return v;
    }
  }

  function showApp(loggedIn) {
    authPanel.classList.toggle("hidden", loggedIn);
    appPanel.classList.toggle("hidden", !loggedIn);
  }

  async function render() {
    if (!state.access_token) {
      showApp(false);
      return;
    }
    showApp(true);
    renderTokenMeta();
    try {
      await loadMeAndSessions();
    } catch (err) {
      toast(err.message, "err");
      if (/invalid|expired|unauthorized|未登录/i.test(err.message)) {
        clearState();
        showApp(false);
      }
    }
  }

  // tabs
  document.querySelectorAll(".tab").forEach((btn) => {
    btn.addEventListener("click", () => {
      document.querySelectorAll(".tab").forEach((b) => b.classList.remove("active"));
      btn.classList.add("active");
      const tab = btn.dataset.tab;
      $("#loginForm").classList.toggle("hidden", tab !== "login");
      $("#registerForm").classList.toggle("hidden", tab !== "register");
    });
  });

  $("#loginForm").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    try {
      const data = await api("/login", {
        method: "POST",
        body: {
          username: fd.get("username"),
          password: fd.get("password"),
          device_name: fd.get("device_name") || guessDevice(),
        },
      });
      applyTokens(data.tokens, data.user);
      toast("登录成功");
    } catch (err) {
      toast(err.message, "err");
    }
  });

  $("#registerForm").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    const username = fd.get("username");
    const password = fd.get("password");
    try {
      await api("/register", { method: "POST", body: { username, password } });
      const data = await api("/login", {
        method: "POST",
        body: { username, password, device_name: guessDevice() },
      });
      applyTokens(data.tokens, data.user);
      toast("注册并登录成功");
    } catch (err) {
      toast(err.message, "err");
    }
  });

  $("#btnRefresh").addEventListener("click", async () => {
    try {
      const tokens = await api("/refresh", {
        method: "POST",
        body: { refresh_token: state.refresh_token },
      });
      applyTokens(tokens, state.user);
      toast("Token 已刷新");
      await loadMeAndSessions();
    } catch (err) {
      toast(err.message, "err");
    }
  });

  $("#btnLogout").addEventListener("click", async () => {
    try {
      await api("/logout", { method: "POST", auth: true });
      clearState();
      showApp(false);
      toast("已登出当前设备");
    } catch (err) {
      toast(err.message, "err");
    }
  });

  $("#btnLogoutAll").addEventListener("click", async () => {
    try {
      await api("/logout-all", { method: "POST", auth: true });
      clearState();
      showApp(false);
      toast("已全设备登出");
    } catch (err) {
      toast(err.message, "err");
    }
  });

  $("#btnReloadSessions").addEventListener("click", async () => {
    try {
      await loadSessions();
      toast("会话已刷新");
    } catch (err) {
      toast(err.message, "err");
    }
  });

  $("#sessionList").addEventListener("click", async (e) => {
    const btn = e.target.closest("[data-revoke]");
    if (!btn) return;
    const id = btn.getAttribute("data-revoke");
    try {
      await api(`/sessions/${id}`, { method: "DELETE", auth: true });
      toast("已踢下线");
      await loadSessions();
    } catch (err) {
      toast(err.message, "err");
    }
  });

  $("#pwdForm").addEventListener("submit", async (e) => {
    e.preventDefault();
    const fd = new FormData(e.target);
    try {
      await api("/change-password", {
        method: "POST",
        auth: true,
        body: {
          old_password: fd.get("old_password"),
          new_password: fd.get("new_password"),
        },
      });
      clearState();
      showApp(false);
      e.target.reset();
      toast("密码已改，请重新登录");
    } catch (err) {
      toast(err.message, "err");
    }
  });

  $("#btnClearLog").addEventListener("click", () => {
    logEl.textContent = "";
  });

  function guessDevice() {
    const ua = navigator.userAgent;
    if (/Edg\//.test(ua)) return "Edge";
    if (/Chrome\//.test(ua)) return "Chrome";
    if (/Firefox\//.test(ua)) return "Firefox";
    if (/Safari\//.test(ua)) return "Safari";
    return "Web";
  }

  async function checkHealth() {
    try {
      const res = await fetch("/healthz");
      if (!res.ok) throw new Error("bad");
      connStatus.textContent = "服务在线";
      connStatus.className = "status ok";
    } catch {
      connStatus.textContent = "服务不可达";
      connStatus.className = "status bad";
    }
  }

  checkHealth();
  render();
})();
