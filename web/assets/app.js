/* Embroidery stitch-count pricing and zari karigar ledger — the local
 * interface.
 *
 * Every rule lives in the Go package behind /api. This file reads the answers
 * and draws them; it works nothing out for itself, so there is no second copy
 * of the allowance arithmetic or the shortfall gate to drift out of step with
 * the one that is tested.
 *
 * There is no floating-point arithmetic here either. Amounts arrive as whole
 * paise and weights as whole milligrams, and they are formatted by integer
 * division and a remainder — a tenth of a gram of gold zari is money, and
 * JavaScript's only number type cannot hold it exactly.
 *
 * Everything is built with createElement and textContent rather than innerHTML:
 * a karigar's name or a note is whatever the operator typed, and it goes into
 * the page as text and never as markup. */
(function () {
  "use strict";

  /* ---------- small helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }

  function clear(node) {
    while (node.firstChild) node.removeChild(node.firstChild);
  }

  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message;
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }

  function api(method, path, body) {
    var options = { method: method, headers: {} };
    if (body !== undefined) {
      options.headers["Content-Type"] = "application/json";
      options.body = JSON.stringify(body);
    }
    return fetch(path, options).then(function (response) {
      var type = response.headers.get("Content-Type") || "";
      if (type.indexOf("application/json") < 0) {
        if (!response.ok) throw new Error("the tool returned " + response.status);
        return response.text();
      }
      return response.json().then(function (payload) {
        if (!response.ok) throw new Error((payload && payload.error) || ("the tool returned " + response.status));
        return payload;
      });
    });
  }

  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  /* ---------- units, formatted by integer arithmetic only ---------- */

  function pad(value, width) {
    var text = String(value);
    while (text.length < width) text = "0" + text;
    return text;
  }

  // money takes whole paise and writes rupees.
  function money(paise) {
    var sign = paise < 0 ? "-" : "";
    var whole = Math.abs(paise);
    return sign + String(Math.floor(whole / 100)) + "." + pad(whole % 100, 2);
  }

  // grams takes whole milligrams and writes grams.
  function grams(mg) {
    var sign = mg < 0 ? "-" : "";
    var whole = Math.abs(mg);
    return sign + String(Math.floor(whole / 1000)) + "." + pad(whole % 1000, 3);
  }

  function percent(bp) {
    return String(Math.floor(bp / 100)) + "." + pad(bp % 100, 2) + "%";
  }

  /* ---------- state ---------- */

  var state = null;

  function basisInfo(code) {
    if (!state) return null;
    for (var i = 0; i < state.bases.length; i++) {
      if (state.bases[i].code === code) return state.bases[i];
    }
    return null;
  }

  function jobById(id) {
    if (!state) return null;
    for (var i = 0; i < state.jobs.length; i++) {
      if (state.jobs[i].jobId === id) return state.jobs[i];
    }
    return null;
  }

  function balanceBySeq(seq) {
    if (!state) return null;
    for (var i = 0; i < state.balances.length; i++) {
      if (state.balances[i].issueSeq === seq) return state.balances[i];
    }
    return null;
  }

  function fillSelect(select, options, keep) {
    var previous = keep && select.value ? select.value : null;
    clear(select);
    options.forEach(function (option) {
      var node = el("option", null, option.label);
      node.value = option.value;           // always explicit: a bare option submits its label
      select.appendChild(node);
    });
    if (previous) {
      for (var i = 0; i < select.options.length; i++) {
        if (select.options[i].value === previous) { select.value = previous; return; }
      }
    }
  }

  /* ---------- tabs ---------- */

  var tabs = Array.prototype.slice.call(document.querySelectorAll("[data-tab]"));

  function show(name) {
    tabs.forEach(function (button) {
      var on = button.getAttribute("data-tab") === name;
      button.setAttribute("aria-pressed", on ? "true" : "false");
      var panel = byId("panel-" + button.getAttribute("data-tab"));
      if (panel) panel.hidden = !on;
    });
    flash("");
    if (name === "account") drawAccount();
  }

  tabs.forEach(function (button) {
    button.addEventListener("click", function () { show(button.getAttribute("data-tab")); });
  });

  /* ---------- the board: what is out and what is short ---------- */

  function drawBoard() {
    var body = byId("board-table").querySelector("tbody");
    clear(body);
    var counts = { unknown: 0, short: 0, settled: 0, outMg: 0 };

    state.balances.forEach(function (balance) {
      var row = el("tr");
      var status;
      if (!balance.shortfallKnown) {
        counts.unknown++;
        status = el("span", "chip red", "not weighed");
        row.className = "gone";
      } else if (balance.shortfallMg > 0 && !balance.deductionSeq) {
        counts.short++;
        status = el("span", "chip amber", "short");
      } else {
        counts.settled++;
        status = el("span", "chip green", "settled");
      }
      counts.outMg += balance.issuedMg - balance.workMg - balance.wasteMg;

      var cell = el("td");
      cell.appendChild(status);
      row.appendChild(cell);
      row.appendChild(el("td", "mono", "#" + balance.issueSeq + " · " + balance.jobId));
      row.appendChild(el("td", null, nameFor(balance.karigarCode)));
      row.appendChild(el("td", null, balance.material));
      row.appendChild(el("td", "num mono", grams(balance.issuedMg)));
      row.appendChild(el("td", "num mono", balance.workWeighed ? grams(balance.workMg) : "not weighed"));
      row.appendChild(el("td", "num mono", balance.wasteWeighed ? grams(balance.wasteMg) : "not weighed"));
      row.appendChild(el("td", "num mono", balance.shortfallKnown ? grams(balance.allowanceAppliedMg) : "—"));
      row.appendChild(el("td", "num mono", balance.shortfallKnown ? grams(balance.shortfallMg) : "not computed"));
      row.appendChild(el("td", "mono", balance.deductionSeq ? money(balance.deductedPaise) : "—"));
      body.appendChild(row);
    });

    byId("board-empty").hidden = state.balances.length > 0;

    var strip = byId("board-counts");
    clear(strip);
    [
      ["red", counts.unknown, "not weighed"],
      ["amber", counts.short, "short, not recovered"],
      ["green", counts.settled, "settled"],
      ["grey", grams(counts.outMg), "grams unaccounted"]
    ].forEach(function (item) {
      var box = el("div", "c " + item[0]);
      box.appendChild(el("div", "n", item[1]));
      box.appendChild(el("div", "l", item[2]));
      strip.appendChild(box);
    });

    var pending = byId("board-pending");
    clear(pending);
    var reasons = [];
    state.balances.forEach(function (balance) {
      balance.pending.forEach(function (reason) { reasons.push(reason); });
    });
    if (!reasons.length) return;
    var box = el("div", "verdict no");
    box.appendChild(el("div", "k", "needs doing before anybody is paid"));
    box.appendChild(el("div", "v", reasons.length === 1 ? "1 issue cannot be settled" : reasons.length + " things cannot be settled"));
    var list = el("ul", "reasons");
    reasons.forEach(function (reason) {
      var item = el("li");
      item.appendChild(el("span", "what", reason));
      list.appendChild(item);
    });
    box.appendChild(list);
    pending.appendChild(box);
  }

  function nameFor(code) {
    if (!state) return code;
    for (var i = 0; i < state.karigars.length; i++) {
      if (state.karigars[i].code === code) return state.karigars[i].code + " " + state.karigars[i].name;
    }
    return code;
  }

  /* ---------- jobs ---------- */

  function drawJobs() {
    var body = byId("jobs-table").querySelector("tbody");
    clear(body);
    state.jobs.forEach(function (job) {
      var row = el("tr");
      row.appendChild(el("td", "mono", job.jobId));
      row.appendChild(el("td", null, nameFor(job.karigarCode)));
      var basis = el("td");
      basis.appendChild(el("span", "basis", job.basisLabel));
      if (job.design) basis.appendChild(el("span", "sub2", job.design));
      row.appendChild(basis);
      row.appendChild(el("td", "num mono", money(job.ratePaise)));
      row.appendChild(el("td", "num mono", job.count + " " + job.countUnit));
      row.appendChild(el("td", "num mono", money(job.earnedPaise)));
      row.appendChild(el("td", "num mono", grams(job.issuedMg)));
      var statecell = el("td");
      statecell.appendChild(el("span", job.shortfallKnown ? "chip green" : "chip red",
        job.shortfallKnown ? "zari accounted" : "a weighing is missing"));
      row.appendChild(statecell);
      body.appendChild(row);
    });
    byId("jobs-empty").hidden = state.jobs.length > 0;
  }

  /* ---------- the register ---------- */

  function drawRegister() {
    var body = byId("r-table").querySelector("tbody");
    clear(body);
    state.entries.forEach(function (entry) {
      var row = el("tr");
      var cancelledBy = state.reversed[String(entry.seq)];
      if (cancelledBy) row.className = "gone";
      row.appendChild(el("td", "mono", "#" + entry.seq));
      row.appendChild(el("td", "mono", entry.kind));
      row.appendChild(el("td", "mono", entry.onDate));
      row.appendChild(el("td", "mono", String(entry.recordedAt).slice(0, 10)));
      row.appendChild(el("td", null, entry.karigarCode));
      row.appendChild(el("td", null, describe(entry)));
      row.appendChild(el("td", "mono", cancelledBy ? "reversed by #" + cancelledBy : ""));
      body.appendChild(row);
    });
    byId("r-empty").hidden = state.entries.length > 0;
  }

  function describe(entry) {
    switch (entry.kind) {
      case "job":
        return "job " + entry.jobId + " opened, " + (basisInfo(entry.basis) || { label: entry.basis }).label +
          " at " + money(entry.ratePaise);
      case "work":
        return "work on " + entry.jobId + " — " + money(entry.amountPaise);
      case "issue":
        return grams(entry.issuedMg) + " g of " + entry.material + " out for " + entry.jobId +
          " (allowed " + (entry.allowanceKind === "percent" ? percent(entry.allowanceBp) : grams(entry.allowanceFlatMg) + " g") + ")";
      case "weighing":
        return "weighed back against #" + entry.issueSeq + ": " + grams(entry.weightMg) + " g as " + entry.weighing;
      case "close":
        return "job " + entry.jobId + " handed back (issue #" + entry.issueSeq + ")";
      case "deduction":
        return "shortfall on issue #" + entry.issueSeq + ": " + grams(entry.shortfallMg) + " g at " +
          money(entry.shortfallRatePaisePerGram) + "/g = " + money(entry.amountPaise);
      case "advance":
        return "advance " + money(entry.amountPaise);
      case "payment":
        return "paid " + money(entry.amountPaise);
      case "reversal":
        return "reverses #" + entry.supersedes + " — " + entry.reason;
    }
    return entry.kind;
  }

  /* ---------- settings tables ---------- */

  function drawSettings() {
    byId("s-name").value = state.unit.name || "";
    byId("s-place").value = state.unit.place || "";
    byId("data-file").textContent = state.dataFile;
    byId("data-file-full").textContent = state.dataFile;

    var roll = byId("k-table").querySelector("tbody");
    clear(roll);
    state.karigars.forEach(function (karigar) {
      var row = el("tr");
      row.appendChild(el("td", "mono", karigar.code));
      row.appendChild(el("td", null, karigar.name));
      row.appendChild(el("td", null, karigar.technique || ""));
      row.appendChild(el("td", "mono", karigar.phone || ""));
      row.appendChild(el("td", null, karigar.note || ""));
      roll.appendChild(row);
    });

    var defaults = byId("d-table").querySelector("tbody");
    clear(defaults);
    state.allowanceDefaults.forEach(function (item, index) {
      var row = el("tr");
      row.appendChild(el("td", null, item.material));
      row.appendChild(el("td", null, item.technique || "any"));
      row.appendChild(el("td", "mono", item.kind === "percent" ? percent(item.bp) : grams(item.flatMg) + " g"));
      row.appendChild(el("td", null, item.basis));
      row.appendChild(el("td", "mono", item.setOn || ""));
      var acts = el("td", "acts");
      var remove = el("button", "danger", "remove");
      remove.type = "button";
      remove.addEventListener("click", function () { removeDefault(index); });
      acts.appendChild(remove);
      row.appendChild(acts);
      defaults.appendChild(row);
    });
    byId("d-empty").hidden = state.allowanceDefaults.length > 0;

    var rates = byId("t-table").querySelector("tbody");
    clear(rates);
    state.materialRates.forEach(function (item, index) {
      var row = el("tr");
      row.appendChild(el("td", null, item.material));
      row.appendChild(el("td", "num mono", money(item.paisePerGram)));
      row.appendChild(el("td", null, item.basis));
      row.appendChild(el("td", "mono", item.setOn || ""));
      var acts = el("td", "acts");
      var remove = el("button", "danger", "remove");
      remove.type = "button";
      remove.addEventListener("click", function () { removeRate(index); });
      acts.appendChild(remove);
      row.appendChild(acts);
      rates.appendChild(row);
    });

    var list = byId("materials");
    clear(list);
    state.materials.forEach(function (material) {
      var option = el("option");
      option.value = material;
      list.appendChild(option);
    });
  }

  /* ---------- the selectors ---------- */

  function refreshSelectors() {
    var people = state.karigars.map(function (karigar) {
      return { value: karigar.code, label: karigar.code + " · " + karigar.name };
    });
    if (!people.length) people = [{ value: "", label: "— add somebody to the roll first —" }];
    ["j-karigar", "a-karigar"].forEach(function (id) { fillSelect(byId(id), people, true); });

    var jobs = state.jobs.map(function (job) {
      return { value: job.jobId, label: job.jobId + " · " + nameFor(job.karigarCode) + " · " + job.basisLabel };
    });
    if (!jobs.length) jobs = [{ value: "", label: "— open a job first —" }];
    ["w-job", "i-job"].forEach(function (id) { fillSelect(byId(id), jobs, true); });

    var issues = state.balances.map(function (balance) {
      return {
        value: String(balance.issueSeq),
        label: "#" + balance.issueSeq + " · " + balance.jobId + " · " + balance.material +
          " · " + grams(balance.issuedMg) + " g out"
      };
    });
    if (!issues.length) issues = [{ value: "", label: "— issue some material first —" }];
    ["z-issue", "m-issue"].forEach(function (id) { fillSelect(byId(id), issues, true); });

    syncWorkBasis();
  }

  function syncWorkBasis() {
    var job = jobById(byId("w-job").value);
    var label = byId("w-count-label");
    var note = byId("w-basis-note");
    if (!job) {
      label.textContent = "Count";
      note.textContent = "";
      return;
    }
    label.textContent = job.countUnit.charAt(0).toUpperCase() + job.countUnit.slice(1);
    note.textContent = "Job " + job.jobId + " is priced " + job.basisLabel + " at " + money(job.ratePaise) +
      " " + job.rateUnit + ", fixed when it was opened. Work on it is counted in " + job.countUnit +
      " and this tool will not re-cost it on another basis.";
  }

  byId("w-job").addEventListener("change", syncWorkBasis);

  function syncBasisLabels(selectId, unitId, countLabelId) {
    var info = basisInfo(byId(selectId).value);
    if (!info) return;
    byId(unitId).textContent = info.rateUnit;
    if (countLabelId) {
      byId(countLabelId).textContent = info.countUnit.charAt(0).toUpperCase() + info.countUnit.slice(1);
    }
  }

  byId("q-basis").addEventListener("change", function () { syncBasisLabels("q-basis", "q-rate-unit", "q-count-label"); });
  byId("j-basis").addEventListener("change", function () { syncBasisLabels("j-basis", "j-rate-unit", null); });

  byId("i-allowance-kind").addEventListener("change", function () {
    byId("i-allowance-label").textContent = byId("i-allowance-kind").value === "flat" ? "Grams" : "Per cent";
  });

  byId("m-kind").addEventListener("change", function () {
    var deduction = byId("m-kind").value === "deduction";
    byId("m-issue-row").hidden = !deduction;
    byId("m-note-row").hidden = deduction;
    byId("m-amount-label").textContent = deduction ? "Rupees per gram of shortfall" : "Amount";
  });

  /* ---------- quoting ---------- */

  function quantityFor(basis, count) {
    var quantity = { stitches: "", motifs: "", headMinutes: "" };
    if (basis === "stitch-1000") quantity.stitches = count;
    else if (basis === "motif") quantity.motifs = count;
    else quantity.headMinutes = count;
    return quantity;
  }

  byId("q-go").addEventListener("click", function () {
    var basis = byId("q-basis").value;
    var quantity = quantityFor(basis, byId("q-count").value.trim());
    var query = "?basis=" + encodeURIComponent(basis) +
      "&rate=" + encodeURIComponent(byId("q-rate").value.trim()) +
      "&stitches=" + encodeURIComponent(quantity.stitches) +
      "&motifs=" + encodeURIComponent(quantity.motifs) +
      "&headMinutes=" + encodeURIComponent(quantity.headMinutes);
    api("GET", "/api/quote" + query).then(function (quote) {
      var out = byId("q-out");
      clear(out);
      var box = el("div", "verdict unknown");
      box.appendChild(el("div", "k", "priced " + quote.basisLabel));
      box.appendChild(el("div", "v", money(quote.amountPaise)));
      box.appendChild(el("div", "sub", quote.working));
      box.appendChild(el("div", "sub", quote.count + " " + quote.countUnit + " at " +
        money(quote.ratePaise) + " " + quote.rateUnit + " · " + quote.roundingRule));
      out.appendChild(box);
      flash("");
    }).catch(fail);
  });

  /* ---------- writing lines ---------- */

  function write(body, done) {
    return api("POST", "/api/entry", body).then(function (result) {
      flash("Line #" + result.entry.seq + " written to the register.", "ok");
      if (done) done(result);
      return load();
    }).catch(fail);
  }

  byId("j-go").addEventListener("click", function () {
    write({
      kind: "job",
      karigar: byId("j-karigar").value,
      onDate: byId("j-date").value,
      jobId: byId("j-id").value.trim(),
      design: byId("j-design").value.trim(),
      technique: byId("j-technique").value.trim(),
      basis: byId("j-basis").value,
      rate: byId("j-rate").value.trim(),
      note: byId("j-note").value.trim()
    }, function () { byId("j-id").value = ""; });
  });

  byId("w-go").addEventListener("click", function () {
    var job = jobById(byId("w-job").value);
    if (!job) { fail(new Error("choose a job first")); return; }
    var quantity = quantityFor(job.basis, byId("w-count").value.trim());
    write({
      kind: "work",
      karigar: job.karigarCode,
      onDate: byId("w-date").value,
      jobId: job.jobId,
      basis: job.basis,
      stitches: quantity.stitches,
      motifs: quantity.motifs,
      headMinutes: quantity.headMinutes,
      note: byId("w-note").value.trim()
    }, function () { byId("w-count").value = ""; });
  });

  byId("i-go").addEventListener("click", function () {
    var job = jobById(byId("i-job").value);
    if (!job) { fail(new Error("choose a job first")); return; }
    write({
      kind: "issue",
      karigar: job.karigarCode,
      onDate: byId("i-date").value,
      jobId: job.jobId,
      material: byId("i-material").value.trim(),
      issued: byId("i-issued").value.trim(),
      allowanceKind: byId("i-allowance-kind").value,
      allowance: byId("i-allowance").value.trim(),
      allowanceBasis: byId("i-basis").value.trim(),
      technique: job.technique,
      note: byId("i-note").value.trim()
    }, function () { byId("i-issued").value = ""; });
  });

  function issueChoice() {
    var seq = parseInt(byId("z-issue").value, 10);
    var balance = isNaN(seq) ? null : balanceBySeq(seq);
    if (!balance) fail(new Error("choose an issue first"));
    return balance;
  }

  byId("z-go").addEventListener("click", function () {
    var balance = issueChoice();
    if (!balance) return;
    write({
      kind: "weighing",
      karigar: balance.karigarCode,
      onDate: byId("z-date").value,
      issueSeq: balance.issueSeq,
      weighing: byId("z-weighing").value,
      weight: byId("z-weight").value.trim(),
      note: byId("z-note").value.trim()
    }, function () { byId("z-weight").value = ""; });
  });

  byId("z-close").addEventListener("click", function () {
    var balance = issueChoice();
    if (!balance) return;
    write({
      kind: "close",
      karigar: balance.karigarCode,
      onDate: byId("z-date").value,
      issueSeq: balance.issueSeq,
      note: byId("z-note").value.trim()
    });
  });

  byId("m-go").addEventListener("click", function () {
    var kind = byId("m-kind").value;
    var karigar = byId("a-karigar").value;
    if (kind === "deduction") {
      var balance = issueChoiceForMoney();
      if (!balance) return;
      write({
        kind: "deduction",
        karigar: balance.karigarCode,
        onDate: byId("m-date").value,
        issueSeq: balance.issueSeq,
        shortfallRate: byId("m-amount").value.trim(),
        note: byId("m-note2").value.trim()
      }, function () { byId("m-amount").value = ""; });
      return;
    }
    write({
      kind: kind,
      karigar: karigar,
      onDate: byId("m-date").value,
      amount: byId("m-amount").value.trim(),
      note: byId("m-note").value.trim()
    }, function () { byId("m-amount").value = ""; });
  });

  function issueChoiceForMoney() {
    var seq = parseInt(byId("m-issue").value, 10);
    var balance = isNaN(seq) ? null : balanceBySeq(seq);
    if (!balance) fail(new Error("choose the issue the shortfall is on"));
    return balance;
  }

  byId("v-go").addEventListener("click", function () {
    var seq = parseInt(byId("v-seq").value, 10);
    if (isNaN(seq)) { fail(new Error("which line number is being reversed?")); return; }
    var target = null;
    state.entries.forEach(function (entry) { if (entry.seq === seq) target = entry; });
    if (!target) { fail(new Error("there is no line #" + seq)); return; }
    write({
      kind: "reversal",
      karigar: target.karigarCode,
      onDate: byId("v-date").value,
      supersedes: seq,
      reason: byId("v-reason").value.trim()
    }, function () { byId("v-seq").value = ""; byId("v-reason").value = ""; });
  });

  /* ---------- settings ---------- */

  function saveSettings(body, message) {
    return api("PUT", "/api/settings", body).then(function () {
      flash(message, "ok");
      return load();
    }).catch(fail);
  }

  byId("s-go").addEventListener("click", function () {
    saveSettings({ unit: { name: byId("s-name").value.trim(), place: byId("s-place").value.trim() } },
      "Saved. It will print at the head of every slip.");
  });

  byId("k-go").addEventListener("click", function () {
    api("PUT", "/api/karigar", {
      code: byId("k-code").value.trim(),
      name: byId("k-name").value.trim(),
      phone: byId("k-phone").value.trim(),
      technique: byId("k-technique").value.trim(),
      note: byId("k-note").value.trim()
    }).then(function () {
      flash("The roll is saved on this machine and nowhere else.", "ok");
      byId("k-code").value = "";
      byId("k-name").value = "";
      byId("k-phone").value = "";
      return load();
    }).catch(fail);
  });

  function currentDefaults() {
    return state.allowanceDefaults.map(function (item) {
      return {
        technique: item.technique, material: item.material, kind: item.kind,
        allowance: item.kind === "percent" ? percent(item.bp).replace("%", "") : grams(item.flatMg),
        basis: item.basis, setOn: item.setOn
      };
    });
  }

  function currentRates() {
    return state.materialRates.map(function (item) {
      return { material: item.material, perGram: money(item.paisePerGram), basis: item.basis, setOn: item.setOn };
    });
  }

  byId("d-go").addEventListener("click", function () {
    var list = currentDefaults();
    list.push({
      technique: byId("d-technique").value.trim(),
      material: byId("d-material").value.trim(),
      kind: byId("d-kind").value,
      allowance: byId("d-allowance").value.trim(),
      basis: byId("d-basis").value.trim(),
      setOn: byId("d-set").value
    });
    saveSettings({ allowanceDefaults: list },
      "Saved. It is copied onto an issue when material goes out; issues already made do not move.");
  });

  function removeDefault(index) {
    var list = currentDefaults();
    list.splice(index, 1);
    saveSettings({ allowanceDefaults: list }, "Removed. Issues already made keep the figure they were given.");
  }

  byId("t-go").addEventListener("click", function () {
    var list = currentRates();
    list.push({
      material: byId("t-material").value.trim(),
      perGram: byId("t-rate").value.trim(),
      basis: byId("t-basis").value.trim(),
      setOn: byId("t-set").value
    });
    saveSettings({ materialRates: list }, "Saved.");
  });

  function removeRate(index) {
    var list = currentRates();
    list.splice(index, 1);
    saveSettings({ materialRates: list }, "Removed.");
  }

  /* ---------- the karigar's account ---------- */

  function drawAccount() {
    var code = byId("a-karigar").value;
    var summary = byId("a-summary");
    var pendingBox = byId("a-pending");
    var body = byId("a-lines").querySelector("tbody");
    clear(summary); clear(pendingBox); clear(body);
    byId("a-slip-out").hidden = true;
    if (!code) return;

    api("GET", "/api/account?karigar=" + encodeURIComponent(code)).then(function (account) {
      var strip = el("div", "counts");
      [
        ["grey", money(account.earnedPaise), "work earned"],
        ["amber", money(account.deductedPaise), "zari shortfall"],
        ["amber", money(account.advancedPaise), "advanced"],
        ["grey", money(account.paidPaise), "paid"],
        ["green", money(account.netPayablePaise), "net payable"]
      ].forEach(function (item) {
        var box = el("div", "c " + item[0]);
        box.appendChild(el("div", "n", item[1]));
        box.appendChild(el("div", "l", item[2]));
        strip.appendChild(box);
      });
      summary.appendChild(strip);

      if (account.pending.length) {
        var box = el("div", "verdict no");
        box.appendChild(el("div", "k", "this account is not settled"));
        box.appendChild(el("div", "v", "the net payable above is not final"));
        var list = el("ul", "reasons");
        account.pending.forEach(function (reason) {
          var item = el("li");
          item.appendChild(el("span", "what", reason));
          list.appendChild(item);
        });
        box.appendChild(list);
        pendingBox.appendChild(box);
      }

      account.lines.forEach(function (line) {
        var row = el("tr");
        if (line.reversed) row.className = "gone";
        row.appendChild(el("td", "mono", "#" + line.seq));
        row.appendChild(el("td", "mono", line.onDate));
        var what = el("td", null, line.what);
        if (line.reversed) what.appendChild(el("span", "sub2", "reversed by #" + line.reversedBy + " — " + line.reason));
        row.appendChild(what);
        row.appendChild(el("td", "num mono", line.amountPaise ? money(line.amountPaise) : ""));
        row.appendChild(el("td", "num mono", money(line.runningPaise)));
        body.appendChild(row);
      });
    }).catch(fail);
  }

  byId("a-karigar").addEventListener("change", drawAccount);

  byId("a-slip").addEventListener("click", function () {
    var code = byId("a-karigar").value;
    if (!code) { fail(new Error("choose a karigar")); return; }
    var asOf = byId("a-date").value;
    api("GET", "/api/slip?karigar=" + encodeURIComponent(code) + "&asOf=" + encodeURIComponent(asOf))
      .then(function (text) {
        var out = byId("a-slip-out");
        out.textContent = text;
        out.hidden = false;
        flash("");
      }).catch(fail);
  });

  byId("a-print").addEventListener("click", function () { window.print(); });

  /* ---------- load ---------- */

  function load() {
    return api("GET", "/api/state").then(function (payload) {
      state = payload;
      drawBoard();
      drawJobs();
      drawRegister();
      drawSettings();
      refreshSelectors();
      if (!byId("panel-account").hidden) drawAccount();
    }).catch(fail);
  }

  function today() { return state && state.today ? state.today : ""; }

  api("GET", "/api/state").then(function (payload) {
    state = payload;
    ["j-date", "w-date", "i-date", "z-date", "m-date", "v-date", "a-date", "d-set", "t-set"].forEach(function (id) {
      var field = byId(id);
      if (field && !field.value) field.value = today();
    });
    syncBasisLabels("q-basis", "q-rate-unit", "q-count-label");
    syncBasisLabels("j-basis", "j-rate-unit", null);
    return load();
  }).catch(fail);
})();
