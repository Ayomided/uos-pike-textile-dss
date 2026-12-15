(function () {
  "use strict";

  document.querySelectorAll("[data-autosubmit]").forEach(function (el) {
    el.addEventListener("change", function () { el.form.requestSubmit(); });
  });
  document.querySelectorAll("[data-print]").forEach(function (el) {
    el.addEventListener("click", function () { window.print(); });
  });

  var form = document.getElementById("capture");
  if (!form) { return; }

  var timer = null;
  var counter = document.getElementById("counter");
  var problems = document.getElementById("problems");
  var seq = 0;

  function setMessages(container, items) {
    if (!container) { return; }
    container.textContent = "";
    items.forEach(function (m) {
      var p = document.createElement("p");
      p.className = "msg msg-" + m.severity;
      p.textContent = m.message;
      container.appendChild(p);
    });
  }

  function render(data) {
    if (counter) {
      counter.textContent = data.swatches + " of " + data.swatch_limit + " swatches, " +
        data.colourways + " of " + data.colourway_limit + " colourways";
    }
    form.querySelectorAll("[data-msg-field]").forEach(function (c) {
      var f = c.getAttribute("data-msg-field");
      setMessages(c, data.messages.filter(function (m) { return m.field === f; }));
    });
    var list = [];
    data.rows.forEach(function (row) {
      var prefix = "swatch." + row.n;
      var holder = form.querySelector('[data-msg-row="' + row.n + '"] td');
      setMessages(holder, data.messages.filter(function (m) {
        return m.field === prefix || m.field.indexOf(prefix + ".") === 0;
      }));
      var tr = form.querySelector('tr[data-row="' + row.n + '"]');
      if (!tr) { return; }
      var img = tr.querySelector("[data-preview]");
      if (img && img.getAttribute("src") !== row.preview_url) { img.setAttribute("src", row.preview_url); }
      var name = tr.querySelector("[data-colour-name]");
      if (name) { name.textContent = row.colour_name || ""; }
      var label = tr.querySelector("[data-gauge-label]");
      if (label) { label.textContent = row.difficulty_label || "Choose a fabric"; }
      var bar = tr.querySelector("progress");
      if (bar) { bar.value = row.difficulty_score || 0; }
    });
    data.messages.forEach(function (m) {
      if (m.field.indexOf("swatch.") !== 0 && m.severity === "error") { list.push(m); }
    });
    if (problems) {
      problems.textContent = "";
      if (list.length) {
        problems.classList.remove("is-empty");
        var strong = document.createElement("p");
        strong.textContent = "Check these before generating a quote:";
        strong.className = "strong";
        problems.appendChild(strong);
        var ul = document.createElement("ul");
        list.forEach(function (m) {
          var li = document.createElement("li");
          li.className = "msg-" + m.severity;
          li.textContent = m.message;
          ul.appendChild(li);
        });
        problems.appendChild(ul);
      } else {
        problems.classList.add("is-empty");
      }
    }
  }

  function check() {
    var mine = ++seq;
    fetch(form.getAttribute("data-check-url"), {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/x-www-form-urlencoded" },
      body: new URLSearchParams(new FormData(form)).toString()
    }).then(function (r) { return r.ok ? r.json() : null; })
      .then(function (data) { if (data && mine === seq) { render(data); } })
      .catch(function () {});
  }

  function schedule() {
    clearTimeout(timer);
    timer = setTimeout(check, 250);
  }
  form.addEventListener("input", schedule);
  form.addEventListener("change", schedule);

  var list = document.getElementById("colours");
  var colourTimer = null;
  form.addEventListener("input", function (e) {
    if (!e.target.matches("[data-colour]") || !list) { return; }
    var q = e.target.value;
    clearTimeout(colourTimer);
    colourTimer = setTimeout(function () {
      fetch("/api/colours?q=" + encodeURIComponent(q), { credentials: "same-origin" })
        .then(function (r) { return r.ok ? r.json() : []; })
        .then(function (items) {
          list.textContent = "";
          items.forEach(function (c) {
            var o = document.createElement("option");
            o.value = c.id;
            o.label = c.name;
            list.appendChild(o);
          });
        }).catch(function () {});
    }, 200);
  });
})();
