(() => {
  'use strict';
  const $ = (id) => document.getElementById(id);

  // Drawer
  const menuBtn = $('menuBtn'), closeDrawer = $('closeDrawer'), drawer = $('drawer'), overlay = $('overlay');
  const netDot = $('netDot'), netStatus = $('netStatus');

  function setDrawer(open) {
    drawer.classList.toggle('open', open);
    overlay.classList.toggle('open', open);
    drawer.setAttribute('aria-hidden', open ? 'false' : 'true');
    menuBtn.setAttribute('aria-expanded', open ? 'true' : 'false');
  }
  menuBtn.addEventListener('click', () => setDrawer(true));
  closeDrawer.addEventListener('click', () => setDrawer(false));
  overlay.addEventListener('click', () => setDrawer(false));
  drawer.querySelectorAll('.menu-item[data-view]').forEach((btn) => {
    btn.addEventListener('click', () => { switchView(btn.dataset.view); setDrawer(false); });
  });

  function switchView(name) {
    document.querySelectorAll('.view').forEach((v) => {
      // keep preview as part of scan; toggle separately
      if (v.id === 'view-preview') return;
      v.classList.toggle('active', v.id === 'view-' + name);
    });
    drawer.querySelectorAll('.menu-item[data-view]').forEach((b) => {
      b.classList.toggle('active', b.dataset.view === name);
    });
    if (name === 'scan') startCamera(); else stopCamera();
    if (name === 'projects') loadProjects();
    if (name === 'inventory') { loadProjects(); loadItems(); }
  }

  // Camera
  const video = $('video'), cameraFallback = $('cameraFallback');
  const shootBtn = $('shootBtn'), flipBtn = $('flipBtn'), fileInput = $('fileInput'), galleryInput = $('galleryInput');
  const previewImg = $('previewImg'), ocrStatus = $('ocrStatus'), ocrText = $('ocrText');
  const retakeBtn = $('retakeBtn'), engineSelect = $('engineSelect'), modelField = $('modelField');
  const modelSelect = $('modelSelect'), modelLabel = $('modelLabel'), rerunBtn = $('rerunBtn');
  const previewView = $('view-preview');

  let stream = null, facingMode = 'environment', currentBlob = null, ocrToken = 0;
  let projects = [], items = [];
  let itemPhotoBase64 = null;
  let editingItemId = null;
  let projectPhotoBase64 = null;

  async function startCamera() {
    if (stream) return;
    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) { showFallback(); return; }
    try {
      stream = await navigator.mediaDevices.getUserMedia({ video: { facingMode, width: { ideal: 1280 }, height: { ideal: 720 } }, audio: false });
      video.srcObject = stream; video.classList.remove('hidden'); cameraFallback.classList.add('hidden');
    } catch (e) { stream = null; showFallback(); }
  }
  function showFallback() { video.classList.add('hidden'); cameraFallback.classList.remove('hidden'); }
  function stopCamera() { if (stream) { stream.getTracks().forEach((t) => t.stop()); stream = null; } video.srcObject = null; }
  function capture() {
    if (!stream || !video.videoWidth) return;
    const vw = video.videoWidth, vh = video.videoHeight, max = 1600;
    const scale = Math.min(1, max / Math.max(vw, vh));
    const canvas = document.createElement('canvas');
    canvas.width = Math.round(vw * scale); canvas.height = Math.round(vh * scale);
    canvas.getContext('2d').drawImage(video, 0, 0, canvas.width, canvas.height);
    canvas.toBlob((blob) => { if (blob) showPreview(blob); }, 'image/jpeg', 0.85);
  }
  shootBtn.addEventListener('click', capture);
  flipBtn.addEventListener('click', async () => { facingMode = facingMode === 'environment' ? 'user' : 'environment'; stopCamera(); await startCamera(); });
  function handleFile(input) { input.addEventListener('change', () => { const f = input.files && input.files[0]; if (f) showPreview(f); input.value = ''; }); }
  handleFile(fileInput); handleFile(galleryInput);

  function showPreview(blob) {
    stopCamera();
    currentBlob = blob;
    previewImg.src = URL.createObjectURL(blob);
    ocrText.value = '';
    ocrStatus.textContent = '';
    previewView.classList.remove('hidden');
    previewView.classList.add('active');
    runOCR(blob);
  }
  retakeBtn.addEventListener('click', () => {
    ocrToken++;
    currentBlob = null;
    previewView.classList.add('hidden');
    previewView.classList.remove('active');
    switchView('scan');
  });

  // OCR engines
  let engine = localStorage.getItem('ocr_engine') || 'gemini';
  let selectedModel = localStorage.getItem('ocr_model') || '';
  let orSelectedModel = localStorage.getItem('ocr_or_model') || '';
  let serverModels = [], openrouterModels = [], geminiConfigured = false, openrouterConfigured = false;
  engineSelect.value = engine;
  toggleModelField();
  function toggleModelField() { modelField.classList.toggle('hidden', engine === 'tesseract'); }

  async function loadGeminiModels() {
    try { const res = await fetch('/api/ocr/models'); if (!res.ok) throw new Error(); const d = await res.json(); geminiConfigured = !!d.configured; serverModels = d.models || []; }
    catch (e) { geminiConfigured = false; serverModels = []; }
  }
  async function loadOpenRouterModels() {
    try { const res = await fetch('/api/ocr/openrouter/models'); if (!res.ok) throw new Error(); const d = await res.json(); openrouterConfigured = !!d.configured; openrouterModels = d.models || []; }
    catch (e) { openrouterConfigured = false; openrouterModels = []; }
  }
  function populateModelSelect() {
    modelSelect.textContent = '';
    if (engine === 'gemini') {
      modelLabel.textContent = 'Model Gemini';
      if (!geminiConfigured) { const o = document.createElement('option'); o.textContent = 'GEMINI_API_KEY belum diset'; modelSelect.appendChild(o); modelSelect.disabled = true; return; }
      modelSelect.disabled = false;
      serverModels.forEach((m) => { const o = document.createElement('option'); o.value = m; o.textContent = m; modelSelect.appendChild(o); });
      if (selectedModel && serverModels.includes(selectedModel)) modelSelect.value = selectedModel;
      else { selectedModel = serverModels[0] || ''; modelSelect.value = selectedModel; }
      if (selectedModel) localStorage.setItem('ocr_model', selectedModel);
    } else if (engine === 'openrouter') {
      modelLabel.textContent = 'Model OpenRouter';
      if (!openrouterConfigured) { const o = document.createElement('option'); o.textContent = 'OPENROUTER_API_KEY belum diset'; modelSelect.appendChild(o); modelSelect.disabled = true; return; }
      modelSelect.disabled = false;
      openrouterModels.forEach((m) => { const o = document.createElement('option'); o.value = m; o.textContent = m; modelSelect.appendChild(o); });
      if (orSelectedModel && openrouterModels.includes(orSelectedModel)) modelSelect.value = orSelectedModel;
      else { orSelectedModel = openrouterModels[0] || ''; modelSelect.value = orSelectedModel; }
      if (orSelectedModel) localStorage.setItem('ocr_or_model', orSelectedModel);
    }
  }
  engineSelect.addEventListener('change', async () => {
    engine = engineSelect.value; localStorage.setItem('ocr_engine', engine); toggleModelField();
    if (engine === 'gemini' && !serverModels.length) await loadGeminiModels();
    if (engine === 'openrouter' && !openrouterModels.length) await loadOpenRouterModels();
    populateModelSelect();
  });
  modelSelect.addEventListener('change', () => {
    if (engine === 'gemini') { selectedModel = modelSelect.value; if (selectedModel) localStorage.setItem('ocr_model', selectedModel); }
    else if (engine === 'openrouter') { orSelectedModel = modelSelect.value; if (orSelectedModel) localStorage.setItem('ocr_or_model', orSelectedModel); }
  });
  rerunBtn.addEventListener('click', () => { if (currentBlob) runOCR(currentBlob); });

  function blobToBase64(blob) { return new Promise((resolve, reject) => {
    const r = new FileReader(); r.onload = () => { const s = String(r.result || ''); resolve(s.includes(',') ? s.slice(s.indexOf(',') + 1) : s); };
    r.onerror = () => reject(new Error('gagal membaca foto')); r.readAsDataURL(blob);
  }); }

  async function runOCR(blob) {
    const token = ++ocrToken;
    if (engine === 'tesseract') { await runTesseract(blob, token); }
    else if (engine === 'openrouter') { await runOpenRouter(blob, token); }
    else { await runGemini(blob, token); }
  }
  async function runGemini(blob, token) {
    if (!navigator.onLine) { ocrStatus.textContent = 'Offline: Gemini butuh koneksi.'; return; }
    if (!geminiConfigured) { ocrStatus.textContent = 'Gemini belum siap.'; return; }
    const model = modelSelect.value || selectedModel; if (!model) { ocrStatus.textContent = 'Pilih model.'; return; }
    ocrStatus.textContent = 'Mengirim foto...';
    try {
      const b64 = await blobToBase64(blob); if (token !== ocrToken) return;
      const res = await fetch('/api/ocr/scan', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ model, mime_type: blob.type || 'image/jpeg', image_base64: b64 }) });
      const data = await res.json().catch(() => ({})); if (!res.ok) throw new Error(data.error || 'HTTP ' + res.status);
      if (token !== ocrToken) return;
      const text = (data.text || '').trim(); ocrText.value = text; ocrStatus.textContent = text ? 'Selesai.' : 'Tidak terbaca.';
    } catch (e) { if (token !== ocrToken) return; ocrStatus.textContent = 'Gagal: ' + (e.message || ''); }
  }
  async function runOpenRouter(blob, token) {
    if (!navigator.onLine) { ocrStatus.textContent = 'Offline: OpenRouter butuh koneksi.'; return; }
    if (!openrouterConfigured) { ocrStatus.textContent = 'OpenRouter belum siap.'; return; }
    const model = modelSelect.value || orSelectedModel; if (!model) { ocrStatus.textContent = 'Pilih model.'; return; }
    ocrStatus.textContent = 'Mengirim foto...';
    try {
      const b64 = await blobToBase64(blob); if (token !== ocrToken) return;
      const res = await fetch('/api/ocr/openrouter/scan', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ model, mime_type: blob.type || 'image/jpeg', image_base64: b64 }) });
      const data = await res.json().catch(() => ({})); if (!res.ok) throw new Error(data.error || 'HTTP ' + res.status);
      if (token !== ocrToken) return;
      const text = (data.text || '').trim(); ocrText.value = text; ocrStatus.textContent = text ? 'Selesai.' : 'Tidak terbaca.';
    } catch (e) { if (token !== ocrToken) return; ocrStatus.textContent = 'Gagal: ' + (e.message || ''); }
  }
  async function runTesseract(blob, token) {
    if (!navigator.onLine) { ocrStatus.textContent = 'Offline: Tesseract butuh koneksi.'; return; }
    ocrStatus.textContent = 'Membaca teks...';
    try {
      if (!window.Tesseract) {
        await new Promise((resolve, reject) => { const s = document.createElement('script'); s.src = 'https://cdn.jsdelivr.net/npm/tesseract.js@5/dist/tesseract.min.js'; s.onload = resolve; s.onerror = reject; document.head.appendChild(s); });
      }
      const T = window.Tesseract;
      const worker = await T.createWorker('ind+eng', 1, { logger: (m) => { if (token !== ocrToken) return; if (m.status === 'recognizing text') ocrStatus.textContent = 'Membaca... ' + Math.round((m.progress || 0) * 100) + '%'; } });
      const { data } = await worker.recognize(blob); await worker.terminate();
      if (token !== ocrToken) return;
      const text = (data.text || '').trim(); ocrText.value = text; ocrStatus.textContent = text ? 'Selesai.' : 'Tidak terbaca.';
    } catch (e) { if (token !== ocrToken) return; ocrStatus.textContent = 'Gagal: ' + (e && e.message ? e.message : ''); }
  }

  // Projects
  async function loadProjects() {
    try { const res = await fetch('/api/projects'); if (!res.ok) throw new Error(); projects = await res.json(); }
    catch (e) { projects = []; }
    renderProjects();
    renderProjectSelects();
  }
  function renderProjects() {
    const el = $('projectList'); if (!el) return;
    el.textContent = '';
    if (!projects.length) { const p = document.createElement('p'); p.className = 'empty'; p.textContent = 'Belum ada proyek.'; el.appendChild(p); return; }
    for (const p of projects) {
      const div = document.createElement('div'); div.className = 'history-item';
      if (p.photo_base64) {
        const img = document.createElement('img'); img.className = 'history-thumb';
        img.src = 'data:image/jpeg;base64,' + p.photo_base64; img.alt = p.name;
        img.style.maxHeight = '120px'; img.style.objectFit = 'cover';
        div.appendChild(img);
      }
      const meta = document.createElement('div'); meta.className = 'history-meta';
      const top = document.createElement('div'); top.className = 'history-top';
      const name = document.createElement('span'); name.className = 'history-time'; name.textContent = p.name; top.appendChild(name);
      meta.appendChild(top);
      if (p.description) { const d = document.createElement('p'); d.className = 'history-text'; d.textContent = p.description; meta.appendChild(d); }
      if (p.yolo_model) { const y = document.createElement('p'); y.className = 'history-text'; y.textContent = 'YOLO: ' + p.yolo_model; meta.appendChild(y); }
      if (p.firmware_url) {
        const a = document.createElement('a'); a.className = 'history-text'; a.href = p.firmware_url; a.target = '_blank'; a.rel = 'noopener'; a.textContent = 'Firmware: ' + p.firmware_url; meta.appendChild(a);
      }
      if (p.notes) { const n = document.createElement('p'); n.className = 'history-text'; n.textContent = p.notes; meta.appendChild(n); }
      const actions = document.createElement('div'); actions.className = 'row';
      const partsBtn = document.createElement('button'); partsBtn.className = 'btn btn-ghost'; partsBtn.textContent = 'Lihat Part';
      partsBtn.addEventListener('click', () => { $('invProjectFilter').value = String(p.id); switchView('inventory'); loadItems(); });
      actions.appendChild(partsBtn);
      const del = document.createElement('button'); del.className = 'btn btn-danger'; del.textContent = 'Hapus';
      del.addEventListener('click', async () => {
        if (!confirm('Hapus proyek "' + p.name + '"?')) return;
        try { const r = await fetch('/api/projects/' + p.id, { method: 'DELETE' }); if (!r.ok) throw new Error(); toast('Proyek dihapus'); await loadProjects(); await loadItems(); }
        catch (e) { toast('Gagal menghapus'); }
      });
      actions.appendChild(del); meta.appendChild(actions);
      div.appendChild(meta); el.appendChild(div);
    }
  }
  // Foto proyek -> base64
  $('projectPhotoInput').addEventListener('change', () => {
    const f = $('projectPhotoInput').files && $('projectPhotoInput').files[0];
    if (!f) { projectPhotoBase64 = null; $('projectPhotoPreview').style.display = 'none'; return; }
    const r = new FileReader();
    r.onload = () => {
      const s = String(r.result || '');
      projectPhotoBase64 = s.includes(',') ? s.slice(s.indexOf(',') + 1) : s;
      $('projectPhotoPreview').src = s;
      $('projectPhotoPreview').style.display = 'block';
    };
    r.readAsDataURL(f);
  });

  // OCR scan ke keterangan proyek
  $('projectOcrInput').addEventListener('change', async () => {
    const f = $('projectOcrInput').files && $('projectOcrInput').files[0];
    if (!f) return;
    $('projectOcrInput').value = '';
    try {
      const b64 = await new Promise((resolve, reject) => {
        const r = new FileReader(); r.onload = () => { const s = String(r.result || ''); resolve(s.includes(',') ? s.slice(s.indexOf(',') + 1) : s); };
        r.onerror = reject; r.readAsDataURL(f);
      });
      const model = (typeof modelSelect !== 'undefined' && modelSelect.value) || selectedModel || (serverModels && serverModels[0]) || '';
      const res = await fetch('/api/ocr/scan', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ model, mime_type: f.type || 'image/jpeg', image_base64: b64 }) });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || 'HTTP ' + res.status);
      const text = (data.text || '').trim();
      if (text) {
        const cur = $('projectNotes').value.trim();
        $('projectNotes').value = cur ? cur + '\n' + text : text;
        toast('Teks OCR dimasukkan ke keterangan');
      } else {
        toast('Teks tidak terbaca');
      }
    } catch (e) {
      toast('OCR gagal: ' + (e.message || ''));
    }
  });

  $('saveProjectBtn').addEventListener('click', async () => {
    const name = $('projectName').value.trim();
    if (!name) { $('projectErr').textContent = 'Nama proyek wajib.'; return; }
    $('projectErr').textContent = '';
    try {
      const res = await fetch('/api/projects', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({
        name,
        description: $('projectDesc').value.trim() || null,
        photo_base64: projectPhotoBase64,
        firmware_url: $('projectFirmware').value.trim() || null,
        yolo_model: $('projectYolo').value.trim() || null,
        notes: $('projectNotes').value.trim() || null,
      }) });
      const data = await res.json().catch(() => ({})); if (!res.ok) throw new Error(data.error || 'HTTP ' + res.status);
      toast('Proyek disimpan');
      $('projectName').value = ''; $('projectDesc').value = ''; $('projectFirmware').value = ''; $('projectYolo').value = ''; $('projectNotes').value = '';
      projectPhotoBase64 = null; $('projectPhotoPreview').style.display = 'none'; $('projectPhotoInput').value = '';
      await loadProjects();
    } catch (e) { $('projectErr').textContent = 'Gagal: ' + (e.message || ''); }
  });

  // Items
  async function loadItems() {
    const pid = $('invProjectFilter').value;
    const url = pid ? '/api/items?project_id=' + encodeURIComponent(pid) : '/api/items';
    try { const res = await fetch(url); if (!res.ok) throw new Error(); items = await res.json(); }
    catch (e) { items = []; }
    renderItems();
  }
  function renderItems() {
    const el = $('itemList'); if (!el) return;
    el.textContent = '';
    if (!items.length) { const p = document.createElement('p'); p.className = 'empty'; p.textContent = 'Belum ada item.'; el.appendChild(p); return; }
    for (const it of items) {
      const div = document.createElement('div'); div.className = 'history-item';
      if (it.photo_base64) {
        const img = document.createElement('img'); img.className = 'history-thumb';
        img.src = 'data:image/jpeg;base64,' + it.photo_base64; img.alt = it.name;
        img.style.maxHeight = '100px'; img.style.objectFit = 'cover';
        div.appendChild(img);
      }
      const meta = document.createElement('div'); meta.className = 'history-meta';
      const top = document.createElement('div'); top.className = 'history-top';
      const name = document.createElement('span'); name.className = 'history-time'; name.textContent = it.name; top.appendChild(name);
      const badge = document.createElement('span'); badge.className = 'badge ' + (it.status === 'validated' ? 'ok' : 'pending'); badge.textContent = it.status; top.appendChild(badge);
      meta.appendChild(top);
      const details = document.createElement('p'); details.className = 'history-text';
      details.textContent = [it.category, 'qty: ' + it.quantity + ' ' + (it.unit || ''), it.sku].filter(Boolean).join(' · ');
      meta.appendChild(details);
      if (it.notes) { const n = document.createElement('p'); n.className = 'history-text'; n.textContent = it.notes; meta.appendChild(n); }
      const actions = document.createElement('div'); actions.className = 'row';
      const edit = document.createElement('button'); edit.className = 'btn btn-ghost'; edit.textContent = 'Ubah';
      edit.addEventListener('click', () => {
        editingItemId = it.id;
        $('itemFormTitle').textContent = 'Ubah Item';
        $('saveItemBtn').textContent = 'Simpan Perubahan';
        $('itemName').value = it.name || '';
        $('itemCategory').value = it.category || '';
        $('itemQty').value = it.quantity != null ? it.quantity : 1;
        $('itemUnit').value = it.unit || '';
        $('itemSku').value = it.sku || '';
        $('itemStatus').value = it.status || 'draft';
        $('itemNotes').value = it.notes || '';
        itemPhotoBase64 = it.photo_base64 || null;
        if (it.photo_base64) { $('itemPhotoPreview').src = 'data:image/jpeg;base64,' + it.photo_base64; $('itemPhotoPreview').style.display = 'block'; }
        else { $('itemPhotoPreview').style.display = 'none'; }
        window.scrollTo({ top: 0, behavior: 'smooth' });
      });
      actions.appendChild(edit);
      const del = document.createElement('button'); del.className = 'btn btn-danger'; del.textContent = 'Hapus';
      del.addEventListener('click', async () => {
        if (!confirm('Hapus item?')) return;
        try { const r = await fetch('/api/items/' + it.id, { method: 'DELETE' }); if (!r.ok) throw new Error(); toast('Item dihapus'); await loadItems(); }
        catch (e) { toast('Gagal'); }
      });
      actions.appendChild(del); meta.appendChild(actions);
      div.appendChild(meta); el.appendChild(div);
    }
  }
  // Foto item -> base64
  $('itemPhotoInput').addEventListener('change', () => {
    const f = $('itemPhotoInput').files && $('itemPhotoInput').files[0];
    if (!f) { itemPhotoBase64 = null; $('itemPhotoPreview').style.display = 'none'; return; }
    const r = new FileReader();
    r.onload = () => {
      const s = String(r.result || '');
      itemPhotoBase64 = s.includes(',') ? s.slice(s.indexOf(',') + 1) : s;
      $('itemPhotoPreview').src = s;
      $('itemPhotoPreview').style.display = 'block';
    };
    r.readAsDataURL(f);
  });

  function resetItemForm() {
    editingItemId = null;
    $('itemFormTitle').textContent = 'Tambah Item Manual';
    $('saveItemBtn').textContent = 'Simpan Item';
    $('itemName').value = ''; $('itemCategory').value = ''; $('itemQty').value = '1'; $('itemUnit').value = ''; $('itemSku').value = ''; $('itemStatus').value = 'draft'; $('itemNotes').value = '';
    itemPhotoBase64 = null; $('itemPhotoPreview').style.display = 'none'; $('itemPhotoInput').value = '';
  }

  $('invProjectFilter').addEventListener('change', loadItems);
  $('saveItemBtn').addEventListener('click', async () => {
    const name = $('itemName').value.trim();
    if (!name) { $('itemErr').textContent = 'Nama item wajib.'; return; }
    $('itemErr').textContent = '';
    const pid = $('invProjectFilter').value;
    const body = {
      project_id: pid ? Number(pid) : null,
      name,
      category: $('itemCategory').value.trim() || null,
      quantity: Number($('itemQty').value) || 0,
      unit: $('itemUnit').value.trim() || null,
      sku: $('itemSku').value.trim() || null,
      status: $('itemStatus').value,
      notes: $('itemNotes').value.trim() || null,
      photo_base64: itemPhotoBase64,
    };
    try {
      const url = editingItemId ? '/api/items/' + editingItemId : '/api/items';
      const method = editingItemId ? 'PUT' : 'POST';
      const res = await fetch(url, { method, headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
      const data = await res.json().catch(() => ({})); if (!res.ok) throw new Error(data.error || 'HTTP ' + res.status);
      toast(editingItemId ? 'Item diperbarui' : 'Item disimpan');
      resetItemForm();
      await loadItems();
    } catch (e) { $('itemErr').textContent = 'Gagal: ' + (e.message || ''); }
  });

  function renderProjectSelects() {
    const opts = projects.map((p) => ({ value: String(p.id), label: p.name }));
    for (const sel of [$('invProjectFilter'), $('scanProject')]) {
      if (!sel) continue;
      const cur = sel.value;
      sel.textContent = '';
      const none = document.createElement('option'); none.value = ''; none.textContent = 'Tanpa proyek'; sel.appendChild(none);
      for (const o of opts) { const opt = document.createElement('option'); opt.value = o.value; opt.textContent = o.label; sel.appendChild(opt); }
      if (cur && opts.some((x) => x.value === cur)) sel.value = cur;
    }
  }

  // Scan save
  $('saveScanBtn').addEventListener('click', async () => {
    const name = $('scanName').value.trim();
    if (!name) { $('scanErr').textContent = 'Nama item wajib.'; return; }
    $('scanErr').textContent = '';
    const pid = $('scanProject').value;
    let photo = null;
    if (currentBlob) {
      try {
        const s = await new Promise((resolve, reject) => {
          const r = new FileReader(); r.onload = () => { const x = String(r.result || ''); resolve(x.includes(',') ? x.slice(x.indexOf(',') + 1) : x); };
          r.onerror = reject; r.readAsDataURL(currentBlob);
        });
        photo = s;
      } catch (e) {}
    }
    const body = {
      project_id: pid ? Number(pid) : null,
      name,
      category: $('scanCategory').value.trim() || null,
      quantity: Number($('scanQty').value) || 1,
      unit: $('scanUnit').value.trim() || null,
      sku: $('scanSku').value.trim() || null,
      status: 'needs_review',
      notes: null,
      ocr_raw_text: ocrText.value.trim() || null,
      photo_base64: photo,
    };
    try {
      const res = await fetch('/api/items', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
      const data = await res.json().catch(() => ({})); if (!res.ok) throw new Error(data.error || 'HTTP ' + res.status);
      toast('Item dari OCR disimpan');
      $('scanName').value = ''; $('scanCategory').value = ''; $('scanQty').value = '1'; $('scanUnit').value = ''; $('scanSku').value = '';
    } catch (e) { $('scanErr').textContent = 'Gagal: ' + (e.message || ''); }
  });

  // Toast
  let toastTimer = null;
  function toast(msg) { const el = $('toast'); el.textContent = msg; el.classList.add('show'); clearTimeout(toastTimer); toastTimer = setTimeout(() => el.classList.remove('show'), 2400); }

  // Net
  function updateNet() { const on = navigator.onLine; netDot.classList.toggle('offline', !on); netStatus.textContent = on ? 'Online' : 'Offline'; }
  window.addEventListener('online', updateNet); window.addEventListener('offline', updateNet); updateNet();

  // Service worker
  if ('serviceWorker' in navigator) navigator.serviceWorker.register('/sw.js').catch(() => {});

  // Init
  (async function init() {
    await loadGeminiModels(); await loadOpenRouterModels(); populateModelSelect();
    await loadProjects();
    switchView('projects');
  })();
})();
