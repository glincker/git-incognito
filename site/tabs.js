(function () {
  var root = document.getElementById("tabs");
  var panels = root ? root.querySelectorAll(".tabpanel") : [];
  if (!panels.length) return;
  var names = { npm: "npm", script: "Install script", brew: "Homebrew" };
  var list = document.createElement("div");
  list.className = "tablist";
  list.setAttribute("role", "tablist");
  var btns = [];
  function select(i) {
    btns.forEach(function (b, j) {
      b.setAttribute("aria-selected", j === i ? "true" : "false");
      b.tabIndex = j === i ? 0 : -1;
      panels[j].hidden = j !== i;
    });
  }
  panels.forEach(function (p, i) {
    var b = document.createElement("button");
    b.type = "button";
    b.setAttribute("role", "tab");
    b.textContent = names[p.dataset.tab] || p.dataset.tab;
    p.setAttribute("role", "tabpanel");
    b.addEventListener("click", function () { select(i); });
    b.addEventListener("keydown", function (e) {
      var d = e.key === "ArrowRight" ? 1 : e.key === "ArrowLeft" ? -1 : 0;
      if (!d) return;
      var n = (i + d + btns.length) % btns.length;
      select(n);
      btns[n].focus();
    });
    btns.push(b);
    list.appendChild(b);
  });
  root.insertBefore(list, root.firstChild);
  select(0);
})();
