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
  var lbImgs = [], lbIdx = 0, lbReset = function () {};
  function lbShow(i) {
    lbIdx = (i + lbImgs.length) % lbImgs.length;
    lbReset();
    var im = lbImgs[lbIdx];
    lb.querySelector("img").src = im.dataset.full || im.src;
    lb.querySelector("img").alt = im.alt;
    lb.querySelector(".lb-count").textContent = (lbImgs.length > 1 ? (lbIdx + 1) + " / " + lbImgs.length + " · " : "") + "🔍 Doppeltippen zum Zoomen";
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
    // Zoomen: Doppeltipp/Doppelklick, Zwei-Finger-Zoom, Mausrad; verschieben wenn vergrößert
    var lbImg = lb.querySelector("img");
    var z = { s: 1, x: 0, y: 0 }, t = null, lastTap = 0;
    function apply() {
      lbImg.style.transform = "translate(" + z.x + "px," + z.y + "px) scale(" + z.s + ")";
      lbImg.style.cursor = z.s > 1 ? "grab" : "zoom-in";
    }
    function clamp() {
      if (z.s <= 1) { z.s = 1; z.x = 0; z.y = 0; return; }
      if (z.s > 5) z.s = 5;
      var mx = lbImg.offsetWidth * (z.s - 1) / 2, my = lbImg.offsetHeight * (z.s - 1) / 2;
      z.x = Math.max(-mx, Math.min(mx, z.x)); z.y = Math.max(-my, Math.min(my, z.y));
    }
    function zoomAt(ns, cx, cy) {
      var r = lbImg.getBoundingClientRect();
      var ox = cx - (r.left + r.width / 2), oy = cy - (r.top + r.height / 2);
      var f = ns / z.s;
      z.x = z.x - ox * (f - 1); z.y = z.y - oy * (f - 1); z.s = ns;
      clamp(); apply();
    }
    lbReset = function () { z = { s: 1, x: 0, y: 0 }; apply(); };
    function dist(a, b) { return Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY); }
    lbImg.addEventListener("dblclick", function (e) { zoomAt(z.s > 1 ? 1 : 2.5, e.clientX, e.clientY); });
    lbImg.addEventListener("wheel", function (e) { e.preventDefault(); zoomAt(z.s * (e.deltaY < 0 ? 1.2 : 1 / 1.2), e.clientX, e.clientY); }, { passive: false });
    lbImg.addEventListener("touchstart", function (e) {
      if (e.touches.length === 2) {
        t = { pinch: dist(e.touches[0], e.touches[1]), s: z.s, cx: (e.touches[0].clientX + e.touches[1].clientX) / 2, cy: (e.touches[0].clientY + e.touches[1].clientY) / 2 };
      } else {
        var now = Date.now(), p = e.touches[0];
        if (now - lastTap < 300) { zoomAt(z.s > 1 ? 1 : 2.5, p.clientX, p.clientY); lastTap = 0; t = null; return; }
        lastTap = now;
        t = { x0: p.clientX, y0: p.clientY, x: p.clientX, y: p.clientY, zx: z.x, zy: z.y };
      }
    }, { passive: true });
    lbImg.addEventListener("touchmove", function (e) {
      if (!t) return;
      e.preventDefault();
      if (e.touches.length === 2 && t.pinch) {
        zoomAt(t.s * dist(e.touches[0], e.touches[1]) / t.pinch, t.cx, t.cy);
      } else if (e.touches.length === 1 && !t.pinch) {
        t.x = e.touches[0].clientX; t.y = e.touches[0].clientY;
        if (z.s > 1) { z.x = t.zx + t.x - t.x0; z.y = t.zy + t.y - t.y0; clamp(); apply(); }
      }
    }, { passive: false });
    lbImg.addEventListener("touchend", function (e) {
      if (!t || e.touches.length) { if (t && t.pinch) t = null; return; }
      if (!t.pinch && z.s === 1) {
        var dx = t.x - t.x0;
        if (Math.abs(dx) > 40 && Math.abs(dx) > Math.abs(t.y - t.y0)) lbShow(lbIdx + (dx < 0 ? 1 : -1));
      }
      t = null;
    });
    var drag = null;
    lbImg.addEventListener("mousedown", function (e) { if (z.s > 1) { e.preventDefault(); drag = { x: e.clientX - z.x, y: e.clientY - z.y }; } });
    window.addEventListener("mousemove", function (e) { if (drag) { z.x = e.clientX - drag.x; z.y = e.clientY - drag.y; clamp(); apply(); } });
    window.addEventListener("mouseup", function () { drag = null; });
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
    // kleine Vorschaubilder unter der Galerie
    var thumbs = null;
    if (imgs.length > 1) {
      thumbs = document.createElement("div");
      thumbs.className = "thumbs";
      imgs.forEach(function (im, i) {
        var b = document.createElement("button");
        b.type = "button"; b.setAttribute("aria-label", "Bild " + (i + 1) + " zeigen");
        var t = document.createElement("img"); t.src = im.src; t.alt = ""; t.loading = "lazy";
        b.appendChild(t);
        b.addEventListener("click", function () { go(i); });
        thumbs.appendChild(b);
      });
      sl.insertAdjacentElement("afterend", thumbs);
    }
    var mark0 = mark;
    mark = function () {
      mark0();
      if (thumbs) Array.prototype.forEach.call(thumbs.children, function (b, i) { b.classList.toggle("on", i === cur()); });
    };
    track.addEventListener("scroll", function () { mark(); }, { passive: true });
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

  // Ganze Kachel klickbar (zusätzlich zum CSS-Trick)
  document.querySelectorAll(".card").forEach(function (c) {
    var a = c.querySelector("a.more");
    if (!a) return;
    c.addEventListener("click", function (e) { if (!e.target.closest("a")) location.href = a.href; });
  });

  // Anfrage (Produkte + Formularfelder) bleibt beim Seitenwechsel erhalten.
  // Gespeichert wird nur im Browser (sessionStorage), bis der Tab geschlossen wird.
  var KEY = "ksw-anfrage";
  var FIELDS = ["name", "email", "telefon", "bereich", "nachricht", "strasse", "plz", "ort"];
  var state = { cart: [], fields: {} };
  try { state = JSON.parse(sessionStorage.getItem(KEY)) || state; } catch (e) {}
  state.cart = state.cart || []; state.fields = state.fields || {};
  // Warenkorb-Einträge: { id, name, price, ship, qty, note }; alte Einträge (nur Text) übernehmen
  state.cart = state.cart.map(function (it) {
    return typeof it === "string" ? { id: it, name: it, price: 0, ship: 0, qty: 1, note: "" } : it;
  });
  if (!state.versand) state.versand = "versand";
  function save() { try { sessionStorage.setItem(KEY, JSON.stringify(state)); } catch (e) {} }
  function find(id) { for (var i = 0; i < state.cart.length; i++) if (state.cart[i].id === id) return i; return -1; }
  function eur(n) { return n.toFixed(2).replace(".", ",") + " €"; }
  function shipCost() {
    if (state.versand !== "versand") return 0;
    return state.cart.reduce(function (m, it) { return Math.max(m, it.ship || 0); }, 0);
  }
  // Versandart des teuersten Versands (z. B. "DHL Paket")
  function shipName() {
    var best = null;
    state.cart.forEach(function (it) { if (!best || (it.ship || 0) > (best.ship || 0)) best = it; });
    return best && best.shipName || "DHL Warensendung";
  }
  function sum() { return state.cart.reduce(function (s, it) { return s + (it.price || 0) * it.qty; }, 0); }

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
      var on = find(b.dataset.product) >= 0;
      b.classList.toggle("added", on);
      b.textContent = on ? "✓ In der Anfrage" : "＋ Zur Anfrage";
    });
  }

  document.querySelectorAll(".add").forEach(function (b) {
    b.addEventListener("click", function () {
      var i = find(b.dataset.product);
      if (i >= 0) state.cart.splice(i, 1);
      else {
        state.cart.push({ id: b.dataset.product, name: b.dataset.name || b.dataset.product,
          price: parseFloat(b.dataset.price) || 0, ship: parseFloat(b.dataset.ship) || 0,
          shipName: b.dataset.shipname || "DHL Warensendung", qty: 1, note: "" });
        state.fields.bereich = "Shop-Artikel";
      }
      save(); renderCount(); renderCart();
    });
  });

  var form = document.querySelector("form.kontakt");
  var PREFIX = "Ich interessiere mich für:";

  function el(tag, cls, text) { var e = document.createElement(tag); if (cls) e.className = cls; if (text != null) e.textContent = text; return e; }

  function renderTotals() {
    if (!form) return;
    var t = form.querySelector(".cart-totals");
    if (!t) return;
    var ship = shipCost(), total = sum() + ship;
    t.querySelector(".t-sum").textContent = eur(sum());
    t.querySelector(".t-ship").textContent = state.versand === "versand" ? eur(ship) : "entfällt";
    var sn = t.querySelector(".t-shipname"); if (sn) sn.textContent = state.versand === "versand" ? " (" + shipName() + ")" : "";
    var ad = form.querySelector(".adresse"); if (ad) ad.hidden = state.versand !== "versand";
    t.querySelector(".t-total").textContent = eur(total);
    state.cart.forEach(function (it, i) {
      var lt = form.querySelector('.cart-list li[data-i="' + i + '"] .line-total');
      if (lt) lt.textContent = it.price ? eur(it.price * it.qty) : "";
    });
  }

  function renderCart() {
    if (!form) return;
    var box = form.querySelector(".cart"), list = form.querySelector(".cart-list");
    box.hidden = state.cart.length === 0;
    list.innerHTML = "";
    state.cart.forEach(function (it, i) {
      var li = el("li"); li.dataset.i = i;
      var top = el("div", "item-top");
      top.appendChild(el("span", "item-name", it.name));
      var x = el("button", "item-x", "✕");
      x.type = "button"; x.setAttribute("aria-label", it.name + " entfernen");
      x.addEventListener("click", function () { state.cart.splice(i, 1); save(); renderCount(); renderCart(); });
      top.appendChild(x);
      li.appendChild(top);
      var row = el("div", "item-row");
      var ql = el("label", "qty"); ql.appendChild(el("span", null, "Anzahl"));
      var q = el("input"); q.type = "number"; q.min = "1"; q.max = "999"; q.inputMode = "numeric"; q.value = it.qty;
      q.setAttribute("aria-label", "Anzahl " + it.name);
      q.addEventListener("input", function () {
        var v = parseInt(q.value, 10); it.qty = v > 0 ? Math.min(v, 999) : 1; save(); renderTotals();
      });
      q.addEventListener("change", function () { q.value = it.qty; });
      ql.appendChild(q); row.appendChild(ql);
      if (it.price) row.appendChild(el("span", "unit", "à " + eur(it.price)));
      row.appendChild(el("span", "line-total"));
      li.appendChild(row);
      if (it.details && it.details.length) {
        var dl = el("ul", "item-details");
        it.details.forEach(function (d) { dl.appendChild(el("li", null, d)); });
        li.appendChild(dl);
      }
      var n = el("input", "item-note"); n.type = "text"; n.maxLength = 200; n.value = it.note || "";
      n.placeholder = "Notiz, z. B. Farbe"; n.setAttribute("aria-label", "Notiz zu " + it.name);
      n.addEventListener("input", function () { it.note = n.value; save(); });
      li.appendChild(n);
      list.appendChild(li);
    });
    form.querySelectorAll('input[name="versand"]').forEach(function (r) { r.checked = r.value === state.versand; });
    renderTotals();
    syncDefaultText();
  }
  // Standardtext im Nachrichtenfeld, solange Produkte in der Anfrage sind.
  // Eigener Text wird nie überschrieben; der unveränderte Standardtext verschwindet ohne Produkte.
  var DEFAULT_TEXT = "Hallo Falko,\nich hätte gern ein Angebot für die Produkte oben. Melde dich bitte mit Farben, Gesamtpreis und Versand.\n\nViele Grüße";
  function syncDefaultText() {
    var m = form && form.elements.nachricht;
    if (!m) return;
    var v = m.value.trim();
    if (state.cart.length && v === "") m.value = DEFAULT_TEXT;
    else if (!state.cart.length && v === DEFAULT_TEXT) m.value = "";
    else return;
    state.fields.nachricht = m.value; save();
  }
  if (form) form.querySelectorAll('input[name="versand"]').forEach(function (r) {
    r.addEventListener("change", function () { if (r.checked) { state.versand = r.value; save(); renderTotals(); } });
  });

  // Preisrechner Hausmodell (/hausmodelle): unverbindliche Schätzung, legt das Modell in die Anfrage
  var calc = document.querySelector(".calc");
  if (calc) {
    var P = { basis: 39, etage: 15, etageM2: 0.25, gelaendeM2: 0.04, weg: 6, gruen: 3, fassade: 1.5,
      neben: 25, extra: 4, abnehmbar: 10, innen: 8, sockel: 15 };
    var SHIP = { "5": [7.69, "DHL Paket bis 5 kg"], "10": [11.49, "DHL Paket bis 10 kg"] };
    var SCALE = { "1:200": 0.8, "1:100": 1, "1:50": 1.6 };
    var num = function (n) { var v = parseFloat((calc.querySelector("[name=" + n + "]").value || "0").replace(",", ".")); return v > 0 ? v : 0; };
    var on = function (n) { return calc.querySelector("[name=" + n + "]").checked; };
    var calcResult = function () {
      var voll = Math.round(num("voll")), dach = on("dach") ? 0.5 : 0, m2 = num("m2"), g = num("gelaende");
      var v = (voll + dach) * (P.etage + P.etageM2 * m2) + g * P.gelaendeM2
        + num("wege") * P.weg + num("gruen") * P.gruen + num("fassade") * P.fassade
        + num("neben") * P.neben + num("extras") * P.extra
        + (on("abnehmbar") ? voll * P.abnehmbar : 0) + (on("innen") ? voll * P.innen : 0) + (on("sockel") ? P.sockel : 0);
      var scale = calc.querySelector("[name=massstab]").value;
      var total = P.basis + v * SCALE[scale];
      var d = ["Maßstab " + scale,
        voll + (voll === 1 ? " Etage" : " Etagen") + " à " + m2 + " m²" + (dach ? " + einfaches Dach" : "")];
      if (g) d.push("Gelände " + g + " m²");
      [["wege", "Mauern, Wege, Einfahrten"], ["gruen", "Bäume, Hecken, Sträucher"], ["fassade", "Fassadenelemente"],
       ["neben", "Nebengebäude"], ["extras", "Extras"]].forEach(function (x) { var n = num(x[0]); if (n) d.push(n + " × " + x[1]); });
      [["abnehmbar", "Etagen und Dach abnehmbar"], ["innen", "Innenwände"], ["farbig", "Mehrfarbig"], ["sockel", "Sockel mit Namensschild"]]
        .forEach(function (x) { if (on(x[0])) d.push(x[1]); });
      return { price: Math.round(total), scale: scale, details: d };
    };
    var out = calc.querySelector(".calc-price");
    var upd = function () { out.textContent = eur(calcResult().price); };
    // 1:50 braucht meist den großen Karton
    var ms = calc.querySelector("[name=massstab]"), vs = calc.querySelector("[name=versandart]");
    ms.addEventListener("change", function () { vs.value = ms.value === "1:50" ? "10" : "5"; });
    calc.addEventListener("input", upd); calc.addEventListener("change", upd); upd();
    calc.querySelector(".calc-add").addEventListener("click", function () {
      var r = calcResult();
      state.cart.push({ id: "hausmodell-" + Date.now(), name: "Hausmodell " + r.scale + " (Kalkulation)", price: r.price,
        ship: SHIP[vs.value][0], shipName: SHIP[vs.value][1], qty: 1, note: "", details: r.details });
      state.fields.bereich = "Hausmodell / Aufsteller";
      save(); renderCount();
      calc.querySelector(".calc-done").hidden = false;
    });
  }

  // Muster-Widerrufsformular (/widerruf.html): kopieren oder in die Anfrage übernehmen, ohne Unterschriftszeile
  var muster = document.querySelector(".form-muster");
  if (muster) {
    var MUSTER = "Muster-Widerrufsformular\n\n" +
      "An Falko Thomale, KS-Werkstatt.de, Richard-Witzsch-Straße 8, 09661 Striegistal, E-Mail: info@ks-werkstatt.de:\n\n" +
      "Hiermit widerrufe(n) ich/wir (*) den von mir/uns (*) abgeschlossenen Vertrag über den Kauf der folgenden Waren (*)/die Erbringung der folgenden Dienstleistung (*):\n\n\n" +
      "Bestellt am (*)/erhalten am (*):\n\n" +
      "Name des/der Verbraucher(s):\n\n" +
      "Anschrift des/der Verbraucher(s):\n\n" +
      "Datum:\n\n" +
      "(*) Unzutreffendes streichen.";
    var mStatus = document.querySelector(".muster-status");
    var copyFallback = function () {
      var t = document.createElement("textarea"); t.value = MUSTER; t.setAttribute("readonly", "");
      t.style.position = "fixed"; t.style.opacity = "0"; document.body.appendChild(t); t.select();
      var ok = false; try { ok = document.execCommand("copy"); } catch (e) {}
      document.body.removeChild(t); return ok;
    };
    var copied = function (ok) { mStatus.textContent = ok ? "✓ Kopiert. Du kannst das Formular jetzt in eine E-Mail einfügen." : "Kopieren ging nicht. Markier den Text oben bitte selbst."; };
    document.querySelector('[data-muster="copy"]').addEventListener("click", function () {
      if (navigator.clipboard && window.isSecureContext) navigator.clipboard.writeText(MUSTER).then(function () { copied(true); }, function () { copied(copyFallback()); });
      else copied(copyFallback());
    });
    document.querySelector('[data-muster="anfrage"]').addEventListener("click", function () {
      var cur = (state.fields.nachricht || "").trim();
      state.fields.nachricht = cur && cur.indexOf("Muster-Widerrufsformular") < 0 ? cur + "\n\n" + MUSTER : MUSTER;
      state.fields.bereich = "Sonstiges";
      save(); location.href = "/kontakt";
    });
  }

  // Newsletter: Anmeldefeld nur zeigen, wenn der Server dafür eingerichtet ist
  var nl = document.querySelector("form.newsletter");
  if (nl && window.fetch) {
    fetch("/api/newsletter", { headers: { "Accept": "application/json" } })
      .then(function (r) { return r.ok ? r.json() : {}; })
      .then(function (d) { if (d.enabled) document.getElementById("newsletter").hidden = false; })
      .catch(function () {});
    nl.addEventListener("submit", function (e) {
      e.preventDefault();
      var st = nl.querySelector(".form-status"), b = nl.querySelector("button[type=submit]");
      var say = function (ok, text) { st.className = "form-status " + (ok ? "ok" : "err"); st.textContent = text; };
      if (!nl.checkValidity()) { say(false, "Bitte gib deine E-Mail-Adresse an und setz das Häkchen."); return; }
      b.disabled = true;
      fetch(nl.action, { method: "POST", headers: { "Accept": "application/json" }, body: new URLSearchParams(new FormData(nl)) })
        .then(function (r) { return r.json().catch(function () { return {}; }).then(function (d) { return { ok: r.ok, d: d }; }); })
        .then(function (res) {
          if (res.ok) { nl.reset(); say(true, "Fast geschafft! 📬 Klick bitte noch auf den Link in der Mail, die du gleich bekommst."); }
          else say(false, res.d.error || "Das hat leider nicht geklappt. Versuch es bitte später nochmal.");
        })
        .catch(function () { say(false, "Keine Verbindung. Versuch es bitte später nochmal."); })
        .finally(function () { b.disabled = false; });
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
      var lines = state.cart.map(function (it) {
        var l = "- " + it.qty + " × " + it.name;
        if (it.price) l += " à " + eur(it.price) + " = " + eur(it.price * it.qty);
        if (it.note) l += " (Notiz: " + it.note.replace(/[\r\n]+/g, " ") + ")";
        if (it.details) l += "\n" + it.details.map(function (d) { return "    · " + d; }).join("\n");
        return l;
      });
      var ship = shipCost();
      lines.push("");
      if (state.versand === "versand") {
        lines.push("Lieferung: Versand mit " + shipName() + ", " + eur(ship));
        var adr = ["strasse", "plz", "ort"].map(function (n) { return (data.get(n) || "").trim(); });
        if (adr.join("")) lines.push("Lieferadresse: " + adr[0] + ", " + (adr[1] + " " + adr[2]).trim());
      } else lines.push("Lieferung: Abholung in Striegistal");
      lines.push("Gesamt (unverbindlich): " + eur(sum() + ship));
      var list = PREFIX + "\n" + lines.join("\n");
      data.set("nachricht", list + "\n\n" + (data.get("nachricht") || ""));
    }
    return data;
  }
  function done() {
    state = { cart: [], fields: {}, versand: "versand" };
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
