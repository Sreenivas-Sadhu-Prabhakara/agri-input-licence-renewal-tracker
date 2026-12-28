/* Agri-Input Licence Renewal Tracker — the local interface.
 *
 * Every rule lives in the Go package behind /api; this file draws its answers
 * and works nothing out for itself, so there is no second copy of the dates
 * logic to drift. Owner-typed text always goes in through textContent, never
 * as markup. */
(function () {
  "use strict";

  /* ---------- helpers ---------- */

  function el(tag, className, text) {
    var node = document.createElement(tag);
    if (className) node.className = className;
    if (text !== undefined && text !== null) node.textContent = String(text);
    return node;
  }
  function clear(node) { while (node.firstChild) node.removeChild(node.firstChild); }
  function byId(id) { return document.getElementById(id); }

  function flash(message, level) {
    var box = byId("flash");
    box.textContent = message || "";
    if (level) box.setAttribute("data-level", level); else box.removeAttribute("data-level");
    box.hidden = !message;
  }
  function fail(err) { flash(err && err.message ? err.message : String(err), "bad"); }

  function query(params) {
    var parts = [];
    Object.keys(params).forEach(function (k) {
      if (params[k] === undefined || params[k] === null || params[k] === "") return;
      parts.push(encodeURIComponent(k) + "=" + encodeURIComponent(params[k]));
    });
    return parts.length ? "?" + parts.join("&") : "";
  }

  function api(method, path, body, raw) {
    var opts = { method: method, headers: {} };
    if (raw) {
      opts.body = raw;
      opts.headers["Content-Type"] = "application/octet-stream";
    } else if (body !== undefined) {
      opts.headers["Content-Type"] = "application/json";
      opts.body = JSON.stringify(body);
    }
    return fetch(path, opts).then(function (res) {
      return res.json().then(function (payload) {
        if (!res.ok) throw new Error((payload && payload.error) || ("the tool returned " + res.status));
        return payload;
      });
    });
  }

  function numOrNull(id) {
    var v = byId(id).value.trim();
    return v === "" ? null : parseInt(v, 10);
  }

  /* ---------- state ---------- */

  var state = null;   // /api/state
  var board = null;   // /api/board
  var editing = null; // the licence open in the form, or null for a new one
  var selected = "";  // licence shown in the detail panel

  function asOf() { return byId("asof").value || undefined; }
  function presetOf(kind) {
    return (state.presets || []).filter(function (p) { return p.kind === kind; })[0];
  }
  function rowOf(id) {
    return ((board && board.rows) || []).filter(function (r) { return r.licence.id === id; })[0];
  }

  /* ---------- tabs ---------- */

  function showTab(name) {
    document.querySelectorAll("[data-tab]").forEach(function (b) {
      b.setAttribute("aria-pressed", b.getAttribute("data-tab") === name ? "true" : "false");
    });
    document.querySelectorAll(".panel").forEach(function (p) { p.hidden = p.id !== "panel-" + name; });
  }

  /* ---------- loading ---------- */

  function loadAll() {
    return api("GET", "/api/state").then(function (s) {
      state = s;
      byId("data-file").textContent = s.dataFile;
      if (!byId("asof").value) byId("asof").value = s.today;
      fillKinds();
      fillSettings();
      drawStale();
      return loadBoard();
    }).catch(fail);
  }

  // FPA licences saved before categories existed. Nothing changes until the
  // owner picks the category; then what could not be carried over is named.
  function drawStale() {
    var box = byId("stale"); clear(box);
    (state.stale || []).forEach(function (n) {
      var kind = (state.licences.filter(function (l) { return l.id === n.licenceId; })[0] || {}).kind;
      var div = el("div", "note"); div.setAttribute("role", "status");
      div.appendChild(el("p", "", n.title + ": " + n.message));
      var row = el("div", "btnrow");
      (state.categories || []).filter(function (c) { return c.kinds.indexOf(kind) >= 0; }).forEach(function (c) {
        var b = el("button", "btn", "It is: " + c.label); b.type = "button";
        b.addEventListener("click", function () {
          api("POST", "/api/licence/category", { id: n.licenceId, category: c.key }).then(function (res) {
            flash("Saved as " + c.label + "." + (res.lost.length ? " Not carried over to the new checklist: " + res.lost.join("; ") + "." : ""), res.lost.length ? "" : "ok");
            return loadAll();
          }).catch(fail);
        });
        row.appendChild(b);
      });
      div.appendChild(row);
      box.appendChild(div);
    });
  }

  function loadBoard() {
    return api("GET", "/api/board" + query({ asOf: asOf(), days: byId("rem-days").value })).then(function (b) {
      board = b;
      drawBoard();
      drawPicker();
      drawDetail();
      drawReminders();
    }).catch(fail);
  }

  /* ---------- board ---------- */

  function chip(row) {
    var labels = { expired: "expired", grace: "window", unknown: "no date", final: "urgent", due: "due", ok: "ok", none: "no expiry" };
    return el("span", "chip " + row.colour, labels[row.status] || row.status);
  }

  function readyBar(r) {
    var wrap = el("span", "ready");
    var bar = el("span", "bar");
    var pct = r.total ? Math.round((r.done / r.total) * 10) * 10 : 0;
    bar.appendChild(el("i", "w" + pct));
    wrap.appendChild(bar);
    wrap.appendChild(el("span", "", r.done + "/" + r.total));
    return wrap;
  }

  function drawBoard() {
    var counts = byId("counts");
    clear(counts);
    [["red", "Act now"], ["amber", "Coming up"], ["green", "In time"], ["grey", "No expiry"]].forEach(function (c) {
      var box = el("div", "c " + c[0]);
      box.appendChild(el("div", "n", board.counts[c[0]]));
      box.appendChild(el("div", "l", c[1]));
      counts.appendChild(box);
    });
    (board.fees || []).filter(function (f) { return f.minor > 0; }).forEach(function (f) {
      var box = el("div", "c fee");
      box.appendChild(el("div", "n", f.formatted));
      box.appendChild(el("div", "l", "fees to lodge in " + board.horizon + " days · " + f.licences + " licence(s)"));
      counts.appendChild(box);
    });

    var body = byId("board").querySelector("tbody");
    clear(body);
    board.rows.forEach(function (row) {
      var l = row.licence;
      var tr = el("tr");
      var td = el("td"); td.appendChild(chip(row)); tr.appendChild(td);

      td = el("td");
      td.appendChild(el("strong", "", row.title));
      var sub = [l.premises || "Main shop", l.number ? "No. " + l.number : ""].filter(Boolean).join(" · ");
      td.appendChild(el("span", "sub2", sub));
      var warnCount = row.blockers.length + row.sourceWarnings.length;
      if (warnCount) td.appendChild(el("span", "sub2", "⚠ " + warnCount + " warning(s) — open the checklist"));
      tr.appendChild(td);

      tr.appendChild(el("td", "auth", row.authority));
      td = el("td", "", row.expires || "—");
      if (row.computed) td.appendChild(el("span", "sub2", "computed"));
      tr.appendChild(td);
      td = el("td", row.pastActBy ? "late" : "", row.actBy || "—");
      if (row.season) td.appendChild(el("span", "sub2", "before " + row.season.season));
      tr.appendChild(td);
      tr.appendChild(el("td", "num", row.daysLeft === null ? "—" : row.daysLeft));
      td = el("td"); td.appendChild(readyBar(row.readiness)); tr.appendChild(td);

      td = el("td", "acts");
      var open = el("button", "mini", "Checklist");
      open.type = "button";
      open.addEventListener("click", function () { selected = l.id; drawPicker(); drawDetail(); showTab("detail"); });
      var edit = el("button", "mini", "Edit");
      edit.type = "button";
      edit.addEventListener("click", function () { openEditor(l); });
      td.appendChild(open); td.appendChild(document.createTextNode(" ")); td.appendChild(edit);
      tr.appendChild(td);
      body.appendChild(tr);
    });
    byId("board-empty").hidden = board.rows.length > 0;
  }

  /* ---------- detail: checklist, documents, pack, renew ---------- */

  function drawPicker() {
    var pick = byId("detail-pick");
    clear(pick);
    board.rows.forEach(function (row) {
      var o = el("option", "", row.title + (row.licence.premises ? " — " + row.licence.premises : "") + (row.licence.number ? " (" + row.licence.number + ")" : ""));
      o.value = row.licence.id;
      pick.appendChild(o);
    });
    if (!rowOf(selected) && board.rows.length) selected = board.rows[0].licence.id;
    pick.value = selected;
  }

  function fact(dl, k, v, cls) {
    var d = el("div");
    d.appendChild(el("dt", "", k));
    d.appendChild(el("dd", cls || "", v));
    dl.appendChild(d);
  }

  function drawDetail() {
    var host = byId("detail-body");
    clear(host);
    var row = rowOf(selected);
    if (!row) { host.appendChild(el("p", "empty", "Add a licence first.")); return; }
    var l = row.licence;

    var dl = el("dl", "facts");
    fact(dl, "Status", row.message);
    fact(dl, "Expires", (row.expires || "—") + (row.computed ? " (computed)" : ""));
    fact(dl, "Lodge by", row.actBy || "—", row.pastActBy ? "late" : "");
    if (row.graceEnds) fact(dl, "Window closes", row.graceEnds);
    fact(dl, "Ready", row.readiness.done + " of " + row.readiness.total);
    if (row.fee) fact(dl, "Expected fee", row.fee);
    host.appendChild(dl);

    var warns = el("ul", "warns");
    if (row.season) {
      warns.appendChild(el("li", "season", "Runs out during " + row.season.season + " (" + row.season.opens + " to " + row.season.closes + "): lodge the renewal by " + row.season.renewBefore + " so the new licence is in hand before the rush."));
    }
    if (row.pastActBy) warns.appendChild(el("li", "", "The lodge-by date has passed and no renewal is recorded as lodged."));
    row.blockers.concat(row.sourceWarnings).forEach(function (w) { warns.appendChild(el("li", "", w)); });
    if (warns.childNodes.length) host.appendChild(warns);
    if (row.blockers.length && row.requiresBasis) host.appendChild(el("p", "hint", "Basis: " + row.requiresBasis));

    var sheet = el("div", "sheet");
    sheet.appendChild(el("h3", "", row.title + (l.number ? " — " + l.number : "")));
    sheet.appendChild(el("p", "law", "Under " + row.law + ". Issued by " + row.authority + ". " + row.validityBasis + "."));
    var items = row.items; // the server's checklist for this licence, category applied
    var ticked = {};
    (l.ticks || []).forEach(function (t) { ticked[t] = true; });
    var files = {};
    (l.docs || []).forEach(function (d) { (files[d.item] = files[d.item] || []).push(d); });
    var ul = el("ul", "ticks");
    items.forEach(function (text, i) {
      var li = el("li", ticked[i] || files[i] ? "done" : "");
      var label = el("label");
      var box = el("input");
      box.type = "checkbox";
      box.checked = !!(ticked[i] || files[i]);
      box.disabled = !!files[i] && !ticked[i];
      box.title = box.disabled ? "Done because a document is attached" : "";
      box.addEventListener("change", function () {
        api("PUT", "/api/tick", { id: l.id, item: i, done: box.checked }).then(loadBoard).catch(fail);
      });
      label.appendChild(box);
      label.appendChild(el("span", "", (i + 1) + ". " + text));
      li.appendChild(label);
      if (files[i]) li.appendChild(docLinks(l, files[i]));
      ul.appendChild(li);
    });
    sheet.appendChild(ul);
    if (files[-1]) {
      sheet.appendChild(el("p", "law", "Other attached files"));
      sheet.appendChild(docLinks(l, files[-1]));
    }
    if ((l.sources || []).length) {
      sheet.appendChild(el("p", "law", "Source / principal certificates: " + l.sources.map(function (s) {
        return s.company + (s.validUntil ? " (to " + s.validUntil + ")" : "");
      }).join("; ")));
    }
    host.appendChild(sheet);

    host.appendChild(uploader(l, items));

    var btns = el("div", "btnrow");
    var pack = el("a", "btn primary", "Download renewal pack (.zip)");
    pack.href = "/api/pack.zip" + query({ id: l.id, asOf: asOf() });
    pack.setAttribute("download", "");
    var print = el("button", "btn ghost", "Print this checklist");
    print.type = "button";
    print.addEventListener("click", function () { window.print(); });
    btns.appendChild(pack); btns.appendChild(print);
    host.appendChild(btns);
    host.appendChild(el("p", "hint", "The pack holds a cover sheet — the licence, its dates, this checklist with each line's state and the file that answers it, the source certificates and any warnings — and every scan attached here."));

    host.appendChild(renewForm(l, row));
  }

  function docLinks(l, docs) {
    var wrap = el("div", "files");
    docs.forEach(function (d) {
      var a = el("a", "mini", d.name + " · " + Math.max(1, Math.round(d.size / 1024)) + " KB");
      a.href = "/api/doc" + query({ id: l.id, doc: d.id });
      a.setAttribute("download", "");
      var del = el("button", "mini danger", "Remove");
      del.type = "button";
      del.setAttribute("aria-label", "Remove " + d.name);
      del.addEventListener("click", function () {
        if (!window.confirm("Remove " + d.name + "? The scan file is deleted.")) return;
        api("DELETE", "/api/doc" + query({ id: l.id, doc: d.id })).then(function () { flash("Removed " + d.name, "ok"); return loadAll(); }).catch(fail);
      });
      wrap.appendChild(a); wrap.appendChild(del);
    });
    return wrap;
  }

  function uploader(l, items) {
    var box = el("div", "uploader noprint");
    var f1 = el("div", "field");
    var lab = el("label", "", "Attach a scan (PDF, JPEG, PNG or WebP, up to 10 MB)");
    lab.setAttribute("for", "up-file");
    var input = el("input");
    input.type = "file"; input.id = "up-file"; input.accept = ".pdf,.jpg,.jpeg,.png,.webp,application/pdf,image/*";
    f1.appendChild(lab); f1.appendChild(input);
    var f2 = el("div", "field");
    var lab2 = el("label", "", "It answers checklist line");
    lab2.setAttribute("for", "up-item");
    var sel = el("select");
    sel.id = "up-item";
    var none = el("option", "", "— general attachment —"); none.value = "-1"; sel.appendChild(none);
    items.forEach(function (t, i) {
      var o = el("option", "", (i + 1) + ". " + (t.length > 60 ? t.slice(0, 57) + "…" : t));
      o.value = String(i);
      sel.appendChild(o);
    });
    f2.appendChild(lab2); f2.appendChild(sel);
    var go = el("button", "btn", "Attach");
    go.type = "button";
    go.addEventListener("click", function () {
      var file = input.files && input.files[0];
      if (!file) { flash("Choose a file first.", "bad"); return; }
      go.disabled = true;
      api("POST", "/api/doc" + query({ id: l.id, item: sel.value, name: file.name }), undefined, file)
        .then(function () { flash("Attached " + file.name, "ok"); return loadAll(); })
        .catch(fail)
        .then(function () { go.disabled = false; });
    });
    box.appendChild(f1); box.appendChild(f2); box.appendChild(go);
    return box;
  }

  function renewForm(l, row) {
    var wrap = el("div", "noprint");
    wrap.appendChild(el("h3", "sub", "Mark as renewed"));
    wrap.appendChild(el("p", "hint", "When the new licence arrives: the current term goes into the history, ticks and the lodged date are cleared for the next cycle, and scans stay. Leave the dates blank to start the new term the day after " + (row.expires || "the old expiry") + " and compute its expiry from the term."));
    var r3 = el("div", "row3");
    function field(id, text, type) {
      var f = el("div", "field");
      var lab = el("label", "", text); lab.setAttribute("for", id);
      var input = el("input"); input.type = type; input.id = id;
      f.appendChild(lab); f.appendChild(input); r3.appendChild(f);
      return input;
    }
    var num = field("rn-number", "New licence number", "text");
    var iss = field("rn-issued", "New issue date", "date");
    var exp = field("rn-expires", "New expiry, as printed", "date");
    wrap.appendChild(r3);
    var go = el("button", "btn", "Mark renewed");
    go.type = "button";
    go.addEventListener("click", function () {
      api("POST", "/api/renew", { id: l.id, number: num.value, issuedOn: iss.value, expiresOn: exp.value })
        .then(function (saved) { flash("Renewed — the licence now runs to " + (saved.expiresOn || "its computed expiry") + ".", "ok"); return loadAll(); })
        .catch(fail);
    });
    var btns = el("div", "btnrow"); btns.appendChild(go);
    wrap.appendChild(btns);
    if ((l.history || []).length) {
      wrap.appendChild(el("p", "hint", "Past terms: " + l.history.map(function (h) {
        return (h.number || "no number") + " to " + (h.expiresOn || "?");
      }).join(" · ")));
    }
    return wrap;
  }

  /* ---------- edit form ---------- */

  function fillKinds() {
    var sel = byId("f-kind");
    if (sel.options.length) return;
    [["IN", "India"], ["PH", "Philippines"]].forEach(function (j) {
      var g = el("optgroup"); g.label = j[1];
      state.presets.filter(function (p) { return p.jurisdiction === j[0]; }).forEach(function (p) {
        var o = el("option", "", p.title); o.value = p.kind; g.appendChild(o);
      });
      sel.appendChild(g);
    });
    describeKind();
  }

  function describeKind() {
    var p = presetOf(byId("f-kind").value);
    if (!p) return;
    var cat = fillCategories(p);
    var basis = cat ? cat.validityBasis : p.validityBasis;
    var lead = p.leadMonths ? p.leadMonths + " months (" + (p.lateSurcharge ? "FPA asks for the renewal three months before expiry; filed after expiry, 50% surcharge on the fees within a month, 100% after" : "") + ")" : p.leadDays + " days";
    var text = "Under " + p.law + ". Issued by " + p.authority + ". Term: " + basis + ". Lead time " + lead;
    if (p.graceDays) text += "; " + p.graceDays + "-day " + p.graceLabel;
    text += ".";
    if (p.note) text += " " + p.note;
    byId("f-preset").textContent = text;
    byId("f-cur").textContent = p.currency === "INR" ? "in rupees" : "in pesos";
    byId("f-sources-h").hidden = byId("f-sources-hint").hidden = !p.hasSources;
  }

  // The FPA category select: only for FPA kinds, only that kind's categories.
  // Returns the chosen category, or null.
  function fillCategories(p) {
    var field = byId("f-category-field"), sel = byId("f-category");
    var cats = (state.categories || []).filter(function (c) { return c.kinds.indexOf(p.kind) >= 0; });
    field.hidden = cats.length === 0;
    var keep = sel.value;
    clear(sel);
    var none = el("option", "", editing && !editing.category && cats.length ? "Not recorded (saved before categories) — choose one" : "Choose the category");
    none.value = ""; sel.appendChild(none);
    cats.forEach(function (c) { var o = el("option", "", c.label); o.value = c.key; sel.appendChild(o); });
    sel.value = cats.some(function (c) { return c.key === keep; }) ? keep : "";
    byId("f-category-note").textContent = editing && editing.category && sel.value && sel.value !== editing.category
      ? "Changing the category changes the checklist. Ticks and attachments follow their line by its text; an attachment whose line is gone moves to other attached files."
      : "";
    return cats.filter(function (c) { return c.key === sel.value; })[0] || null;
  }

  function sourceRow(s) {
    var row = el("div", "source-row");
    function input(type, value, ph, label) {
      var i = el("input"); i.type = type; i.value = value || ""; i.placeholder = ph; i.setAttribute("aria-label", label);
      row.appendChild(i); return i;
    }
    input("text", s.company, "Company", "Source company");
    input("text", s.products, "Products or brands", "Products");
    input("date", s.validUntil, "", "Certificate valid until");
    var del = el("button", "mini danger", "Remove"); del.type = "button";
    del.addEventListener("click", function () { row.remove(); });
    row.appendChild(del);
    byId("f-sources").appendChild(row);
  }

  function openEditor(l) {
    editing = l || null;
    var v = l || { kind: byId("f-kind").value || "in-seed" };
    byId("edit-title").textContent = l ? "Edit licence" : "Add a licence";
    byId("f-kind").value = v.kind;
    byId("f-category").value = "";
    if (v.category) { var o = el("option", "", v.category); o.value = v.category; byId("f-category").appendChild(o); byId("f-category").value = v.category; }
    byId("f-label").value = v.label || "";
    byId("f-number").value = v.number || "";
    byId("f-premises").value = v.premises || "";
    byId("f-region").value = v.region || "";
    byId("f-authority").value = v.authority || "";
    byId("f-issued").value = v.issuedOn || "";
    byId("f-expires").value = v.expiresOn || "";
    byId("f-filed").value = v.filedOn || "";
    byId("f-noexpiry").checked = !!v.noExpiry;
    byId("f-validity").value = v.validityMonths == null ? "" : v.validityMonths;
    byId("f-lead").value = v.leadDays == null ? "" : v.leadDays;
    byId("f-grace").value = v.graceDays == null ? "" : v.graceDays;
    // minor units back to a typed amount with integer arithmetic only
    byId("f-fee").value = v.feeMinor ? Math.floor(v.feeMinor / 100) + "." + String(v.feeMinor % 100).padStart(2, "0") : "";
    byId("f-custom").value = (v.customItems || []).join("\n");
    byId("f-notes").value = v.notes || "";
    clear(byId("f-sources"));
    (v.sources || []).forEach(sourceRow);
    byId("f-delete").hidden = !l;
    describeKind();
    showTab("edit");
  }

  function readForm() {
    var sources = [];
    byId("f-sources").querySelectorAll(".source-row").forEach(function (r) {
      var inputs = r.querySelectorAll("input");
      if (!inputs[0].value.trim() && !inputs[1].value.trim() && !inputs[2].value) return;
      sources.push({ company: inputs[0].value, products: inputs[1].value, validUntil: inputs[2].value });
    });
    return {
      id: editing ? editing.id : "",
      kind: byId("f-kind").value,
      category: byId("f-category").value,
      label: byId("f-label").value,
      number: byId("f-number").value,
      premises: byId("f-premises").value,
      region: byId("f-region").value,
      authority: byId("f-authority").value,
      issuedOn: byId("f-issued").value,
      expiresOn: byId("f-expires").value,
      filedOn: byId("f-filed").value,
      noExpiry: byId("f-noexpiry").checked,
      validityMonths: numOrNull("f-validity"),
      leadDays: numOrNull("f-lead"),
      graceDays: numOrNull("f-grace"),
      fee: byId("f-fee").value,
      ticks: editing ? editing.ticks : [],
      customItems: byId("f-custom").value.split("\n"),
      sources: sources,
      notes: byId("f-notes").value
    };
  }

  /* ---------- reminders ---------- */

  function drawReminders() {
    var list = byId("rems");
    clear(list);
    (board.upcoming || []).forEach(function (r) {
      var li = el("li", r.level);
      li.appendChild(el("span", "when", r.date));
      var what = el("span");
      what.appendChild(el("span", "what", r.title + (r.premises ? " — " + r.premises : "")));
      what.appendChild(el("span", "stage", r.stage));
      li.appendChild(what);
      list.appendChild(li);
    });
    byId("rems-empty").hidden = (board.upcoming || []).length > 0;
    byId("rem-ics").href = "/api/reminders.ics" + query({ asOf: asOf(), days: byId("rem-days").value === "365" ? 400 : byId("rem-days").value });
  }

  /* ---------- settings ---------- */

  function seasonRow(s) {
    var row = el("div", "season-row");
    function input(value, ph, label) {
      var i = el("input"); i.type = "text"; i.value = value || ""; i.placeholder = ph; i.setAttribute("aria-label", label);
      row.appendChild(i); return i;
    }
    input(s.name, "Season name", "Season name");
    var j = el("select"); j.setAttribute("aria-label", "Jurisdiction");
    ["IN", "PH"].forEach(function (c) { var o = el("option", "", c); o.value = c; j.appendChild(o); });
    j.value = s.jurisdiction || "IN";
    row.appendChild(j);
    input(s.from, "MM-DD", "Opens (MM-DD)");
    input(s.to, "MM-DD", "Closes (MM-DD)");
    var del = el("button", "mini danger", "Remove"); del.type = "button";
    del.addEventListener("click", function () { row.remove(); });
    row.appendChild(del);
    byId("s-seasons").appendChild(row);
  }

  function fillSettings() {
    byId("s-name").value = state.business.name || "";
    byId("s-address").value = state.business.address || "";
    byId("s-tiers").value = (state.tiers || []).join(", ");
    clear(byId("s-seasons"));
    (state.seasons || []).forEach(seasonRow);
    byId("s-paths").textContent = state.dataFile + "\n" + state.docsDir;
  }

  /* ---------- wiring ---------- */

  document.querySelectorAll("[data-tab]").forEach(function (b) {
    b.addEventListener("click", function () { showTab(b.getAttribute("data-tab")); });
  });
  byId("asof").addEventListener("change", loadBoard);
  byId("rem-days").addEventListener("change", loadBoard);
  byId("detail-pick").addEventListener("change", function () { selected = byId("detail-pick").value; drawDetail(); });
  byId("f-kind").addEventListener("change", describeKind);
  byId("f-category").addEventListener("change", describeKind);
  byId("f-add-source").addEventListener("click", function () { sourceRow({}); });
  byId("f-new").addEventListener("click", function () { openEditor(null); });
  byId("f-delete").addEventListener("click", function () {
    if (!editing || !window.confirm("Delete this licence and its attached scans?")) return;
    api("DELETE", "/api/licence" + query({ id: editing.id })).then(function () {
      flash("Licence deleted.", "ok"); editing = null; showTab("board"); return loadAll();
    }).catch(fail);
  });
  byId("edit-form").addEventListener("submit", function (e) {
    e.preventDefault();
    api("PUT", "/api/licence", readForm()).then(function (saved) {
      flash("Saved.", "ok");
      editing = saved;
      selected = saved.id;
      byId("f-delete").hidden = false;
      byId("edit-title").textContent = "Edit licence";
      return loadAll();
    }).catch(fail);
  });
  byId("s-add-season").addEventListener("click", function () { seasonRow({}); });
  byId("settings-form").addEventListener("submit", function (e) {
    e.preventDefault();
    var tiers = byId("s-tiers").value.split(",").map(function (t) { return t.trim(); }).filter(Boolean).map(Number);
    if (tiers.some(function (t) { return !Number.isInteger(t); })) { flash("Reminder stages must be whole numbers of days.", "bad"); return; }
    var seasons = [];
    byId("s-seasons").querySelectorAll(".season-row").forEach(function (r) {
      var inputs = r.querySelectorAll("input");
      seasons.push({ name: inputs[0].value, jurisdiction: r.querySelector("select").value, from: inputs[1].value.trim(), to: inputs[2].value.trim() });
    });
    api("PUT", "/api/settings", { business: { name: byId("s-name").value, address: byId("s-address").value }, tiers: tiers, seasons: seasons })
      .then(function (s) { state = s; fillSettings(); flash("Settings saved.", "ok"); return loadBoard(); })
      .catch(fail);
  });

  loadAll();
})();
