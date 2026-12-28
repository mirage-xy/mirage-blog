(function () {
  var root = document.documentElement;
  var reduce = window.matchMedia && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  if (!reduce && window.requestAnimationFrame) {
    var px = window.innerWidth * 0.72;
    var py = 140;
    var tx = px;
    var ty = py;
    window.addEventListener("pointermove", function (e) {
      tx = e.clientX;
      ty = e.clientY;
      var card = e.target.closest && e.target.closest(".card");
      if (!card) return;
      var rect = card.getBoundingClientRect();
      card.style.setProperty("--lx", (e.clientX - rect.left) + "px");
      card.style.setProperty("--ly", (e.clientY - rect.top) + "px");
    }, { passive: true });
    (function follow() {
      px += (tx - px) * 0.07;
      py += (ty - py) * 0.07;
      root.style.setProperty("--px", px.toFixed(1) + "px");
      root.style.setProperty("--py", py.toFixed(1) + "px");
      window.requestAnimationFrame(follow);
    })();
  }
  var nav = document.querySelector(".nav");
  if (nav && !reduce) {
    var glow = document.createElement("span");
    glow.className = "nav-glow";
    nav.insertBefore(glow, nav.firstChild);
    var links = Array.prototype.slice.call(nav.querySelectorAll("a"));
    var place = function (link) {
      var nr = nav.getBoundingClientRect();
      var r = link.getBoundingClientRect();
      glow.style.left = (r.left - nr.left) + "px";
      glow.style.width = r.width + "px";
      glow.style.opacity = "1";
    };
    var current = links.filter(function (link) {
      return link.pathname === window.location.pathname;
    })[0] || links[0];
    if (current) place(current);
    links.forEach(function (link) {
      link.addEventListener("pointerenter", function () { place(link); });
    });
    nav.addEventListener("pointerleave", function () { if (current) place(current); });
  }

  var dock = document.querySelector(".top-actions");
  if (dock && !reduce) {
    var items = Array.prototype.slice.call(dock.querySelectorAll(".icon-btn, .swatch"));
    dock.addEventListener("pointermove", function (e) {
      items.forEach(function (item) {
        var r = item.getBoundingClientRect();
        var dist = Math.abs(e.clientX - (r.left + r.width / 2));
        var influence = Math.max(0, 1 - dist / 92);
        item.style.transform = "translateY(" + (-influence * 7).toFixed(1) + "px) scale(" + (1 + influence * 0.38).toFixed(3) + ")";
      });
    });
    dock.addEventListener("pointerleave", function () {
      items.forEach(function (item) { item.style.transform = ""; });
    });
  }

  if (!reduce && "IntersectionObserver" in window) {
    var nodes = document.querySelectorAll(".card, .post-list li, .section-label");
    nodes.forEach(function (el) {
      var i = 0;
      var sib = el;
      while ((sib = sib.previousElementSibling)) i += 1;
      el.style.setProperty("--i", String(Math.min(i, 8)));
    });
    var io = new IntersectionObserver(function (entries) {
      entries.forEach(function (entry) {
        if (!entry.isIntersecting) return;
        entry.target.classList.add("in");
        io.unobserve(entry.target);
      });
    }, { threshold: 0.18, rootMargin: "0px 0px -6% 0px" });
    nodes.forEach(function (el) { io.observe(el); });
  }

  var navCheck = document.getElementById("nav-open");
  var navLabel = document.querySelector("label[for='nav-open']");
  if (navCheck && navLabel) {
    var syncNav = function () {
      navLabel.setAttribute("aria-expanded", navCheck.checked ? "true" : "false");
    };
    navCheck.addEventListener("change", syncNav);
    syncNav();
  }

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
    if (!reduce && "IntersectionObserver" in window) {
      var links = Array.prototype.slice.call(toc.querySelectorAll("a[href^='#']"));
      var mark = function (id) {
        links.forEach(function (link) {
          link.classList.toggle("is-current", link.getAttribute("href") === "#" + id);
        });
      };
      var spy = new IntersectionObserver(function (entries) {
        entries.forEach(function (entry) {
          if (entry.isIntersecting) mark(entry.target.id);
        });
      }, { rootMargin: "-20% 0px -70% 0px" });
      links.forEach(function (link) {
        var head = document.getElementById(link.getAttribute("href").slice(1));
        if (head) spy.observe(head);
      });
    }
  }

  var prose = document.querySelector(".article .prose");
  if (prose) {
    var bar = document.createElement("div");
    bar.className = "read-progress";
    document.body.appendChild(bar);
    var tick = function () {
      var total = prose.offsetHeight - window.innerHeight;
      var seen = Math.min(Math.max(-prose.getBoundingClientRect().top, 0), Math.max(total, 0));
      bar.style.transform = "scaleX(" + (total <= 0 ? 1 : seen / total).toFixed(4) + ")";
    };
    window.addEventListener("scroll", tick, { passive: true });
    window.addEventListener("resize", tick);
    tick();
  }

  document.querySelectorAll(".prose pre").forEach(function (pre) {
    var btn = document.createElement("button");
    btn.type = "button";
    btn.className = "copy-btn";
    btn.textContent = "复制";
    btn.addEventListener("click", function () {
      var code = pre.innerText || "";
      if (navigator.clipboard) {
        navigator.clipboard.writeText(code).then(function () {
          btn.textContent = "已复制";
          window.setTimeout(function () { btn.textContent = "复制"; }, 1500);
        });
      }
    });
    pre.appendChild(btn);
  });

  document.addEventListener("keydown", function (e) {
    if (!(e.metaKey || e.ctrlKey) || (e.key !== "k" && e.key !== "K")) return;
    e.preventDefault();
    var box = document.getElementById("search-q");
    if (box) {
      box.focus();
      return;
    }
    window.location.href = "/search/";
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
