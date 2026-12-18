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
  if (!form) return;

  // Shop: Produkte als Text in die Anfrage übernehmen
  var cart = [];
  var cartBox = form.querySelector(".cart");
  var cartList = form.querySelector(".cart-list");
  var msg = form.querySelector("#f-msg");
  var topic = form.querySelector("#f-bereich");
  var PREFIX = "Ich interessiere mich für:";

  function syncMessage() {
    var rest = msg.value.split("\n\n" ).filter(function (b) { return b.indexOf(PREFIX) !== 0; }).join("\n\n").trim();
    var list = cart.length ? PREFIX + "\n" + cart.map(function (p) { return "- " + p; }).join("\n") : "";
    msg.value = [list, rest].filter(Boolean).join("\n\n");
  }
  function render() {
    cartBox.hidden = cart.length === 0;
    cartList.innerHTML = "";
    cart.forEach(function (p, i) {
      var li = document.createElement("li");
      li.textContent = p;
      var x = document.createElement("button");
      x.type = "button"; x.textContent = "✕"; x.setAttribute("aria-label", p + " entfernen");
      x.addEventListener("click", function () { cart.splice(i, 1); update(); });
      li.appendChild(x);
      cartList.appendChild(li);
    });
    document.querySelectorAll(".add").forEach(function (b) {
      var on = cart.indexOf(b.dataset.product) >= 0;
      b.classList.toggle("added", on);
      b.textContent = on ? "✓ In der Anfrage" : "＋ Zur Anfrage";
    });
  }
  function update() { syncMessage(); render(); }
  document.querySelectorAll(".add").forEach(function (b) {
    b.addEventListener("click", function () {
      var p = b.dataset.product;
      var i = cart.indexOf(p);
      if (i >= 0) { cart.splice(i, 1); } else { cart.push(p); topic.value = "Shop-Artikel"; }
      update();
      if (i < 0) document.getElementById("kontakt").scrollIntoView({ behavior: "smooth" });
    });
  });

  if (!window.fetch) return;
  var status = form.querySelector(".form-status");
  function show(ok, msg) { status.className = "form-status " + (ok ? "ok" : "err"); status.textContent = msg; }

  form.addEventListener("submit", function (e) {
    e.preventDefault();
    if (!form.checkValidity()) { show(false, "Bitte fülle Name, E-Mail, Nachricht und die Einwilligung aus."); return; }
    var btn = form.querySelector("button[type=submit]");
    btn.disabled = true;
    fetch(form.action, {
      method: "POST",
      headers: { "Accept": "application/json" },
      body: new URLSearchParams(new FormData(form))
    }).then(function (r) {
      return r.json().catch(function () { return {}; }).then(function (d) { return { ok: r.ok, d: d }; });
    }).then(function (res) {
      if (res.ok) { form.reset(); cart = []; render(); show(true, "Danke! 🙌 Deine Anfrage ist angekommen. Ich melde mich bald."); }
      else show(false, res.d.error || "Das hat leider nicht geklappt. Versuch es bitte später nochmal oder schreib mir eine E-Mail.");
    }).catch(function () {
      show(false, "Keine Verbindung. Versuch es bitte später nochmal oder schreib mir eine E-Mail.");
    }).finally(function () { btn.disabled = false; });
  });
})();
