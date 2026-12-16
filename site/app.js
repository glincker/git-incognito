(function () {
  var run = document.getElementById("run");
  var result = document.getElementById("result");
  var linesBox = document.getElementById("lines");
  var note = document.getElementById("note");
  var text = document.getElementById("text");

  function show(cls, msg) {
    result.className = cls;
    result.textContent = msg;
  }

  function render(r) {
    linesBox.hidden = true;
    if (r.error) { show("bad", r.error); return; }
    if (!r.match) { show("ok", "No match. This text shares no chunks with the note."); return; }
    show("bad", "Match: " + r.detail + ".");
    var src = text.value.split("\n");
    var out = r.lines.map(function (n) { return n + ": " + src[n - 1]; });
    if (out.length) {
      linesBox.textContent = "Lines near a match:\n" + out.join("\n");
      linesBox.hidden = false;
    }
  }

  function check() {
    render(window.gitIncognitoCheck(note.value, text.value));
  }

  if (typeof WebAssembly === "undefined") {
    run.textContent = "WebAssembly is not available";
    return;
  }
  var go = new Go();
  WebAssembly.instantiateStreaming(fetch("guard.wasm"), go.importObject).then(function (res) {
    go.run(res.instance);
    run.disabled = false;
    run.textContent = "Check";
    run.addEventListener("click", check);
    note.addEventListener("input", function () { result.textContent = ""; linesBox.hidden = true; });
    text.addEventListener("input", function () { result.textContent = ""; linesBox.hidden = true; });
  }).catch(function () {
    run.textContent = "Could not load the checker";
  });
})();
