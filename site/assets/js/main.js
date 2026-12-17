(function () {
  var y = document.getElementById("jahr");
  if (y) y.textContent = new Date().getFullYear();

  var toggle = document.querySelector(".nav-toggle");
  var nav = document.getElementById("nav");
  if (toggle && nav) {
    toggle.addEventListener("click", function () {
      var open = nav.classList.toggle("open");
      toggle.setAttribute("aria-expanded", open ? "true" : "false");
    });
    nav.addEventListener("click", function (e) {
      if (e.target.tagName === "A") { nav.classList.remove("open"); toggle.setAttribute("aria-expanded", "false"); }
    });
  }

  var form = document.querySelector("form.kontakt");
  if (!form || !window.fetch) return;
  var status = form.querySelector(".form-status");
  function show(ok, msg) { status.className = "form-status " + (ok ? "ok" : "err"); status.textContent = msg; }

  form.addEventListener("submit", function (e) {
    e.preventDefault();
    if (!form.checkValidity()) { show(false, "Bitte Name, gültige E-Mail, Nachricht und Einwilligung ausfüllen."); return; }
    var btn = form.querySelector("button[type=submit]");
    btn.disabled = true;
    fetch(form.action, {
      method: "POST",
      headers: { "Accept": "application/json" },
      body: new URLSearchParams(new FormData(form))
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) { return { ok: r.ok, d: d }; });
    }).then(function (res) {
      if (res.ok) { form.reset(); show(true, "Danke! Ihre Anfrage ist angekommen. Ich melde mich bald."); }
      else show(false, res.d.error || "Das hat leider nicht geklappt. Bitte später erneut versuchen oder per E-Mail schreiben.");
    }).catch(function () {
      show(false, "Keine Verbindung. Bitte später erneut versuchen oder per E-Mail schreiben.");
    }).finally(function () { btn.disabled = false; });
  });
})();
