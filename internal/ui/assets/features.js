// ClusterMaster — fitur lanjutan: konfigurasi, query console, switchover, backup.
(function () {
  "use strict";

  const $ = (sel, root) => (root || document).querySelector(sel);
  const $$ = (sel, root) => Array.from((root || document).querySelectorAll(sel));
  const api = (m, u, b) => window.ClusterMaster.api(m, u, b);
  const toast = (msg, type) => window.ClusterMaster.toast(msg, type);
  const tr = (key, ...args) => window.ClusterMaster.tr(key, ...args);

  // ------------------------------------------------------------ config editor
  function bindConfigEditor() {
    const panel = $("#config-panel");
    if (!panel) return;
    const clusterID = panel.dataset.clusterId;
    const nodeID = panel.dataset.nodeId;
    const inputs = () => $$(".config-input", panel);
    const saveBtn = $("#config-save");
    const resetBtn = $("#config-reset");
    const cats = $("#config-categories");

    function dirty() {
      return inputs().filter((el) => el.value !== el.dataset.original);
    }
    function refresh() {
      const list = dirty();
      if (saveBtn) {
        saveBtn.disabled = list.length === 0;
        saveBtn.textContent = list.length ? tr("save_n_changes", list.length) : tr("save_changes");
      }
      inputs().forEach((el) => {
        const row = el.closest(".config-row");
        if (row) row.classList.toggle("is-dirty", el.value !== el.dataset.original);
      });
    }

    inputs().forEach((el) => el.addEventListener("input", refresh));
    inputs().forEach((el) => el.addEventListener("change", refresh));

    cats?.addEventListener("click", (e) => {
      const btn = e.target.closest("[data-category]");
      if (!btn) return;
      $$(".chip", cats).forEach((c) => c.classList.remove("chip-active"));
      btn.classList.add("chip-active");
      const cat = btn.dataset.category;
      $$(".config-row", panel).forEach((row) => {
        row.style.display = cat === "all" || row.dataset.category === cat ? "" : "none";
      });
    });

    saveBtn?.addEventListener("click", async () => {
      const changes = dirty().map((el) => ({ name: el.dataset.name, value: el.value }));
      if (!changes.length) return;
      saveBtn.disabled = true;
      try {
        await api("PUT", `/api/clusters/${clusterID}/nodes/${nodeID}/config`, { changes });
        inputs().forEach((el) => (el.dataset.original = el.value));
        refresh();
        toast(`${changes.length} variabel diterapkan`, "ok");
        setTimeout(() => location.reload(), 1200);
      } catch (e) {
        toast(e.message, "error");
        refresh();
      }
    });

    resetBtn?.addEventListener("click", async () => {
      try {
        await api("DELETE", `/api/clusters/${clusterID}/nodes/${nodeID}/config`);
        toast(tr("override_cleared"), "ok");
        setTimeout(() => location.reload(), 800);
      } catch (e) {
        toast(e.message, "error");
      }
    });
  }

  // ------------------------------------------------------------ switchover
  function bindSwitchover() {
    const btn = $("#switchover-run");
    const sel = $("#switchover-node");
    if (!btn) return;
    btn.addEventListener("click", async () => {
      if (!sel || !sel.value) return;
      const name = sel.options[sel.selectedIndex].textContent;
      if (!confirm(tr("make_primary", name))) return;
      btn.disabled = true;
      try {
        const res = await api("POST", `/api/clusters/${btn.dataset.cluster}/switchover`, { node_id: sel.value });
        if (res.job) sessionStorage.removeItem("notified-" + res.job.id);
        toast(tr("switchover_started"), "ok");
        setTimeout(() => location.reload(), 1500);
      } catch (e) {
        toast(e.message, "error");
        btn.disabled = false;
      }
    });
  }

  // ------------------------------------------------------------ promote buttons
  // Tombol promosi pada panel failover: memakai endpoint switchover yang sama.
  function bindFailoverPromote() {
    $$("[data-failover-promote]").forEach((btn) => {
      if (btn.dataset.bound) return;
      btn.dataset.bound = "1";
      btn.addEventListener("click", async () => {
        const node = btn.dataset.failoverPromote;
        const cluster = btn.dataset.cluster;
        if (!confirm(tr("failover_confirm"))) return;
        btn.disabled = true;
        try {
          const res = await api("POST", `/api/clusters/${cluster}/switchover`, { node_id: node });
          if (res.job) sessionStorage.removeItem("notified-" + res.job.id);
          toast(tr("failover_started"), "ok");
          setTimeout(() => location.reload(), 1600);
        } catch (e) {
          toast(e.message, "error");
          btn.disabled = false;
        }
      });
    });
  }

  function bindPromote() {
    $$("[data-promote]").forEach((btn) => {
      if (btn.dataset.bound) return;
      btn.dataset.bound = "1";
      btn.addEventListener("click", async () => {
        const node = btn.dataset.promote;
        const cluster = btn.dataset.cluster;
        const name = btn.dataset.nodeName || "node";
        if (!confirm(tr("make_primary", name) + "\n\n" + tr("make_primary_body"))) return;
        btn.disabled = true;
        try {
          const res = await api("POST", `/api/clusters/${cluster}/switchover`, { node_id: node });
          if (res.job) sessionStorage.removeItem("notified-" + res.job.id);
          toast(tr("switchover_started"), "ok");
          setTimeout(() => location.reload(), 1600);
        } catch (e) {
          toast(e.message, "error");
          btn.disabled = false;
        }
      });
    });
  }

  // ------------------------------------------------------------ query console
  function bindQueryConsole() {
    const root = $("#query-console");
    if (!root) return;
    const clusterID = root.dataset.clusterId;
    const input = $("#query-input");
    const runBtn = $("#query-run");
    const nodeSel = $("#query-node");
    const out = $("#query-result");
    if (!input || !runBtn || !out) return;

    const setNode = (id) => {
      if (!nodeSel || !id) return;
      const opt = [...nodeSel.options].find((o) => o.value === id);
      if (opt) nodeSel.value = id;
    };

    // tombol query pada kartu node lain memilih node tersebut
    $$("[data-query-node]").forEach((btn) => {
      btn.addEventListener("click", () => {
        setNode(btn.dataset.queryNode);
        input.focus();
        input.scrollIntoView({ behavior: "smooth", block: "center" });
      });
    });

    $$("[data-sql]", root).forEach((btn) => {
      btn.addEventListener("click", () => {
        input.value = btn.dataset.sql;
        input.focus();
      });
    });

    async function run() {
      const statement = input.value.trim();
      if (!statement) return;
      runBtn.disabled = true;
      out.innerHTML = `<div class="rounded-xl border border-white/10 bg-white/[0.02] px-4 py-3 text-xs text-slate-400">${tr("query_running")}</div>`;
      try {
        const res = await api("POST", `/api/clusters/${clusterID}/query`, {
          node_id: nodeSel ? nodeSel.value : "",
          statement,
        });
        renderResult(res.result);
      } catch (e) {
        out.innerHTML = `<div class="rounded-xl border border-rose-500/30 bg-rose-500/10 px-4 py-3"><p class="text-xs font-semibold text-rose-300">${tr("query_failed")}</p><p class="mono mt-1 whitespace-pre-wrap break-words text-rose-200/90" data-error-text></p></div>`;
        const t = $("[data-error-text]", out);
        if (t) t.textContent = e.message;
      } finally {
        runBtn.disabled = false;
      }
    }

    function renderResult(r) {
      if (!r) return;
      const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" }[c]));

      // Batch: tampilkan setiap pernyataan sebagai blok tersendiri.
      if (r.kind === "batch" && Array.isArray(r.results) && r.results.length) {
        const parts = [
          `<div class="flex flex-wrap items-center gap-2 text-[11px] text-slate-500">
             <span class="badge border-cyan-400/30 bg-cyan-400/10 text-cyan-300">${tr("query_batch")}</span>
             <span>${r.results.length} ${tr("query_batch_statements")}</span>
             <span>·</span>
             <span>${Number(r.duration_ms || 0).toFixed(1)} ms</span>
           </div>`,
        ];
        r.results.forEach((sub, i) => {
          let head = `<div class="mt-3 flex flex-wrap items-center gap-2 text-[11px] text-slate-500">
            <span class="badge border-white/10 bg-white/5 text-slate-400">#${i + 1}</span>
            <code class="max-w-full truncate font-mono text-slate-300">${esc(sub.statement || "")}</code>`;
          if (sub.kind === "select") head += `<span>· ${sub.row_count} ${tr("unit.rows")}</span>`;
          else head += `<span>· ${sub.affected} ${tr("unit.rows_affected")}</span>`;
          head += `</div>`;
          let body = "";
          if (sub.columns && sub.columns.length) {
            body += `<div class="mt-1 overflow-x-auto scroll-thin rounded-xl border border-white/10"><table class="w-full min-w-max text-left text-xs"><thead class="border-b border-white/10 bg-white/[0.03]"><tr>`;
            sub.columns.forEach((c) => (body += `<th class="whitespace-nowrap px-3 py-2 font-semibold text-slate-300">${esc(c)}</th>`));
            body += `</tr></thead><tbody class="divide-y divide-white/5">`;
            if (!sub.rows || !sub.rows.length) {
              body += `<tr><td colspan="${sub.columns.length}" class="px-3 py-4 text-center text-slate-500">${tr("rows_zero")}</td></tr>`;
            } else {
              sub.rows.forEach((row) => {
                body += `<tr class="hover:bg-white/[0.02]">`;
                row.forEach((v) => (body += `<td class="whitespace-nowrap px-3 py-1.5 font-mono text-slate-300">${v === "" ? '<span class="text-slate-600">NULL</span>' : esc(v)}</td>`));
                body += `</tr>`;
              });
            }
            body += `</tbody></table></div>`;
          }
          parts.push(head + body);
        });
        out.innerHTML = parts.join("");
        return;
      }

      let html = `<div class="flex flex-wrap items-center gap-2 text-[11px] text-slate-500">
        <span class="badge border-emerald-500/30 bg-emerald-500/10 text-emerald-300">OK</span>
        <span>${esc(r.node_name)}</span><span>·</span>
        <span>${Number(r.duration_ms || 0).toFixed(1)} ms</span>`;
      if (r.kind === "select") html += `<span>· ${r.row_count} ${tr("unit.rows")}</span>`;
      else html += `<span>· ${r.affected} ${tr("unit.rows_affected")}</span>`;
      if (r.truncated) html += `<span class="text-amber-400">· ${tr("truncated")}</span>`;
      html += `</div>`;

      if (r.columns && r.columns.length) {
        html += `<div class="mt-2 overflow-x-auto scroll-thin rounded-xl border border-white/10"><table class="w-full min-w-max text-left text-xs"><thead class="border-b border-white/10 bg-white/[0.03]"><tr>`;
        r.columns.forEach((c) => (html += `<th class="whitespace-nowrap px-3 py-2 font-semibold text-slate-300">${esc(c)}</th>`));
        html += `</tr></thead><tbody class="divide-y divide-white/5">`;
        if (!r.rows || !r.rows.length) {
          html += `<tr><td colspan="${r.columns.length}" class="px-3 py-4 text-center text-slate-500">${tr("rows_zero")}</td></tr>`;
        } else {
          r.rows.forEach((row) => {
            html += `<tr class="hover:bg-white/[0.02]">`;
            row.forEach((v) => (html += `<td class="whitespace-nowrap px-3 py-1.5 font-mono text-slate-300">${v === "" ? '<span class="text-slate-600">NULL</span>' : esc(v)}</td>`));
            html += `</tr>`;
          });
        }
        html += `</tbody></table></div>`;
      }
      out.innerHTML = html;
    }

    runBtn.addEventListener("click", run);
    input.addEventListener("keydown", (e) => {
      if ((e.ctrlKey || e.metaKey) && e.key === "Enter") {
        e.preventDefault();
        run();
      }
    });

    // Riwayat query: klik entri untuk mengisi ulang kotak statement.
    $$("[data-history-sql]", root).forEach((btn) => {
      btn.addEventListener("click", () => {
        input.value = btn.dataset.historySql || "";
        input.focus();
        input.scrollIntoView({ behavior: "smooth", block: "center" });
      });
    });

    // Tombol hapus riwayat.
    const clearBtn = $("#query-history-clear");
    if (clearBtn) {
      clearBtn.addEventListener("click", async () => {
        try {
          await api("DELETE", "/api/query-history");
          const list = clearBtn.closest("div.mt-5");
          if (list) list.remove();
        } catch (e) {
          toast(e.message, "error");
        }
      });
    }
  }

  // ------------------------------------------------------------ backup
  function bindBackup() {
    const runBtn = $("#backup-run");
    if (runBtn) {
      runBtn.addEventListener("click", async () => {
        const target = $("#backup-target");
        if (!target || !target.value) return;
        const dbs = ($("#backup-databases")?.value || "")
          .split(",")
          .map((s) => s.trim())
          .filter(Boolean);
        runBtn.disabled = true;
        try {
          const res = await api("POST", `/api/clusters/${runBtn.dataset.cluster}/backups`, {
            target_id: target.value,
            databases: dbs,
          });
          if (res.job) sessionStorage.removeItem("notified-" + res.job.id);
          toast(tr("backup_started"), "ok");
          setTimeout(() => location.reload(), 1500);
        } catch (e) {
          toast(e.message, "error");
          runBtn.disabled = false;
        }
      });
    }

    $$("[data-restore]").forEach((btn) => {
      if (btn.dataset.bound) return;
      btn.dataset.bound = "1";
      btn.addEventListener("click", async () => {
        if (!confirm(tr("restore_confirm", btn.dataset.file))) return;
        btn.disabled = true;
        try {
          const res = await api("POST", `/api/backups/${btn.dataset.restore}/restore`, { cluster_id: btn.dataset.cluster });
          if (res.job) sessionStorage.removeItem("notified-" + res.job.id);
          toast(tr("restore_started"), "ok");
        } catch (e) {
          toast(e.message, "error");
          btn.disabled = false;
        }
      });
    });

    $$("[data-run-schedule]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          await api("POST", `/api/schedules/${btn.dataset.runSchedule}/run`, {});
          toast(tr("schedule_run"), "ok");
        } catch (e) {
          toast(e.message, "error");
        }
      });
    });

    $$("[data-toggle-schedule]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        const enabled = btn.dataset.enabled !== "true";
        try {
          await api("PUT", `/api/schedules/${btn.dataset.toggleSchedule}`, { enabled });
          setTimeout(() => location.reload(), 400);
        } catch (e) {
          toast(e.message, "error");
        }
      });
    });

    $$("[data-delete-schedule]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        if (!confirm(tr("delete_schedule"))) return;
        try {
          await api("DELETE", `/api/schedules/${btn.dataset.deleteSchedule}`);
          toast(tr("schedule_deleted"), "ok");
          setTimeout(() => location.reload(), 500);
        } catch (e) {
          toast(e.message, "error");
        }
      });
    });
  }

  // ------------------------------------------------------------ backup target modal
  const TARGET_FIELDS = {
    local: ["path"],
    nfs: ["path"],
    s3: ["bucket", "prefix", "region", "endpoint", "access_key", "secret_key"],
    sftp: ["host", "port", "user", "password", "key_path", "dir"],
  };

  function targetModal(existing) {
    const root = $("#modal-root");
    if (!root) return;
    const isEdit = !!existing;
    const t = existing || { name: "", type: "local", enabled: true };
    root.innerHTML = `
      <div class="fixed inset-0 z-50 grid place-items-center overflow-y-auto bg-black/60 p-4 backdrop-blur-sm" data-backdrop>
        <div class="card my-8 w-full max-w-2xl p-5">
          <div class="flex items-start justify-between">
            <div>
              <h3 class="text-sm font-semibold text-white">${isEdit ? tr("edit_target") : tr("new_target")}</h3>
              <p class="mt-1 text-xs text-slate-500">${tr("target_purpose")}</p>
            </div>
            <button class="btn btn-ghost btn-xs" data-close>✕</button>
          </div>
          <div class="mt-4 grid gap-3 sm:grid-cols-2">
            <div class="sm:col-span-2"><label class="label">${tr("target_name")}</label><input class="input" data-f="name" placeholder="${tr("target_name_ph")}"></div>
            <div>
              <label class="label">${tr("target_type")}</label>
              <select class="input" data-f="type">
                <option value="local">${tr("target_local")}</option>
                <option value="nfs">${tr("target_nfs")}</option>
                <option value="s3">${tr("target_s3")}</option>
                <option value="sftp">${tr("target_sftp")}</option>
              </select>
            </div>
            <div class="flex items-end">
              <label class="flex cursor-pointer items-center gap-2 text-xs text-slate-300">
                <input type="checkbox" data-f="enabled" class="h-4 w-4 rounded border-white/20 bg-ink-950">
                ${tr("target_enabled")}
              </label>
            </div>
          </div>
          <div class="mt-3 grid gap-3 sm:grid-cols-2" data-fields></div>
          <p class="mt-3 hidden rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-300" data-error></p>
          <div class="mt-5 flex justify-end gap-2">
            <button class="btn btn-ghost btn-xs" data-close>${tr("cancel")}</button>
            <button class="btn btn-primary btn-xs" data-save>${isEdit ? tr("save") : tr("create_target")}</button>
          </div>
        </div>
      </div>`;

    const fieldLabels = {
      path: tr("f.path"), bucket: tr("f.bucket"), prefix: tr("f.prefix"), region: tr("f.region"),
      endpoint: tr("f.endpoint"), access_key: tr("f.access_key"), secret_key: tr("f.secret_key"),
      host: tr("f.host"), port: tr("f.port"), user: tr("f.user"), password: tr("f.password"),
      key_path: tr("f.key_path"), dir: tr("f.dir"),
    };
    const fieldTypes = { secret_key: "password", password: "password", key_path: "text" };

    function renderFields() {
      const type = $('[data-f="type"]', root).value;
      const box = $("[data-fields]", root);
      box.innerHTML = TARGET_FIELDS[type]
        .map((f) => {
          const wide = ["path", "endpoint", "prefix", "dir", "key_path"].includes(f) ? 'style="grid-column: span 2"' : "";
          const val = t[f] ?? (f === "port" ? 22 : "");
          return `<div ${wide}><label class="label">${fieldLabels[f] || f}</label>
            <input class="input" data-f="${f}" type="${fieldTypes[f] || (f === "port" ? "number" : "text")}" value="${val ?? ""}"></div>`;
        })
        .join("");
    }

    $('[data-f="type"]', root).value = t.type;
    $('[data-f="name"]', root).value = t.name;
    $('[data-f="enabled"]', root).checked = t.enabled !== false;
    renderFields();
    $('[data-f="type"]', root).addEventListener("change", renderFields);

    const close = () => (root.innerHTML = "");
    $$("[data-close]", root).forEach((b) => b.addEventListener("click", close));
    $("[data-backdrop]", root).addEventListener("click", (e) => {
      if (e.target === e.currentTarget) close();
    });

    $("[data-save]", root).addEventListener("click", async () => {
      const payload = {
        name: $('[data-f="name"]', root).value.trim(),
        type: $('[data-f="type"]', root).value,
        enabled: $('[data-f="enabled"]', root).checked,
      };
      $$("[data-fields] [data-f]", root).forEach((el) => {
        const f = el.dataset.f;
        payload[f] = f === "port" ? parseInt(el.value, 10) || 22 : el.value;
      });
      const errBox = $("[data-error]", root);
      try {
        if (isEdit) await api("PUT", `/api/backup-targets/${t.id}`, payload);
        else await api("POST", "/api/backup-targets", payload);
        close();
        toast(isEdit ? tr("target_updated") : tr("target_created"), "ok");
        setTimeout(() => location.reload(), 500);
      } catch (e) {
        errBox.textContent = e.message;
        errBox.classList.remove("hidden");
      }
    });
  }

  function bindBackupTargets() {
    $("#target-new")?.addEventListener("click", () => targetModal(null));
    $("#target-new-empty")?.addEventListener("click", () => targetModal(null));
    $$("[data-edit-target]").forEach((btn) => {
      btn.addEventListener("click", async () => {
        try {
          const res = await api("GET", `/api/backup-targets/${btn.dataset.editTarget}`);
          targetModal(res.target);
        } catch (e) {
          toast(e.message, "error");
        }
      });
    });
    $("#schedule-new")?.addEventListener("click", scheduleModal);
  }

  function scheduleModal() {
    const root = $("#modal-root");
    const clusterSel = $("#schedule-cluster");
    if (!root || !clusterSel) return;
    const clusterID = clusterSel.value;
    root.innerHTML = `
      <div class="fixed inset-0 z-50 grid place-items-center overflow-y-auto bg-black/60 p-4 backdrop-blur-sm" data-backdrop>
        <div class="card my-8 w-full max-w-lg p-5">
          <h3 class="text-sm font-semibold text-white">${tr("new_schedule")}</h3>
          <p class="mt-1 text-xs text-slate-500">${tr("schedule_cron_hint")}</p>
          <div class="mt-4 space-y-3">
            <div><label class="label">${tr("schedule_name")}</label><input class="input" data-f="name" placeholder="${tr("schedule_name_ph")}"></div>
            <div><label class="label">${tr("schedule_target")}</label><select class="input" data-f="target_id" data-load-targets></select></div>
            <div class="grid gap-3 sm:grid-cols-2">
              <div><label class="label">${tr("schedule_cron")}</label><input class="input mono" data-f="cron" value="0 2 * * *"></div>
              <div><label class="label">${tr("schedule_keep_last")}</label><input class="input" data-f="keep_last" type="number" value="7"></div>
            </div>
            <div>
              <label class="label">${tr("schedule_timezone")}</label>
              <input class="input mono" data-f="timezone" placeholder="${tr("schedule_timezone_ph")}" value="Asia/Jakarta">
            </div>
            <div>
              <label class="label">${tr("schedule_retention_days")}</label>
              <input class="input" data-f="retention_days" type="number" min="0" placeholder="${tr("schedule_retention_days_ph")}">
            </div>
            <div><label class="label">${tr("schedule_databases")}</label><input class="input" data-f="databases" placeholder="app, analytics"></div>
            <label class="flex cursor-pointer items-center gap-2 text-xs text-slate-300">
              <input type="checkbox" data-f="enabled" class="h-4 w-4 rounded border-white/20 bg-ink-950" checked>Aktifkan jadwal
            </label>
          </div>
          <p class="mt-3 hidden rounded-xl border border-rose-500/30 bg-rose-500/10 px-3 py-2 text-xs text-rose-300" data-error></p>
          <div class="mt-5 flex justify-end gap-2">
            <button class="btn btn-ghost btn-xs" data-close>${tr("cancel")}</button>
            <button class="btn btn-primary btn-xs" data-save>${tr("create_schedule")}</button>
          </div>
        </div>
      </div>`;
    const close = () => (root.innerHTML = "");
    $$("[data-close]", root).forEach((b) => b.addEventListener("click", close));
    $("[data-backdrop]", root).addEventListener("click", (e) => {
      if (e.target === e.currentTarget) close();
    });

    (async () => {
      const sel = $("[data-load-targets]", root);
      try {
        const res = await api("GET", "/api/backup-targets");
        sel.innerHTML = (res.targets || [])
          .filter((t) => t.enabled)
          .map((t) => `<option value="${t.id}">${t.name}</option>`)
          .join("");
        if (!sel.options.length) sel.innerHTML = `<option value="">${tr("no_active_target")}</option>`;
      } catch (e) {
        sel.innerHTML = `<option value="">${tr("target_load_failed")}</option>`;
      }
    })();

    $("[data-save]", root).addEventListener("click", async () => {
      const payload = {
        name: $('[data-f="name"]', root).value.trim(),
        target_id: $('[data-f="target_id"]', root).value,
        cron: $('[data-f="cron"]', root).value.trim(),
        enabled: $('[data-f="enabled"]', root).checked,
        keep_last: parseInt($('[data-f="keep_last"]', root).value, 10) || 0,
        databases: $('[data-f="databases"]', root).value.split(",").map((s) => s.trim()).filter(Boolean),
        compression: "gzip",
      };
      const tz = $('[data-f="timezone"]', root).value.trim();
      if (tz) payload.timezone = tz;
      const rd = parseInt($('[data-f="retention_days"]', root).value, 10);
      if (rd > 0) payload.retention_days = rd;
      try {
        await api("POST", `/api/clusters/${clusterID}/schedules`, payload);
        close();
        toast(tr("schedule_created"), "ok");
        setTimeout(() => location.reload(), 500);
      } catch (e) {
        const err = $("[data-error]", root);
        err.textContent = e.message;
        err.classList.remove("hidden");
      }
    });
  }

  document.addEventListener("DOMContentLoaded", () => {
    bindConfigEditor();
    bindSwitchover();
    bindPromote();
    bindFailoverPromote();
    bindQueryConsole();
    bindBackup();
    bindBackupTargets();
  });
})();
