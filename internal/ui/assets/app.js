// ClusterMaster — interaksi UI (SSE, aksi node, wizard deploy).
(function () {
  "use strict";

  const $ = (sel, root) => (root || document).querySelector(sel);
  const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));

  // ------------------------------------------------------------ i18n
  // Kamus diisi server (window.CM_I18N) sesuai bahasa aktif.
  // Placeholder memakai %s / %d, sama seperti katalog Go.
  const I18N = window.CM_I18N || {};
  function tr(key, ...args) {
    let s = I18N[key];
    if (s === undefined) s = key;
    let i = 0;
    return String(s).replace(/%[sd]/g, () => (i < args.length ? String(args[i++]) : ""));
  }

  // ------------------------------------------------------------ toast
  function toast(message, type) {
    const root = $("#toasts");
    if (!root) return;
    const el = document.createElement("div");
    const tone =
      type === "error"
        ? "border-rose-500/40 bg-rose-950/90 text-rose-200"
        : type === "warn"
        ? "border-amber-500/40 bg-amber-950/90 text-amber-100"
        : "border-cyan-500/30 bg-ink-900/95 text-slate-200";
    el.className =
      "pointer-events-auto rounded-xl border px-4 py-3 text-xs shadow-2xl backdrop-blur transition duration-300 " +
      tone;
    el.textContent = message;
    root.appendChild(el);
    requestAnimationFrame(() => {
      el.style.opacity = "1";
    });
    setTimeout(() => {
      el.style.opacity = "0";
      el.style.transform = "translateY(6px)";
      setTimeout(() => el.remove(), 300);
    }, 4200);
  }

  // ------------------------------------------------------------ API
  async function api(method, url, body) {
    const opts = { method, headers: {} };
    if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    const res = await fetch(url, opts);
    let data = null;
    try {
      data = await res.json();
    } catch (_) {
      data = null;
    }
    if (!res.ok) {
      const msg = (data && (data.error || data.message)) || res.statusText || tr("request_failed");
      throw new Error(msg);
    }
    return data;
  }

  // ------------------------------------------------------------ SSE
  let es = null;
  const jobStatusHooks = [];

  function connectSSE() {
    if (es) {
      try {
        es.close();
      } catch (_) {}
    }
    const statusEl = $("#live-status");
    es = new EventSource("/api/events");

    es.onopen = () => {
      if (statusEl) statusEl.innerHTML = '<span class="text-emerald-400">●</span> ' + tr("connected");
    };
    es.onerror = () => {
      if (statusEl) statusEl.innerHTML = '<span class="text-amber-400">●</span> ' + tr("reconnecting");
    };

    const handle = (type) => (ev) => {
      let payload = null;
      try {
        payload = JSON.parse(ev.data);
      } catch (_) {
        return;
      }
      if (type === "job") onJob(payload);
      else if (type === "log") onLog(payload);
      else if (type === "metrics") onMetrics(payload);
      else if (type === "event") onEvent(payload);
      else if (type === "cluster") onCluster(payload);
    };
    ["job", "log", "metrics", "event", "cluster"].forEach((t) => {
      es.addEventListener(t, handle(t));
    });
  }

  function onJob(job) {
    const status = (job.status || "").toLowerCase();
    $$(`[data-job-status="${job.id}"]`).forEach((el) => {
      el.textContent = labelStatus(status);
      el.className = "badge " + statusClass(status);
    });
    $$(`[data-job-progress="${job.id}"]`).forEach((el) => {
      el.style.width = (job.progress || 0) + "%";
    });
    $$(`[data-job-progress-text="${job.id}"]`).forEach((el) => {
      el.textContent = (job.progress || 0) + "%";
    });
    jobStatusHooks.forEach((fn) => fn(job));
    if (status === "success" || status === "failed") {
      const key = "notified-" + job.id;
      if (!sessionStorage.getItem(key)) {
        sessionStorage.setItem(key, "1");
        if (job.cluster_id && location.pathname.startsWith("/clusters/")) {
          setTimeout(() => location.reload(), 700);
        }
        if (status === "success") toast(job.title + " selesai", "ok");
        else toast("Gagal: " + job.title + (job.error ? " — " + job.error : ""), "error");
      }
    }
  }

  const logLevelClass = (l) =>
    l === "ok" || l === "success"
      ? "text-emerald-400"
      : l === "warn" || l === "warning"
      ? "text-amber-400"
      : l === "error"
      ? "text-rose-400"
      : l === "info"
      ? "text-sky-400"
      : "text-slate-400";
  const logLevelLabel = (l) =>
    l === "ok" || l === "success" ? "OK" : l === "warn" || l === "warning" ? "WARN" : l === "error" ? "ERR" : "INFO";

  function onLog(payload) {
    const box = document.getElementById("job-log");
    if (!box || box.dataset.jobId !== payload.job_id) return;
    const e = payload.entry;
    if (box.querySelector(`[data-log-seq="${e.seq}"]`)) return;
    const row = document.createElement("div");
    row.className = "flex gap-3 py-0.5 font-mono text-xs leading-relaxed";
    row.dataset.logSeq = e.seq;
    row.dataset.logLevel = e.level || "";
    const t = new Date(e.time);
    const time = t.toLocaleTimeString("id-ID", { hour12: false });
    row.innerHTML = `<span class="shrink-0 text-slate-600">${time}</span><span class="w-10 shrink-0 font-semibold ${logLevelClass(
      e.level
    )}">${logLevelLabel(e.level)}</span><span class="min-w-0 whitespace-pre-wrap break-words text-slate-300"></span>`;
    row.lastElementChild.textContent = e.message;
    box.appendChild(row);
    box.scrollTop = box.scrollHeight;
  }

  function onMetrics(items) {
    if (!Array.isArray(items)) return;
    items.forEach((m) => {
      $$(`[data-cluster-qps="${m.id}"]`).forEach((el) => (el.textContent = m.qps));
      $$(`[data-cluster-lag="${m.id}"]`).forEach((el) => (el.textContent = Number(m.lag || 0).toFixed(1) + "s"));
      $$(`[data-cluster-conn="${m.id}"]`).forEach((el) => (el.textContent = m.conn));
      docs(`[data-cluster-status="${m.id}"]`, m);
      const page = document.getElementById("cluster-page");
      if (page && page.dataset.clusterId === m.id) {
        setText('[data-metric="qps"]', m.qps);
        setText('[data-metric="conn"]', m.conn);
        setText('[data-metric="lag"]', Number(m.lag || 0).toFixed(1));
        setText('[data-stat="online"]', m.online);
      }
    });
  }

  function docs(selector, m) {
    $$(selector).forEach((el) => {
      const s = (m.status || "").toLowerCase();
      const badge = el.querySelector(".badge") || el;
      if (badge.classList.contains("badge")) {
        badge.className = "badge " + statusClass(s);
        badge.innerHTML = '<span class="h-1.5 w-1.5 rounded-full bg-current"></span>' + labelStatus(s);
      }
    });
  }
  function setText(sel, v) {
    const el = $(sel);
    if (el) el.textContent = v;
  }

  function onEvent(ev) {
    // cukup andalkan reload untuk event detail; di halaman detail tambahkan ke daftar
    const list = $("#event-list");
    if (!list || !ev || !ev.message) return;
    if (location.pathname.startsWith("/clusters/") && !list.querySelector(`[data-event-id="${ev.id}"]`)) {
      const row = document.createElement("div");
      row.className = "px-3";
      row.dataset.eventId = ev.id;
      const color =
        ev.severity === "error" ? "bg-rose-400" : ev.severity === "warning" ? "bg-amber-400" : ev.severity === "success" ? "bg-emerald-400" : "bg-sky-400";
      row.innerHTML = `<div class="flex items-start gap-3 py-3"><span class="mt-1 h-2 w-2 shrink-0 rounded-full ${color}"></span><div class="min-w-0 flex-1"><p class="text-xs leading-relaxed text-slate-300"></p><p class="mt-0.5 text-[11px] text-slate-600">${tr("just_now")}</p></div></div>`;
      row.querySelector("p").textContent = ev.message;
      list.prepend(row);
      while (list.children.length > 12) list.lastElementChild.remove();
    }
  }

  function onCluster(p) {
    if (!p) return;
    if (p.deleted) {
      if (location.pathname.startsWith("/clusters/")) setTimeout(() => (location.href = "/clusters"), 500);
      return;
    }
    const s = (p.status || "").toLowerCase();
    $$(`[data-cluster-status="${p.id}"]`).forEach((el) => {
      const badge = el.querySelector(".badge") || el;
      if (badge.classList.contains("badge")) {
        badge.className = "badge " + statusClass(s);
        badge.innerHTML = '<span class="h-1.5 w-1.5 rounded-full bg-current"></span>' + labelStatus(s);
      }
    });
  }

  const labelStatus = (s) =>
    ({
      healthy: "Healthy",
      degraded: "Degraded",
      deploying: "Deploying",
      offline: "Offline",
      failed: "Failed",
      running: "Running",
      success: "Success",
      online: "Online",
    }[s] || s);
  const statusClass = (s) =>
    "border-slate-600/50 bg-slate-700/30 text-slate-300" &&
    ({
      healthy: "border-emerald-500/30 bg-emerald-500/10 text-emerald-300",
      success: "border-emerald-500/30 bg-emerald-500/10 text-emerald-300",
      online: "border-emerald-500/30 bg-emerald-500/10 text-emerald-300",
      degraded: "border-amber-500/30 bg-amber-500/10 text-amber-300",
      warning: "border-amber-500/30 bg-amber-500/10 text-amber-300",
      deploying: "border-sky-500/30 bg-sky-500/10 text-sky-300",
      running: "border-sky-500/30 bg-sky-500/10 text-sky-300",
      failed: "border-rose-500/30 bg-rose-500/10 text-rose-300",
      error: "border-rose-500/30 bg-rose-500/10 text-rose-300",
    }[s] || "border-slate-600/50 bg-slate-700/30 text-slate-300");

  // ------------------------------------------------------------ actions (buttons)
  function bindActionButtons() {
    $$("[data-action]").forEach((btn) => {
      if (btn.dataset.bound) return;
      btn.dataset.bound = "1";
      btn.addEventListener("click", async () => {
        const action = btn.dataset.action;
        const cluster = btn.dataset.cluster;
        const node = btn.dataset.node || "";
        const labelMap = { start: tr("action_label.start"), stop: tr("action_label.stop"), restart: tr("action_label.restart"), promote: tr("action_label.promote"), rescan: tr("action_label.rescan") };
        if (action === "remove_node") {
          // Nama node diambil dari kartu/baris terdekat untuk ditampilkan pada konfirmasi.
          const card = btn.closest("[data-node-card]") || btn.closest("tr") || btn.parentElement;
          const nodeName = (card && card.dataset.nodeName) || btn.dataset.node || node;
          const ok = await confirmModal(tr("remove_node_confirm", nodeName), tr("remove_node_confirm_body"));
          if (!ok) return;
          btn.disabled = true;
          try {
            const res = await api("POST", `/api/clusters/${cluster}/actions`, { action, node_id: node });
            toast(tr("remove_node_started"), "ok");
            if (res && res.job && res.job.id) {
              sessionStorage.removeItem("notified-" + res.job.id);
            }
          } catch (e) {
            toast(e.message, "error");
            btn.disabled = false;
          }
          return;
        }
        if (action === "promote" || action === "stop" || action === "restart") {
          const ok = await confirmModal(tr("run_action", labelMap[action] || action), tr("run_action_body"));
          if (!ok) return;
        }
        btn.disabled = true;
        try {
          const res = await api("POST", `/api/clusters/${cluster}/actions`, { action, node_id: node });
          toast(tr("action_started", labelMap[action] || action), "ok");
          if (res && res.job && res.job.id && action !== "rescan") {
            sessionStorage.removeItem("notified-" + res.job.id);
          }
        } catch (e) {
          toast(e.message, "error");
          btn.disabled = false;
        }
      });
    });
  }

  // ------------------------------------------------------------ confirm modal
  function confirmModal(title, body) {
    return new Promise((resolve) => {
      const root = $("#modal-root");
      if (!root) {
        resolve(true);
        return;
      }
      root.innerHTML = `
        <div class="fixed inset-0 z-50 grid place-items-center bg-black/60 p-4 backdrop-blur-sm" data-backdrop>
          <div class="card w-full max-w-md p-5">
            <h3 class="text-sm font-semibold text-white"></h3>
            <p class="mt-2 text-xs text-slate-400"></p>
            <div class="mt-5 flex justify-end gap-2">
              <button class="btn btn-ghost btn-xs" data-cancel>${tr("cancel")}</button>
              <button class="btn btn-primary btn-xs" data-confirm>${tr("continue")}</button>
            </div>
          </div>
        </div>`;
      $("h3", root).textContent = title;
      $("p", root).textContent = body || "";
      const close = (v) => {
        root.innerHTML = "";
        resolve(v);
      };
      $("[data-confirm]", root).addEventListener("click", () => close(true));
      $("[data-cancel]", root).addEventListener("click", () => close(false));
      $("[data-backdrop]", root).addEventListener("click", (e) => {
        if (e.target === e.currentTarget) close(false);
      });
    });
  }

  // ------------------------------------------------------------ add node / destroy
  function bindClusterAdmin() {
    $$("[data-add-node]").forEach((btn) => {
      if (btn.dataset.bound) return;
      btn.dataset.bound = "1";
      btn.addEventListener("click", async () => {
        const cid = btn.dataset.addNode;
        const root = $("#modal-root");
        root.innerHTML = `
          <div class="fixed inset-0 z-50 grid place-items-center bg-black/60 p-4 backdrop-blur-sm" data-backdrop>
            <div class="card w-full max-w-md p-5">
              <h3 class="text-sm font-semibold text-white">${tr("add_node_title")}</h3>
              <p class="mt-1 text-xs text-slate-500">${tr("add_node_hint")}</p>
              <div class="mt-4 space-y-3">
                <div><label class="label">${tr("node_name")}</label><input class="input" name="node_name" placeholder="db-4"></div>
                <div><label class="label">${tr("node_host")}</label><input class="input" name="node_host" placeholder="${tr("node_host_ph")}"></div>
                <div><label class="label">${tr("node_port")}</label><input class="input" name="node_port" value="3306"></div>
              </div>
              <p class="mt-3 hidden text-xs text-rose-400" data-error></p>
              <div class="mt-5 flex justify-end gap-2">
                <button class="btn btn-ghost btn-xs" data-cancel>${tr("cancel")}</button>
                <button class="btn btn-primary btn-xs" data-save>${tr("add_node")}</button>
              </div>
            </div>
          </div>`;
        const close = () => (root.innerHTML = "");
        $("[data-cancel]", root).addEventListener("click", close);
        $("[data-backdrop]", root).addEventListener("click", (e) => {
          if (e.target === e.currentTarget) close();
        });
        $("[data-save]", root).addEventListener("click", async () => {
          const node = {
            name: $('[name="node_name"]', root).value.trim(),
            host: $('[name="node_host"]', root).value.trim(),
            port: parseInt($('[name="node_port"]', root).value, 10) || 3306,
          };
          try {
            await api("POST", `/api/clusters/${cid}/actions`, { action: "add_node", node });
            close();
            toast(tr("add_node_started"), "ok");
            setTimeout(() => location.reload(), 900);
          } catch (e) {
            const err = $("[data-error]", root);
            err.textContent = e.message;
            err.classList.remove("hidden");
          }
        });
      });
    });

    $$("[data-destroy]").forEach((btn) => {
      if (btn.dataset.bound) return;
      btn.dataset.bound = "1";
      btn.addEventListener("click", async () => {
        const cid = btn.dataset.destroy;
        const name = btn.dataset.name;
        const ok = await confirmModal(tr("delete_cluster", name), tr("delete_cluster_body"));
        if (!ok) return;
        try {
          await api("POST", `/api/clusters/${cid}/actions`, { action: "destroy" });
          toast(tr("deleting_cluster"), "ok");
        } catch (e) {
          toast(e.message, "error");
        }
      });
    });
  }

  // ------------------------------------------------------------ deploy wizard
  // Pemilih template: memilih template memuat ulang halaman dengan preset.
  function bindTemplatePicker() {
    const sel = document.querySelector("[data-template-picker]");
    if (!sel) return;
    sel.addEventListener("change", () => {
      const id = sel.value;
      const url = new URL(location.href);
      if (id) url.searchParams.set("template", id);
      else url.searchParams.delete("template");
      location.href = url.toString();
    });
  }

  function bindDeploy() {
    const form = $("#deploy-form");
    if (!form) return;

    const typeRadios = $$('input[name="type"]', form);
    const topoRadios = $$('input[name="topology"]', form);
    const modeRadios = $$('input[name="mode"]', form);
    const sshPanel = $("#ssh-panel");
    const nodeList = $("#node-list");
    const rowTemplate = $("#node-row-template");

    const currentType = () => {
      const checked = typeRadios.find((r) => r.checked);
      return checked ? checked.value : "replication";
    };

    function syncTopology() {
      const type = currentType();
      topoRadios.forEach((r) => {
        const label = r.closest("label");
        const visible = label && label.dataset.topoFor === type;
        if (label) label.style.display = visible ? "" : "none";
        if (label) label.hidden = !visible;
        if (!visible && r.checked) r.checked = false;
      });
      // pilih default bila belum ada yang dipilih
      const visibleTops = topoRadios.filter((r) => r.closest("label") && !r.closest("label").hidden);
      if (!visibleTops.some((r) => r.checked) && visibleTops.length) {
        visibleTops[0].checked = true;
      }
    }

    // Tukar select versi MySQL <-> PostgreSQL sesuai tipe cluster.
    function syncVersion() {
      const isPg = currentType().startsWith("postgres_");
      const my = $("#cluster-version");
      const pg = $("#cluster-version-pg");
      if (!my || !pg) return;
      my.classList.toggle("hidden", isPg);
      pg.classList.toggle("hidden", !isPg);
      my.disabled = isPg;
      pg.disabled = !isPg;
    }

    function syncMode() {
      const checked = modeRadios.find((r) => r.checked);
      const mode = checked ? checked.value : "sandbox";
      if (sshPanel) sshPanel.hidden = mode !== "ssh";
      // tampilkan field SSH juga di sandbox? sembunyikan.
    }

    typeRadios.forEach((r) =>
      r.addEventListener("change", () => {
        syncTopology();
        syncVersion();
      })
    );
    modeRadios.forEach((r) => r.addEventListener("change", syncMode));

    $("#add-node-row")?.addEventListener("click", () => {
      const rows = $$("#node-list > div");
      if (rows.length >= 9) {
        toast(tr("max_nodes"), "warn");
        return;
      }
      const frag = rowTemplate.content.cloneNode(true);
      const n = rows.length + 1;
      const nameInput = $('[name="node_name"]', frag);
      if (nameInput) nameInput.value = "db-" + n;
      nodeList.appendChild(frag);
    });

    nodeList?.addEventListener("click", (e) => {
      const rm = e.target.closest("[data-remove-node]");
      if (!rm) return;
      const rows = $$("#node-list > div");
      if (rows.length <= 1) {
        toast(tr("min_nodes"), "warn");
        return;
      }
      rm.closest("div").remove();
    });

    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      const err = $("#deploy-error");
      err.classList.add("hidden");
      const submit = $("#deploy-submit");
      submit.disabled = true;

      // PostgreSQL memakai port bawaan 5432; MySQL 3306.
      const isPg = currentType().startsWith("postgres_");
      const defPort = isPg ? 5432 : 3306;
      const nodes = $$("#node-list > div").map((row) => ({
        name: ($('[name="node_name"]', row).value || "").trim(),
        host: ($('[name="node_host"]', row).value || "").trim(),
        port: parseInt($('[name="node_port"]', row).value, 10) || defPort,
      }));

      const payload = {
        name: ($("#cluster-name").value || "").trim().toLowerCase(),
        type: currentType(),
        engine: currentType().startsWith("postgres_") ? "postgres" : "mysql",
        topology: (topoRadios.find((r) => r.checked) || {}).value || "async",
        version: currentType().startsWith("postgres_")
          ? ($("#cluster-version-pg") || {}).value
          : ($("#cluster-version") || {}).value,
        mode: ((modeRadios.find((r) => r.checked) || {}).value) || "sandbox",
        repl_user: ($("#repl-user").value || "repl").trim(),
        repl_password: ($("#repl-pass").value || "").trim(),
        root_password: ($("#root-pass") ? $("#root-pass").value : "") || "",
        nodes,
        ssh: {
          user: ($("#ssh-user") ? $("#ssh-user").value : "").trim(),
          port: parseInt($("#ssh-port") ? $("#ssh-port").value : "22", 10) || 22,
          password: $("#ssh-pass") ? $("#ssh-pass").value : "",
          key_path: $("#ssh-key") ? $("#ssh-key").value.trim() : "",
        },
      };

      try {
        const res = await api("POST", "/api/clusters", payload);
        const jobId = res.job && res.job.id;
        if (jobId) sessionStorage.removeItem("notified-" + jobId);
        const clusterId = res.cluster && res.cluster.id;
        toast(tr("deploy_started"), "ok");
        setTimeout(() => {
          if (clusterId) location.href = "/clusters/" + clusterId;
          else if (jobId) location.href = "/jobs/" + jobId;
        }, 600);
      } catch (e2) {
        err.textContent = e2.message;
        err.classList.remove("hidden");
        submit.disabled = false;
      }
    });

    syncTopology();
    syncVersion();
    syncMode();
  }

  // ------------------------------------------------------------ user management
  function bindUserManagement() {
    const list = $("#users-list");
    const add = $("[data-user-add]");
    if (!list || !add) return;

    const roleLabel = (role) => role === "admin" ? tr("users.role_admin") : tr("users.role_viewer");
    const render = (users) => {
      list.innerHTML = "";
      if (!users.length) {
        list.innerHTML = `<tr><td colspan="4" class="px-5 py-8 text-center text-slate-500">${tr("users.empty")}</td></tr>`;
        return;
      }
      users.forEach((user) => {
        const row = document.createElement("tr");
        row.className = "text-slate-300";
        const created = user.created_at ? new Date(user.created_at).toLocaleDateString() : "—";
        row.innerHTML = `<td class="px-5 py-3 font-medium text-slate-200"></td><td class="px-5 py-3"><span class="badge"></span></td><td class="px-5 py-3 text-slate-500"></td><td class="px-5 py-3"><div class="flex justify-end gap-2"><button class="btn btn-ghost btn-xs" data-user-edit></button><button class="btn btn-danger btn-xs" data-user-delete></button></div></td>`;
        row.children[0].textContent = user.username;
        row.children[1].firstElementChild.textContent = roleLabel(user.role);
        row.children[1].firstElementChild.className = "badge " + (user.role === "admin" ? "border-violet-400/30 bg-violet-400/10 text-violet-300" : "border-sky-400/30 bg-sky-400/10 text-sky-300");
        row.children[2].textContent = created;
        row.querySelector("[data-user-edit]").textContent = tr("users.edit");
        row.querySelector("[data-user-delete]").textContent = tr("users.delete");
        row.querySelector("[data-user-edit]").addEventListener("click", () => openUserModal(user));
        row.querySelector("[data-user-delete]").addEventListener("click", () => deleteUser(user));
        list.appendChild(row);
      });
    };

    async function load() {
      try {
        const data = await api("GET", "/api/users");
        render(data.users || []);
      } catch (e) {
        list.innerHTML = `<tr><td colspan="4" class="px-5 py-8 text-center text-rose-400"></td></tr>`;
        list.querySelector("td").textContent = e.message;
      }
    }

    function openUserModal(user) {
      const root = $("#modal-root");
      const editing = Boolean(user);
      root.innerHTML = `<div class="fixed inset-0 z-50 grid place-items-center bg-black/60 p-4 backdrop-blur-sm" data-backdrop>
        <div class="card w-full max-w-md p-5">
          <h3 class="text-sm font-semibold text-white">${tr(editing ? "users.edit_title" : "users.add_title")}</h3>
          <p class="mt-1 text-xs text-slate-500">${tr(editing ? "users.edit_hint" : "users.add_hint")}</p>
          <div class="mt-4 space-y-3">
            <div><label class="label" for="user-name">${tr("users.username")}</label><input class="input" id="user-name" value="${editing ? user.username : ""}" ${editing ? "disabled" : ""} autocomplete="username"></div>
            <div><label class="label" for="user-role">${tr("users.role")}</label><select class="input" id="user-role"><option value="viewer" ${editing && user.role === "viewer" ? "selected" : ""}>${tr("users.role_viewer")}</option><option value="admin" ${editing && user.role === "admin" ? "selected" : ""}>${tr("users.role_admin")}</option></select></div>
            <div><label class="label" for="user-password">${tr(editing ? "users.password_optional" : "users.password")}</label><input class="input" id="user-password" type="password" autocomplete="new-password"></div>
          </div>
          <p class="mt-3 hidden text-xs text-rose-400" data-error></p>
          <div class="mt-5 flex justify-end gap-2"><button class="btn btn-ghost btn-xs" data-cancel>${tr("cancel")}</button><button class="btn btn-primary btn-xs" data-save>${tr("users.save")}</button></div>
        </div></div>`;
      const close = () => (root.innerHTML = "");
      $("[data-cancel]", root).addEventListener("click", close);
      $("[data-backdrop]", root).addEventListener("click", (e) => { if (e.target === e.currentTarget) close(); });
      $("[data-save]", root).addEventListener("click", async () => {
        const username = $("#user-name", root).value.trim();
        const password = $("#user-password", root).value;
        const payload = { role: $("#user-role", root).value };
        if (password) payload.password = password;
        try {
          await api(editing ? "PUT" : "POST", editing ? `/api/users/${encodeURIComponent(username)}` : "/api/users", editing ? payload : { ...payload, username, password });
          close();
          toast(tr(editing ? "users.updated" : "users.created_notice"), "ok");
          load();
        } catch (e) {
          const err = $("[data-error]", root);
          err.textContent = e.message;
          err.classList.remove("hidden");
        }
      });
    }

    async function deleteUser(user) {
      if (!(await confirmModal(tr("users.delete_title", user.username), tr("users.delete_hint")))) return;
      try {
        await api("DELETE", `/api/users/${encodeURIComponent(user.username)}`);
        toast(tr("users.deleted"), "ok");
        load();
      } catch (e) { toast(e.message, "error"); }
    }

    add.addEventListener("click", () => openUserModal(null));
    load();
  }

  // ------------------------------------------------------------ custom dashboards
  function bindDashboards() {
    const btn = $("[data-dashboard-add]");
    if (btn) btn.addEventListener("click", async () => { const name = prompt(tr("dashboards.name_prompt")); if (!name) return; try { await api("POST", "/api/dashboards", {name, shared: false, layout: {widgets: ["health", "metrics", "activity"]}}); location.reload(); } catch (e) { toast(e.message, "error"); } });
    $$('[data-dashboard-editor]').forEach((editor) => {
      const grid = $("[data-widget-grid]", editor); let dragged = null;
      $$('[data-widget]', grid).forEach((widget) => { widget.addEventListener("dragstart", () => { dragged = widget; widget.classList.add("is-dragging"); }); widget.addEventListener("dragend", () => { widget.classList.remove("is-dragging"); dragged = null; }); widget.addEventListener("dragover", (e) => { e.preventDefault(); }); widget.addEventListener("drop", (e) => { e.preventDefault(); if (dragged && dragged !== widget) grid.insertBefore(dragged, widget); }); });
      $("[data-dashboard-save]", editor).addEventListener("click", async () => { const layout = {widgets: $$('[data-widget]', grid).map((w) => w.dataset.widget)}; try { await api("PUT", `/api/dashboards/${encodeURIComponent(editor.dataset.dashboardEditor)}`, {layout}); toast(tr("dashboards.saved"), "ok"); } catch (e) { toast(e.message, "error"); } });
    });
  }

  // ------------------------------------------------------------ inventory
  function bindInventory() {
    const btn = $("[data-inventory-add]");
    if (!btn) return;
    btn.addEventListener("click", () => {
      const root = $("#modal-root");
      root.innerHTML = `<div class="fixed inset-0 z-50 grid place-items-center bg-black/60 p-4" data-backdrop><div class="card w-full max-w-md p-5"><h3 class="text-sm font-semibold text-white">${tr("inventory.discover_title")}</h3><div class="mt-4 space-y-3"><input class="input" name="inventory_host" placeholder="192.168.1.10"><input class="input" name="inventory_user" placeholder="ssh user"><input class="input" name="inventory_password" type="password" placeholder="password"></div><p class="mt-3 hidden text-xs text-rose-400" data-error></p><div class="mt-5 flex justify-end gap-2"><button class="btn btn-ghost btn-xs" data-cancel>${tr("cancel")}</button><button class="btn btn-primary btn-xs" data-save>${tr("inventory.scan")}</button></div></div></div>`;
      const close = () => (root.innerHTML = "");
      $("[data-cancel]", root).addEventListener("click", close);
      $("[data-save]", root).addEventListener("click", async () => { try { await api("POST", "/api/inventory/discover", {host: $('[name="inventory_host"]', root).value.trim(), ssh: {user: $('[name="inventory_user"]', root).value.trim(), password: $('[name="inventory_password"]', root).value, port: 22}}); close(); location.reload(); } catch (e) { const err = $("[data-error]", root); err.textContent = e.message; err.classList.remove("hidden"); } });
    });
  }

  // ------------------------------------------------------------ alerts
  function bindAlerts() {
    document.addEventListener("click", async (event) => {
      const btn = event.target.closest("[data-alert-ack]");
      if (!btn) return;
      btn.disabled = true;
      try { await api("POST", `/api/alerts/${encodeURIComponent(btn.dataset.alertAck)}/ack`); toast(tr("alerts.acknowledged"), "ok"); location.reload(); }
      catch (e) { toast(e.message, "error"); btn.disabled = false; }
    });
  }

  // ------------------------------------------------------------ historical metrics
  function bindHistoricalMetrics() {
    const controls = $("[data-metrics-controls]");
    if (!controls) return;
    const clusterID = controls.dataset.metricsControls;
    const range = $("[data-metrics-range]", controls);
    const updated = $("[data-metrics-updated]", controls);
    const refresh = async () => {
      const hours = parseInt(range.value, 10) || 24;
      const from = Math.floor(Date.now() / 1000) - hours * 3600;
      try {
        const data = await api("GET", `/api/clusters/${encodeURIComponent(clusterID)}/metrics?from=${from}&bucket=48`);
        const points = data.points || [];
        const values = {
          qps: points.map((p) => p.qps),
          conn: points.map((p) => p.conn),
          lag: points.map((p) => p.lag),
          cpu: points.map((p) => p.cpu),
        };
        Object.entries(values).forEach(([name, series]) => {
          $$(`[data-metric-series="${name}"]`).forEach((el) => {
            const min = Math.min(...series, 0), max = Math.max(...series, 1);
            const w = 100, h = 28;
            const path = series.map((v, i) => `${i ? "L" : "M"}${series.length > 1 ? (i / (series.length - 1)) * w : 0} ${h - ((v - min) / (max - min || 1)) * (h - 4) - 2}`).join(" ");
            el.setAttribute("d", path || "M0 26 L100 26");
          });
        });
        if (updated) updated.textContent = new Date().toLocaleTimeString();
      } catch (e) { toast(e.message, "error"); }
    };
    range.addEventListener("change", refresh);
    $("[data-metrics-refresh]", controls).addEventListener("click", refresh);
    refresh();
  }

  // ------------------------------------------------------------ settings
  function bindSettings() {
    const form = $("#settings-form");
    if (!form) return;
    form.addEventListener("submit", async (e) => {
      e.preventDefault();
      try {
        const themeRadio = form.querySelector('input[name="theme"]:checked');
        const whUrl = $("#set-webhook-url") ? $("#set-webhook-url").value.trim() : "";
        const whFormat = $("#set-webhook-format") ? $("#set-webhook-format").value : "";
        await api("PUT", "/api/settings", {
          mode: $("#set-mode").value,
          default_version: $("#set-version").value,
          theme: themeRadio ? themeRadio.value : undefined,
          ssh: {
            user: $("#set-ssh-user").value.trim(),
            port: parseInt($("#set-ssh-port").value, 10) || 22,
            password: $("#set-ssh-pass").value,
            key_path: $("#set-ssh-key").value.trim(),
          },
          webhook: {
            url: whUrl,
            format: whFormat,
            enabled: $("#set-webhook-enabled") ? $("#set-webhook-enabled").checked : false,
            only_error: $("#set-webhook-only-error") ? $("#set-webhook-only-error").checked : false,
          },
          backup: {
            encrypt: $("#set-backup-encrypt") ? $("#set-backup-encrypt").checked : false,
            passphrase: $("#set-backup-passphrase") ? $("#set-backup-passphrase").value : "",
          },
          query: {
            read_only: $("#set-query-readonly") ? $("#set-query-readonly").checked : false,
            timeout_seconds: $("#set-query-timeout")
              ? parseInt($("#set-query-timeout").value, 10) || 0
              : 0,
          },
          monitor: {
            enabled: $("#set-monitor-enabled") ? $("#set-monitor-enabled").checked : false,
            interval_seconds: $("#set-monitor-interval")
              ? parseInt($("#set-monitor-interval").value, 10) || 0
              : 0,
          },
          metrics: {
            retention_points: $("#set-metrics-retention") ? parseInt($("#set-metrics-retention").value, 10) || 90 : 90,
          },
          alerts: {
            enabled: $("#set-alerts-enabled") ? $("#set-alerts-enabled").checked : false,
            lag_seconds: $("#set-alert-lag") ? parseFloat($("#set-alert-lag").value) || 0 : 0,
            connections: $("#set-alert-connections") ? parseInt($("#set-alert-connections").value, 10) || 0 : 0,
            cpu_percent: $("#set-alert-cpu") ? parseFloat($("#set-alert-cpu").value) || 0 : 0,
            cooldown_minutes: $("#set-alert-cooldown") ? parseInt($("#set-alert-cooldown").value, 10) || 15 : 15,
          },
          failover: {
            auto: $("#set-failover-auto") ? $("#set-failover-auto").checked : false,
          },
        });
        const msg = $("#settings-msg");
        msg.classList.remove("hidden");
        setTimeout(() => msg.classList.add("hidden"), 2500);
      } catch (err) {
        toast(err.message, "error");
      }
    });
  }

  // ------------------------------------------------------------ jobs page live
  function bindJobs() {
    const log = document.getElementById("job-log");
    if (log && log.dataset.jobStatus === "running") {
      jobStatusHooks.push((job) => {
        if (job.id === log.dataset.jobId && (job.status === "success" || job.status === "failed")) {
          setTimeout(() => location.reload(), 600);
        }
      });
    }
  }

  // --------------------------------------------------- job log viewer
  // Filter level + pencarian teks pada log job, plus salin ke clipboard.
  function bindLogViewer() {
    const levelSel = document.getElementById("log-level");
    const searchInput = document.getElementById("log-search");
    const box = document.getElementById("job-log");
    if (!levelSel && !searchInput) return;

    function applyFilters() {
      const level = levelSel ? levelSel.value : "";
      const q = searchInput ? searchInput.value.trim().toLowerCase() : "";
      const rows = box ? [...box.querySelectorAll("[data-log-seq]")] : [];
      let visible = 0;
      rows.forEach((row) => {
        const rowLevel = (row.dataset.logLevel || "").toLowerCase();
        const text = row.textContent.toLowerCase();
        let show = true;
        if (level && rowLevel !== level) show = false;
        if (show && q && !text.includes(q)) show = false;
        row.classList.toggle("hidden", !show);
        if (show) visible++;
      });
      const count = document.getElementById("log-count");
      if (count) {
        count.textContent = rows.length
          ? tr("log_shown", visible, rows.length)
          : "";
      }
    }

    if (levelSel) levelSel.addEventListener("change", applyFilters);
    if (searchInput) searchInput.addEventListener("input", applyFilters);
    applyFilters();

    const copyBtn = document.getElementById("log-copy");
    if (copyBtn && box) {
      copyBtn.addEventListener("click", async () => {
        const rows = [...box.querySelectorAll("[data-log-seq]")].filter(
          (r) => !r.classList.contains("hidden")
        );
        const text = rows.map((r) => r.textContent.replace(/\s+/g, " ").trim()).join("\n");
        try {
          let ok = false;
          if (navigator.clipboard && navigator.clipboard.writeText) {
            try {
              await navigator.clipboard.writeText(text);
              ok = true;
            } catch (err) {
              ok = false;
            }
          }
          if (!ok) {
            const ta = document.createElement("textarea");
            ta.value = text;
            ta.style.position = "fixed";
            ta.style.opacity = "0";
            document.body.appendChild(ta);
            ta.select();
            ok = document.execCommand("copy");
            document.body.removeChild(ta);
          }
          toast(tr(ok ? "copied" : "copy_failed"), ok ? "success" : "error");
        } catch (err) {
          toast(tr("copy_failed"), "error");
        }
      });
    }
  }

  // --------------------------------------------------- copy to clipboard
  // Tombol dengan atribut data-copy menyalin nilainya ke clipboard dan
  // menampilkan toast singkat. Dipakai di tab koneksi.
  function bindCopyButtons() {
    document.addEventListener("click", async (e) => {
      const btn = e.target.closest("[data-copy]");
      if (!btn) return;
      e.preventDefault();
      const text = btn.getAttribute("data-copy") || "";
      try {
        let ok = false;
        if (navigator.clipboard && navigator.clipboard.writeText) {
          try {
            await navigator.clipboard.writeText(text);
            ok = true;
          } catch (err) {
            ok = false; // izin ditolak / konteks tidak aman -> pakai fallback
          }
        }
        if (!ok) {
          // Fallback untuk konteks non-HTTPS atau tanpa izin clipboard.
          const ta = document.createElement("textarea");
          ta.value = text;
          ta.style.position = "fixed";
          ta.style.opacity = "0";
          document.body.appendChild(ta);
          ta.select();
          ok = document.execCommand("copy");
          document.body.removeChild(ta);
        }
        toast(tr(ok ? "copied" : "copy_failed"), ok ? "success" : "error");
      } catch (err) {
        toast(tr("copy_failed"), "error");
      }
    });
  }

  // ------------------------------------------------------------ init
  document.addEventListener("DOMContentLoaded", () => {
    bindActionButtons();
    bindClusterAdmin();
    bindDeploy();
    bindTemplatePicker();
    bindSettings();
    bindUserManagement();
    bindHistoricalMetrics();
    bindAlerts();
    bindInventory();
    bindDashboards();
    bindJobs();
    bindLogViewer();
    bindCopyButtons();
    connectSSE();
  });

  window.ClusterMaster = { api, toast, tr };
})();
