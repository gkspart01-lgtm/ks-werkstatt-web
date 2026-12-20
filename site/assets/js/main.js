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

  // Bildergalerie: Pfeile, Wischen (scroll-snap), Punkte, Vergrößern
  var lb = document.querySelector(".lightbox");
  var lbImgs = [], lbIdx = 0;
  function lbShow(i) {
    lbIdx = (i + lbImgs.length) % lbImgs.length;
    var im = lbImgs[lbIdx];
    lb.querySelector("img").src = im.dataset.full || im.src;
    lb.querySelector("img").alt = im.alt;
    lb.querySelector(".lb-count").textContent = lbImgs.length > 1 ? (lbIdx + 1) + " / " + lbImgs.length : "";
    lb.querySelector(".lb-prev").hidden = lb.querySelector(".lb-next").hidden = lbImgs.length < 2;
  }
  if (lb) {
    lb.querySelector(".lb-close").addEventListener("click", function () { lb.close(); });
    lb.querySelector(".lb-prev").addEventListener("click", function () { lbShow(lbIdx - 1); });
    lb.querySelector(".lb-next").addEventListener("click", function () { lbShow(lbIdx + 1); });
    lb.addEventListener("click", function (e) { if (e.target === lb) lb.close(); });
    lb.addEventListener("keydown", function (e) {
      if (e.key === "ArrowLeft") lbShow(lbIdx - 1);
      if (e.key === "ArrowRight") lbShow(lbIdx + 1);
    });
    var x0 = null;
    lb.addEventListener("touchstart", function (e) { x0 = e.touches[0].clientX; }, { passive: true });
    lb.addEventListener("touchend", function (e) {
      if (x0 === null) return;
      var dx = e.changedTouches[0].clientX - x0; x0 = null;
      if (Math.abs(dx) > 40) lbShow(lbIdx + (dx < 0 ? 1 : -1));
    });
  }
  document.querySelectorAll(".slider").forEach(function (sl) {
    var track = sl.querySelector(".track");
    var imgs = Array.prototype.slice.call(track.querySelectorAll("img"));
    var dots = sl.querySelector(".dots");
    if (imgs.length < 2) sl.classList.add("single");
    imgs.forEach(function () { dots.appendChild(document.createElement("span")); });
    function cur() { return Math.round(track.scrollLeft / track.clientWidth); }
    function mark() {
      var c = cur();
      Array.prototype.forEach.call(dots.children, function (d, i) { d.classList.toggle("on", i === c); });
    }
    function go(i) {
      i = (i + imgs.length) % imgs.length;
      track.scrollTo({ left: i * track.clientWidth, behavior: "smooth" });
    }
    sl.querySelector(".sl-prev").addEventListener("click", function () { go(cur() - 1); });
    sl.querySelector(".sl-next").addEventListener("click", function () { go(cur() + 1); });
    track.addEventListener("scroll", mark, { passive: true });
    mark();
    imgs.forEach(function (im, i) {
      im.addEventListener("click", function () {
        if (!lb || !lb.showModal) { window.open(im.dataset.full || im.src, "_blank"); return; }
        var grp = sl.closest(".lb-group");
        lbImgs = grp ? Array.prototype.slice.call(grp.querySelectorAll(".track img")) : imgs;
        lbShow(lbImgs.indexOf(im)); lb.showModal();
      });
    });
  });

  // Anfrage (Produkte + Formularfelder) bleibt beim Seitenwechsel erhalten.
  // Gespeichert wird nur im Browser (sessionStorage), bis der Tab geschlossen wird.
  var KEY = "ksw-anfrage";
  var FIELDS = ["name", "email", "telefon", "bereich", "nachricht"];
  var state = { cart: [], fields: {} };
  try { state = JSON.parse(sessionStorage.getItem(KEY)) || state; } catch (e) {}
  state.cart = state.cart || []; state.fields = state.fields || {};
  function save() { try { sessionStorage.setItem(KEY, JSON.stringify(state)); } catch (e) {} }

  function renderCount() {
    document.querySelectorAll(".cart-count").forEach(function (el) {
      var n = state.cart.length;
      el.hidden = n === 0;
      el.style.display = n ? "" : "none";
      el.textContent = n ? String(n) : "";
    });
    document.querySelectorAll(".cart-bar").forEach(function (el) {
      el.hidden = state.cart.length === 0;
      el.querySelector(".cart-n").textContent = state.cart.length;
    });
    document.querySelectorAll(".add").forEach(function (b) {
      var on = state.cart.indexOf(b.dataset.product) >= 0;
      b.classList.toggle("added", on);
      b.textContent = on ? "✓ In der Anfrage" : "＋ Zur Anfrage";
    });
  }

  document.querySelectorAll(".add").forEach(function (b) {
    b.addEventListener("click", function () {
      var p = b.dataset.product;
      var i = state.cart.indexOf(p);
      if (i >= 0) state.cart.splice(i, 1);
      else { state.cart.push(p); state.fields.bereich = "Shop-Artikel"; }
      save(); renderCount(); renderCart();
    });
  });

  var form = document.querySelector("form.kontakt");
  var PREFIX = "Ich interessiere mich für:";

  function renderCart() {
    if (!form) return;
    var box = form.querySelector(".cart"), list = form.querySelector(".cart-list");
    box.hidden = state.cart.length === 0;
    list.innerHTML = "";
    state.cart.forEach(function (p, i) {
      var li = document.createElement("li");
      li.textContent = p;
      var x = document.createElement("button");
      x.type = "button"; x.textContent = "✕"; x.setAttribute("aria-label", p + " entfernen");
      x.addEventListener("click", function () { state.cart.splice(i, 1); save(); renderCount(); renderCart(); });
      li.appendChild(x);
      list.appendChild(li);
    });
  }

  renderCount();
  if (!form) return;

  // Thema aus dem Link übernehmen (z. B. /kontakt?thema=hausmodell)
  var THEMEN = { hausmodell: "Hausmodell / Aufsteller", aufsteller: "Hausmodell / Aufsteller", shop: "Shop-Artikel", druck: "3D-Druck nach Maß" };
  var qt = new URLSearchParams(location.search).get("thema");
  if (qt && THEMEN[qt]) state.fields.bereich = THEMEN[qt];

  // Felder wiederherstellen und bei jeder Eingabe sichern
  FIELDS.forEach(function (n) {
    var el = form.elements[n];
    if (!el) return;
    if (state.fields[n] != null) el.value = state.fields[n];
    el.addEventListener("input", function () { state.fields[n] = el.value; save(); });
    el.addEventListener("change", function () { state.fields[n] = el.value; save(); });
  });
  renderCart();

  var status = form.querySelector(".form-status");
  function show(ok, msg) { status.className = "form-status " + (ok ? "ok" : "err"); status.textContent = msg; }

  // Produktliste wird beim Absenden vor die Nachricht gesetzt
  function payload() {
    var data = new URLSearchParams(new FormData(form));
    if (state.cart.length) {
      var list = PREFIX + "\n" + state.cart.map(function (p) { return "- " + p; }).join("\n");
      data.set("nachricht", list + "\n\n" + (data.get("nachricht") || ""));
    }
    return data;
  }
  function done() {
    state = { cart: [], fields: {} };
    try { sessionStorage.removeItem(KEY); } catch (e) {}
    form.reset(); renderCount(); renderCart();
  }

  var msg = form.elements.nachricht;
  form.addEventListener("submit", function (e) {
    // Mit Produkten ist die Nachricht optional
    msg.required = state.cart.length === 0;
    if (!window.fetch) {
      if (state.cart.length) msg.value = payload().get("nachricht");
      return; // normales Absenden, Server leitet auf /danke weiter
    }
    e.preventDefault();
    if (!form.checkValidity()) { show(false, "Bitte fülle Name, E-Mail, Nachricht und die Einwilligung aus."); return; }
    var btn = form.querySelector("button[type=submit]");
    btn.disabled = true;
    fetch(form.action, {
      method: "POST",
      headers: { "Accept": "application/json" },
      body: payload()
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) { return { ok: r.ok, d: d }; });
    }).then(function (res) {
      if (res.ok) { done(); show(true, "Danke! 🙌 Deine Anfrage ist angekommen. Ich melde mich bald."); }
      else show(false, res.d.error || "Das hat leider nicht geklappt. Versuch es bitte später nochmal oder schreib mir eine E-Mail.");
    }).catch(function () {
      show(false, "Keine Verbindung. Versuch es bitte später nochmal oder schreib mir eine E-Mail.");
    }).finally(function () { btn.disabled = false; });
  });
})();
