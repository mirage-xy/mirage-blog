(function () {
  var root = document.documentElement;
  var toggle = document.getElementById("mode-toggle");
  if (toggle) {
    toggle.addEventListener("click", function () {
      var next = root.getAttribute("data-mode") === "dark" ? "light" : "dark";
      root.setAttribute("data-mode", next);
      try { localStorage.setItem("mirage-mode", next); } catch (e) {}
    });
  }

  var toc = document.getElementById("toc");
  var tocBtn = document.getElementById("toc-toggle");
  if (toc && tocBtn) {
    try {
      if (localStorage.getItem("mirage-toc") === "closed") toc.classList.add("collapsed");
    } catch (e) {}
    tocBtn.addEventListener("click", function () {
      toc.classList.toggle("collapsed");
      try {
        localStorage.setItem("mirage-toc", toc.classList.contains("collapsed") ? "closed" : "open");
      } catch (e) {}
    });
  }

  document.querySelectorAll(".prose pre").forEach(function (pre) {
    var btn = document.createElement("button");
    btn.type = "button";
    btn.className = "copy-btn";
    btn.textContent = "复制";
    btn.addEventListener("click", function () {
      var code = pre.innerText || "";
      if (navigator.clipboard) {
        navigator.clipboard.writeText(code).then(function () { btn.textContent = "已复制"; });
      }
    });
    pre.appendChild(btn);
  });

  var q = document.getElementById("search-q");
  var list = document.getElementById("search-results");
  if (!q || !list) return;
  var index = [];
  fetch("/search-index.json").then(function (res) { return res.json(); }).then(function (data) {
    index = data || [];
  }).catch(function () {});
  q.addEventListener("input", function () {
    var needle = q.value.trim().toLowerCase();
    list.innerHTML = "";
    if (!needle) return;
    index.forEach(function (item) {
      var title = (item.title || "").toLowerCase();
      var text = (item.text || "").toLowerCase();
      if (title.indexOf(needle) === -1 && text.indexOf(needle) === -1) return;
      var li = document.createElement("li");
      var a = document.createElement("a");
      a.href = "/blog/" + item.slug + "/";
      a.textContent = item.title;
      li.appendChild(a);
      list.appendChild(li);
    });
  });
})();
