// Embedded, local-only catalog views. File paths are data, never HTML.
const folderCache = new Map();
let expanded = new Set([""]);
let mode = 0, listing = 0, lookup = 0, duplicateRequest = 0, comparison = 0;
const parentOf = p => p.slice(0, Math.max(0, p.lastIndexOf("/")));
const baseName = p => p.slice(p.lastIndexOf("/") + 1);
const diskSerial = d => d.tags.find(t => t.startsWith("serial:"))?.slice(7) || "";

function el(tag, label, cls) {
  const n = document.createElement(tag);
  if (label !== undefined) n.textContent = label;
  if (cls) n.className = cls;
  return n;
}

function action(label, fn, cls = "plain") {
  const b = el("button", label, cls);
  b.type = "button";
  b.onclick = fn;
  return b;
}

function pager(offset, limit, more, go) {
  const bar = el("div", "", "pager");
  if (offset) bar.append(action("← Previous", () => go(offset - limit)));
  if (offset || more) bar.append(el("span", "Page " + (1 + offset / limit)));
  if (more) bar.append(action("Next →", () => go(offset + limit)));
  return bar;
}

function folders(d) {
  const key = d.id + "/" + d.latest_snapshot_id;
  if (!folderCache.has(key)) {
    const task = api("/api/drives/" + encodeURIComponent(d.id) + "/folders").then(rows => {
      const tree = new Map(rows.map(f => [f.path, { ...f, children: [] }]));
      for (const f of tree.values()) if (f.path) tree.get(parentOf(f.path))?.children.push(f);
      for (const f of tree.values()) f.children.sort((a,b) => a.path.localeCompare(b.path, undefined, {numeric:true}));
      return tree;
    }).catch(e => { folderCache.delete(key); throw e; });
    folderCache.set(key, task);
  }
  return folderCache.get(key);
}

async function loadEntries(path = "", offset = 0) {
  const d = state.selectedDrive, req = ++listing;
  const body = $("#entry-results"), pane = $("#folder-tree"), map = $("#space-map");
  state.currentPath = path;
  renderBreadcrumbs(path);
  pane.hidden = mode !== 1;
  map.hidden = mode !== 2;
  $("#explorer").classList.toggle("split", mode === 1);
  $("#folder-summary").textContent = "Loading…";
  body.replaceChildren();
  $("#file-pages").replaceChildren();
  map.replaceChildren();
  try {
    if (!d.latest_snapshot_id) throw Error("No completed snapshot yet.");
    const [tree, entries] = await Promise.all([folders(d), api("/api/drives/" + encodeURIComponent(d.id) +
      "/entries?" + new URLSearchParams({path, limit:251, offset, snapshot:d.latest_snapshot_id}))]);
    if (req !== listing) return;
    const here = tree.get(path);
    if (!here) throw Error("Folder unavailable. Refresh the catalog.");
    $("#folder-summary").textContent = `${here.files.toLocaleString()} files · ${formatBytes(here.bytes)} including subfolders`;
    for (let p = path; p; p = parentOf(p)) expanded.add(parentOf(p));
    if (!offset) expanded.add(path);
    if (mode === 1) drawTree(tree);
    if (mode === 2) drawMap(here);
    for (const entry of entries.slice(0,250)) {
      const dir = entry.kind === "directory";
      const row = el("tr"), name = el("td");
      const open = () => dir ? loadEntries(entry.path) : showCopies(entry);
      name.append(action(fileIcon(entry.kind,entry.extension) + "  " + entry.name, open, "plain file-name"));
      row.className = "clickable";
      row.onclick = e => { if (!e.target.closest("button")) open(); };
      const size = dir ? tree.get(entry.path)?.bytes : entry.size;
      const hash = el("td", entry.hash || "—", "hash-cell");
      hash.title = entry.hash || "";
      row.append(name, el("td",entry.kind), el("td",size == null ? "—" : formatBytes(size)), el("td",formatDate(entry.modified_at)), hash);
      body.append(row);
    }
    if (!entries.length) {
      const tr = el("tr"), td = el("td","Empty folder");
      td.colSpan = 5;
      tr.append(td);
      body.append(tr);
    }
    $("#file-pages").replaceChildren(pager(offset,250,entries.length > 250, n => loadEntries(path,n)));
  } catch (e) {
    if (req === listing) { pane.replaceChildren(); $("#folder-summary").textContent = e.message; }
  }
}

function drawTree(tree) {
  const pane = $("#folder-tree"), top = pane.scrollTop;
  const frag = document.createDocumentFragment();
  function visit(f,depth) {
    const row = el("div","","branch");
    row.style.paddingLeft = Math.min(depth * 13, 65) + "px";
    const open = expanded.has(f.path);
    const toggle = action(open ? "▾" : "▸", () => {
      if (open) expanded.delete(f.path); else expanded.add(f.path);
      drawTree(tree);
    });
    toggle.disabled = !f.children.length;
    toggle.setAttribute("aria-label","Toggle " + (f.path || "root"));
    toggle.setAttribute("aria-expanded",open);
    const name = action(baseName(f.path) || state.selectedDrive.name, () => loadEntries(f.path));
    name.title = f.path || state.selectedDrive.name;
    if (f.path === state.currentPath) row.classList.add("current");
    row.append(toggle,name,el("small",formatBytes(f.bytes)));
    frag.append(row);
    if (open) for (const child of f.children) visit(child,depth+1);
  }
  visit(tree.get(""),0);
  pane.replaceChildren(frag);
  pane.scrollTop = top;
}

// Binary area partition. Keep tiny leaves accessible in the list below.
function drawMap(here) {
  const pane = $("#space-map");
  const items = here.children.filter(f => f.bytes > 0);
  if (here.direct_bytes) items.push({bytes:here.direct_bytes, files:here.direct_files});
  items.sort((a,b) => b.bytes - a.bytes);
  if (!items.length) { pane.append(el("p","No non-empty files here.")); return; }
  const canvas = el("div","","tiles"), legend = el("p","","map-caption");
  const caption = "Area by size · Select a folder to zoom in. Use the path above to zoom out.";
  legend.textContent = caption;
  if (items.length > 80) {
    const tail = items.splice(79);
    items.push({label:tail.length + " smaller folders",bytes:tail.reduce((n,f) => n+f.bytes,0)});
  }
  function place(entries,sum,x,y,w,h) {
    if (entries.length === 1) {
      const f = entries[0];
      const label = f.label || (f.path ? baseName(f.path) : "Files here");
      const tile = action("", () => f.path ? loadEntries(f.path) : $("#entry-results").scrollIntoView(), "tile");
      const description = label + " · " + formatBytes(f.bytes) + " · " + (100*f.bytes/here.bytes).toFixed(1) + "%";
      tile.title = description;
      tile.setAttribute("aria-label", description);
      tile.onfocus = tile.onmouseenter = () => legend.textContent = description;
      tile.onblur = tile.onmouseleave = () => legend.textContent = caption;
      Object.assign(tile.style,{left:x+"%", top:y+"%", width:w+"%", height:h+"%"});
      if (w > 5 && h > 8) tile.append(el("strong",label),el("span",formatBytes(f.bytes)));
      canvas.append(tile);
      return;
    }
    let i = 1, left = entries[0].bytes;
    while (i < entries.length-1 && left + entries[i].bytes/2 < sum/2) left += entries[i++].bytes;
    const split = w*2 >= h, dx = split ? w*left/sum : 0, dy = split ? 0 : h*left/sum;
    place(entries.slice(0,i),left,x,y,split?dx:w,split?h:dy);
    place(entries.slice(i),sum-left,x+dx,y+dy,w-dx,h-dy);
  }
  place(items,here.bytes,0,0,100,100);
  const key = el("div","","map-key");
  pane.append(canvas,key,legend);
  // Some folders can be smaller than a single pixel at this zoom.
  for (const [i,item] of items.slice(0,6).entries()) {
    const tile = canvas.children[i];
    const label = item.label || (item.path ? baseName(item.path) : "Files here");
    const shortcut = action(label + " · " + formatBytes(item.bytes), () => tile.click());
    shortcut.style.setProperty("--swatch",getComputedStyle(tile).backgroundColor);
    key.append(shortcut);
  }
}

function driveOptions(select,empty) {
  const prev = select.value;
  const choices = state.drives.filter(d => d.latest_snapshot_id);
  select.replaceChildren(...choices.map(d => new Option(d.name + (d.tags.includes("retired") ? " · retired" : ""),d.id)));
  if (empty) select.prepend(new Option(empty,""));
  if (empty || choices.some(d => d.id === prev)) select.value = prev;
}

async function showCopies(entry,offset = 0) {
  const req = ++lookup, dialog = $("#copies-dialog"), box = $("#locations");
  if (!dialog.open) dialog.showModal();
  box.replaceChildren(el("h3",entry.name || entry.example),el("code",entry.hash || "No fingerprint"));
  if (!/^sha256:[a-f0-9]{64}$/.test(entry.hash)) {
    box.append(el("p","A full SHA-256 scan is required to identify copies.")); return;
  }
  try {
    const rows = await api("/api/copies?" + new URLSearchParams({hash:entry.hash,size:entry.size,offset}));
    if (req !== lookup) return;
    const total = rows[0]?.total || 0;
    box.append(el("p",`${total} active paths · ${formatBytes(entry.size)} each`,"subtle"));
    for (const f of rows) {
      const row = el("div","","location-row");
      row.append(el("strong",f.drive_name + " · " + (f.medium || "serial unknown") + (f.errors ? " · scan errors" : "")),
        action(f.path,() => {dialog.close(); openDrive(f.drive_id,parentOf(f.path));}));
      box.append(row);
    }
    box.append(pager(offset,80,offset+80<total,n => showCopies(entry,n)));
  } catch (e) { box.append(el("p",e.message)); }
}

function initDuplicates() {
  driveOptions($("#dup-drive"),"All active catalogs");
  loadDuplicates();
}

async function loadDuplicates(offset=0) {
  const req = ++duplicateRequest, list = $("#duplicate-list"), scope = $("#dup-scope").value;
  $("#dup-drive").disabled = scope === "across";
  if (scope === "across") $("#dup-drive").value = "";
  const drive = scope === "across" ? "" : $("#dup-drive").value;
  list.textContent = "Checking full hashes…";
  try {
    const groups = await api("/api/copies?" + new URLSearchParams({scope,drive,offset}));
    if (req !== duplicateRequest) return;
    const total = groups[0]?.total || 0;
    $("#dup-count").textContent = total.toLocaleString() + " groups · largest files first";
    list.replaceChildren();
    if (!total) list.append(el("p","No matching full SHA-256 groups."));
    for (const g of groups) {
      const row = action("",() => showCopies(g),"group-row");
      const name = el("div");
      name.append(el("strong",g.example),el("code",g.hash.slice(7,25)+"…"));
      row.append(name,el("span",formatBytes(g.size)),el("span",g.copies+" paths"),
        el("span",g.media + (g.known === g.media ? (g.media === 1 ? " disk" : " disks") : " media*")),el("span","→"));
      list.append(row);
    }
    list.append(pager(offset,40,offset+40<total, n => loadDuplicates(n)));
  } catch (e) { if (req === duplicateRequest) list.textContent = e.message; }
}

function initComparison(first, path = "") {
  comparison++;
  $("#report").replaceChildren();
  const roots = $("#roots");
  roots.replaceChildren();
  const choices = state.drives.filter(d => d.latest_snapshot_id && !d.tags.includes("retired"));
  $("#compare-hint").textContent = choices.length === 1
    ? "One active catalog. Choose two different folders within it."
    : "Leave a folder blank to include the entire catalog.";
  for (const [side,label] of [["left","Source"],["right","Backup"]]) {
    const node = el("div"), drive = el("select");
    const group = el("label",label + " catalog");
    drive.id = side;
    driveOptions(drive);
    const initial = first || choices[0]?.id;
    drive.value = (side === "left" ? initial : choices.find(d => d.id !== initial)?.id || initial) || "";
    group.append(drive);
    node.append(group);
    roots.append(node);
    const picker = folderPicker(node,side,side === "left" ? path : "");
    drive.onchange = () => {picker.input.value = ""; picker.refresh();};
    picker.refresh();
  }
}

function clearReport() {
  comparison++;
  $("#report").replaceChildren();
}

// A searchable list with wrapping paths. Keep the exact catalog spelling,
// including spaces, when selecting a path or swapping the sides.
function folderPicker(node, side, value) {
  const drive = node.querySelector("select");
  const field = el("div","","folder-field");
  const label = el("label","Folder");
  const input = el("input");
  const list = el("div","","folder-options");
  const trigger = action("", () => {
    if (!list.hidden) { close(); return; }
    input.focus();
    show("");
  }, "folder-trigger");
  trigger.setAttribute("aria-label","Browse " + side + " folders");
  trigger.tabIndex = -1;
  input.id = label.htmlFor = side+"-path";
  input.placeholder = "Entire catalog";
  input.value = value;
  input.autocomplete = "off";
  input.setAttribute("role","combobox");
  input.setAttribute("aria-autocomplete","list");
  list.id = side+"-list";
  list.setAttribute("role","listbox");
  input.setAttribute("aria-controls",list.id);
  field.append(input,trigger,list);
  node.append(label,field);
  let paths = [], selected = -1, revision = 0;

  function close() {
    list.hidden = true;
    input.removeAttribute("aria-activedescendant");
    input.setAttribute("aria-expanded","false");
    selected = -1;
  }

  function choose(path) {
    input.value = path;
    input.title = path;
    input.focus();
    close();
    clearReport();
  }

  function show(query) {
    close();
    const needle = query.toLowerCase();
    const options = [];
    for (const path of paths) {
      if (!path.toLowerCase().includes(needle)) continue;
      const option = el("div",path || "Entire catalog","folder-option");
      option.setAttribute("role","option");
      option.id = list.id + "-" + options.length;
      option.onclick = () => choose(path);
      options.push(option);
      if (options.length === 150) break;
    }
    list.replaceChildren(...options);
    if (!options.length) list.append(el("p","No matching folder","subtle"));
    list.hidden = false;
    list.scrollTop = 0;
    input.setAttribute("aria-expanded","true");
  }

  async function refresh() {
    const rev = ++revision;
    const d = state.drives.find(item => item.id === drive.value);
    close();
    clearReport();
    paths = [];
    input.title = input.value;
    input.disabled = trigger.disabled = !d;
    if (!d) return;
    try {
      const tree = await folders(d);
      if (rev !== revision) return;
      paths = [...tree.keys()].sort();
      if (!list.hidden) show(input.value);
    } catch (e) { showToast(e.message); }
  }
  drive.addEventListener("refresh-folders",refresh);
  field.onfocusout = e => { if (!field.contains(e.relatedTarget)) close(); };
  list.onmousedown = trigger.onmousedown = e => e.preventDefault();
  input.onclick = () => show(input.value);
  input.oninput = () => {clearReport(); input.title = input.value; show(input.value);};
  input.onkeydown = e => {
    if (e.key === "Escape") { close(); return; }
    if (e.key === "Enter") {
      if (selected >= 0) {e.preventDefault();list.children[selected].click();}
      else close();
      return;
    }
    if (e.key !== "ArrowUp" && e.key !== "ArrowDown") return;
    e.preventDefault();
    if (list.hidden) show(input.value);
    const options = list.querySelectorAll(".folder-option");
    if (!options.length) return;
    if (selected >= 0) options[selected].setAttribute("aria-selected","false");
    selected = Math.max(0, Math.min(options.length-1, selected + (e.key === "ArrowDown" ? 1 : -1)));
    const option = options[selected];
    option.setAttribute("aria-selected","true");
    input.setAttribute("aria-activedescendant",option.id);
    option.scrollIntoView({block:"nearest",behavior:"instant"});
  };
  return {input,refresh};
}

const categories = {missing:"Source only", extra:"Backup only", changed:"Changed", unknown:"Unverified", equal:"Equal files", folder:"Shared folders"};

async function compareFolders(focus="",filter="",offset=0) {
  const req = ++comparison, box = $("#report");
  const left = $("#left").value, right = $("#right").value;
  const from = $("#left-path").value, to = $("#right-path").value;
  if (!left || !right || (left === right && from === to)) {
    box.textContent = "Choose two distinct catalog roots or folders."; return;
  }
  box.textContent = "Comparing catalog entries…";
  try {
    const r = await api("/api/compare?" + new URLSearchParams({left,right,from,to,focus,filter,offset}));
    if (req !== comparison) return;
    const counts = r.counts;
    const diffs = ["missing","extra","changed","unknown"];
    const mismatch = diffs.some(k => counts[k]);
    const note = r.errors ? `${r.errors} scan errors · comparison incomplete` :
      mismatch ? "Differences to review" : counts.equal ? "All listed files match" : "No files to verify";
    box.replaceChildren(el("p",`Snapshot #${r.left}  ⇄  #${r.right}`,"eyebrow"),el("h2",note));
    const tools = el("div","","tools");
    tools.append(action("All folders",() => compareFolders()));
    if (focus) tools.append(action("↑ "+focus,() => compareFolders(parentOf(focus))));
    box.append(tools);
    const keys = el("div","","legend");
    for (const [key,name] of Object.entries(categories)) {
      const chip = action(name+" · "+(counts[key] || 0).toLocaleString(),
        () => compareFolders(focus,filter === key ? "" : key),"key "+key);
      chip.disabled = !diffs.includes(key);
      if (filter === key) chip.setAttribute("aria-pressed","true");
      keys.append(chip);
    }
    box.append(keys);
    const rows = Object.entries(r.groups);
    const different = c => diffs.reduce((n,k) => n + (c[k]||0),0);
    rows.sort((a,b) => different(b[1])-different(a[1]) || a[0].localeCompare(b[0]));
    const graph = el("div","","comparison-bars");
    let end = 0;
    function more() {
      const page = rows.slice(end,end+60);
      end += page.length;
      for (const [name,c] of page) {
        const row = action("",() => compareFolders([focus,name].filter(Boolean).join("/")),"bar-row");
        row.disabled = !name || Object.values(c).reduce((a,b) => a+b,0) === 1 && !c.folder;
        const bar = el("span","","bar");
        row.title = Object.entries(categories).map(([k,v]) => v+" "+(c[k]||0)).join(" · ");
        for (const k of Object.keys(categories)) if (c[k]) {
          const segment = el("span","",k);
          segment.style.flexGrow = c[k];
          bar.append(segment);
        }
        row.append(el("strong",name || "Files here"),bar,el("span",different(c)+" to review"));
        graph.append(row);
      }
      if (end<rows.length) graph.append(action("More folders",e => {e.target.remove();more();}));
    }
    more();
    box.append(graph,el("h3",(filter ? categories[filter] : "All differences")+" · "+r.total.toLocaleString()));
    for (const d of r.differences) {
      const row = el("div","","difference");
      row.append(el("span",categories[d.status],"key "+d.status),el("code",d.path));
      if (d.elsewhere) row.querySelector("code").append(el("small","Same bytes on other side at " + d.elsewhere));
      for (const [side,hash] of [["Source",d.left],["Backup",d.right]]) {
        if (!hash) continue;
        const entry = {name:baseName(d.path),hash,size:side === "Source" ? d.left_size : d.right_size};
        row.append(action(side+" copies",() => showCopies(entry)));
      }
      box.append(row);
    }
    box.append(pager(offset,80,offset+80<r.total,n => compareFolders(focus,filter,n)));
  } catch (e) { if (req === comparison) box.textContent = e.message; }
}

function bindExplorer() {
  $$("#modes button").forEach((button,i) => button.onclick = () => {
    mode = i;
    $$("#modes button").forEach(b => b.setAttribute("aria-pressed",b === button));
    loadEntries(state.currentPath);
  });
  $("#compare-here").onclick = () => {
    showView("compare",state.selectedDrive.id,state.currentPath);
  };
  $("#compare-form").onsubmit = e => { e.preventDefault(); compareFolders(); };
  $("#swap").onclick = () => {
    for (const suffix of ["","-path"]) {
      const a = $("#left"+suffix), b = $("#right"+suffix);
      [a.value,b.value] = [b.value,a.value];
    }
    for (const id of ["#left","#right"]) $(id).dispatchEvent(new Event("refresh-folders"));
  };
  $("#dup-scope").onchange = $("#dup-drive").onchange = () => loadDuplicates();
  $$("[data-dismiss]").forEach(b => b.onclick = () => b.closest("dialog").close());
  $("#edit-medium").onclick = () => {
    $("#serial").value = diskSerial(state.selectedDrive);
    $("#retired").checked = state.selectedDrive.tags.includes("retired");
    $("#medium-dialog").showModal();
  };
  $("#medium-form").onsubmit = async e => {
    e.preventDefault();
    const drive = state.selectedDrive;
    const tags = drive.tags.filter(t => !t.startsWith("serial:") && t !== "retired");
    const serial = $("#serial").value.trim();
    if (serial) tags.push("serial:" + serial);
    if ($("#retired").checked) tags.push("retired");
    try {
      await api("/api/drives/" + encodeURIComponent(drive.id),{method:"PATCH",headers:{"Content-Type":"application/json"},body:JSON.stringify({tags})});
      $("#medium-dialog").close();
      await loadLibrary();
      openDrive(drive.id,state.currentPath);
    } catch (err) { showToast(err.message); }
  };
}
