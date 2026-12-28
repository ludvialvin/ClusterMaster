// ClusterMaster — manajemen tema (system / dark / light).
(function () {
  "use strict";

  const root = document.documentElement;
  const mql = window.matchMedia ? window.matchMedia("(prefers-color-scheme: dark)") : null;
  const tr = (key, ...args) => window.ClusterMaster.tr(key, ...args);

  // Tema awal: atribut data-theme sudah diisi server ("dark"/"light"),
  // sedangkan preferensi asli disimpan di data-theme-pref oleh inline script.
  function currentPref() {
    return root.getAttribute("data-theme-pref") || "system";
  }

  function resolve(pref) {
    if (pref === "dark" || pref === "light") return pref;
    return mql && mql.matches ? "dark" : "light";
  }

  function apply(pref) {
    const resolved = resolve(pref);
    root.setAttribute("data-theme", resolved);
    root.setAttribute("data-theme-pref", pref);
    root.classList.toggle("dark", resolved === "dark");
    root.style.colorScheme = resolved;
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute("content", resolved === "dark" ? "#070b14" : "#eef2f7");
    // sinkronkan pilihan radio pada halaman settings
    document.querySelectorAll("[data-theme-option]").forEach((el) => {
      el.classList.toggle("theme-option-active", el.dataset.themeOption === pref);
      const radio = el.querySelector('input[type="radio"]');
      if (radio) radio.checked = radio.value === pref;
    });
    const label = tr(`theme.${pref}`);
    const effective = document.getElementById("theme-effective");
    if (effective) {
      effective.textContent = pref === "system" ? tr("theme.current_system", resolved === "dark" ? tr("theme.dark") : tr("theme.light")) : label;
    }
    window.dispatchEvent(new CustomEvent("cm:theme", { detail: { pref, resolved } }));
  }

  // Ikuti perubahan preferensi OS saat mode "system" dipilih.
  if (mql) {
    const onChange = () => {
      if (currentPref() === "system") apply("system");
    };
    if (mql.addEventListener) mql.addEventListener("change", onChange);
    else if (mql.addListener) mql.addListener(onChange);
  }

  function bindSettings() {
    const options = document.querySelectorAll("[data-theme-option]");
    if (!options.length) return;
    options.forEach((el) => {
      el.addEventListener("click", async () => {
        const radio = el.querySelector('input[type="radio"]');
        if (radio) radio.checked = true;
        const pref = el.dataset.themeOption;
        apply(pref);
        // Simpan langsung agar pilihan tema tidak hilang saat pengguna
        // meninggalkan halaman tanpa menekan "Simpan pengaturan".
        try {
          const res = await fetch("/api/settings", {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ theme: pref }),
          });
          if (!res.ok) throw new Error((await res.json()).error || tr("save_failed"));
          if (window.ClusterMaster && window.ClusterMaster.toast) {
            window.ClusterMaster.toast(tr("theme_saved"), "ok");
          }
        } catch (e) {
          if (window.ClusterMaster && window.ClusterMaster.toast) {
            window.ClusterMaster.toast(tr("theme_save_failed", e.message), "error");
          }
        }
      });
    });
    apply(currentPref());
  }

  window.CMTheme = { apply, current: currentPref, resolve };

  // ------------------------------------------------------------ bahasa
  // Memilih bahasa langsung menyimpan preferensi lalu memuat ulang halaman
  // agar seluruh teks (server-side) dirender dalam bahasa baru.
  function bindLanguage() {
    const options = document.querySelectorAll("[data-language-option]");
    if (!options.length) return;
    options.forEach((el) => {
      el.addEventListener("click", async () => {
        const pref = el.dataset.languageOption;
        const radio = el.querySelector('input[type="radio"]');
        if (radio) radio.checked = true;
        options.forEach((o) => o.classList.toggle("theme-option-active", o === el));
        try {
          const res = await fetch("/api/settings", {
            method: "PUT",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ language: pref }),
          });
          if (!res.ok) throw new Error((await res.json()).error || tr("save_failed"));
          if (window.ClusterMaster && window.ClusterMaster.toast) {
            window.ClusterMaster.toast(tr("lang_saved"), "ok");
          }
          // Muat ulang agar teks server-side mengikuti bahasa baru.
          setTimeout(() => location.reload(), 350);
        } catch (e) {
          if (window.ClusterMaster && window.ClusterMaster.toast) {
            window.ClusterMaster.toast(tr("lang_save_failed", e.message), "error");
          }
        }
      });
    });
  }

  document.addEventListener("DOMContentLoaded", bindSettings);
  document.addEventListener("DOMContentLoaded", bindLanguage);
})();
