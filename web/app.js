(() => {
  'use strict';

  const $ = (id) => document.getElementById(id);

  const menuBtn = $('menuBtn');
  const closeDrawer = $('closeDrawer');
  const drawer = $('drawer');
  const overlay = $('overlay');
  const netDot = $('netDot');
  const netStatus = $('netStatus');
  const pendingCount = $('pendingCount');
  const syncBtn = $('syncBtn');

  const video = $('video');
  const cameraFallback = $('cameraFallback');
  const shootBtn = $('shootBtn');
  const flipBtn = $('flipBtn');
  const fileInput = $('fileInput');
  const galleryInput = $('galleryInput');

  const previewImg = $('previewImg');
  const ocrStatus = $('ocrStatus');
  const ocrText = $('ocrText');
  const retakeBtn = $('retakeBtn');
  const saveBtn = $('saveBtn');
  const engineSelect = $('engineSelect');
  const modelField = $('modelField');
  const modelSelect = $('modelSelect');
  const modelLabel = $('modelLabel');
  const rerunBtn = $('rerunBtn');

  const historyList = $('historyList');
  const toastEl = $('toast');

  const parserList = $('parserList');
  const parserFormCard = $('parserFormCard');
  const parserName = $('parserName');
  const parserDesc = $('parserDesc');
  const parserSchema = $('parserSchema');
  const parserErr = $('parserErr');
  const newParserBtn = $('newParserBtn');
  const cancelParserBtn = $('cancelParserBtn');
  const saveParserBtn = $('saveParserBtn');

  // ---------- IndexedDB (penyimpanan lokal / internal memory) ----------
  const DB_NAME = 'warehouse-ocr';
  const STORE = 'records';

  function openDB() {
    return new Promise((resolve, reject) => {
      const req = indexedDB.open(DB_NAME, 1);
      req.onupgradeneeded = () => {
        const db = req.result;
        if (!db.objectStoreNames.contains(STORE)) {
          db.createObjectStore(STORE, { keyPath: 'local_id' });
        }
      };
      req.onsuccess = () => resolve(req.result);
      req.onerror = () => reject(req.error);
    });
  }

  async function dbPut(rec) {
    const db = await openDB();
    return new Promise((resolve, reject) => {
      const tx = db.transaction(STORE, 'readwrite');
      tx.objectStore(STORE).put(rec);
      tx.oncomplete = () => resolve();
      tx.onerror = () => reject(tx.error);
    });
  }

  async function dbAll() {
    const db = await openDB();
    return new Promise((resolve, reject) => {
      const tx = db.transaction(STORE, 'readonly');
      const req = tx.objectStore(STORE).getAll();
      req.onsuccess = () => resolve(req.result || []);
      req.onerror = () => reject(req.error);
    });
  }

  // ---------- Toast ----------
  let toastTimer = null;
  function toast(msg) {
    toastEl.textContent = msg;
    toastEl.classList.add('show');
    clearTimeout(toastTimer);
    toastTimer = setTimeout(() => toastEl.classList.remove('show'), 2400);
  }

  // ---------- Drawer ----------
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
    btn.addEventListener('click', () => {
      switchView(btn.dataset.view);
      setDrawer(false);
    });
  });

  // ---------- Views ----------
  function switchView(name) {
    document.querySelectorAll('.view').forEach((v) => {
      v.classList.toggle('active', v.id === 'view-' + name);
    });
    drawer.querySelectorAll('.menu-item[data-view]').forEach((b) => {
      b.classList.toggle('active', b.dataset.view === name);
    });
    if (name === 'camera') {
      startCamera();
    } else {
      stopCamera();
    }
    if (name === 'history') renderHistory();
    if (name === 'parsers') renderParsers();
  }

  // ---------- Camera ----------
  let stream = null;
  let facingMode = 'environment';

  async function startCamera() {
    if (stream) return;
    if (!navigator.mediaDevices || !navigator.mediaDevices.getUserMedia) {
      showFallback();
      return;
    }
    try {
      stream = await navigator.mediaDevices.getUserMedia({
        video: { facingMode, width: { ideal: 1280 }, height: { ideal: 720 } },
        audio: false,
      });
      video.srcObject = stream;
      video.classList.remove('hidden');
      cameraFallback.classList.add('hidden');
    } catch (e) {
      stream = null;
      showFallback();
    }
  }

  function showFallback() {
    video.classList.add('hidden');
    cameraFallback.classList.remove('hidden');
  }

  function stopCamera() {
    if (stream) {
      stream.getTracks().forEach((t) => t.stop());
      stream = null;
    }
    video.srcObject = null;
  }

  function capture() {
    if (!stream || !video.videoWidth) return;
    const vw = video.videoWidth;
    const vh = video.videoHeight;
    const max = 1600;
    const scale = Math.min(1, max / Math.max(vw, vh));
    const canvas = document.createElement('canvas');
    canvas.width = Math.round(vw * scale);
    canvas.height = Math.round(vh * scale);
    canvas.getContext('2d').drawImage(video, 0, 0, canvas.width, canvas.height);
    canvas.toBlob((blob) => {
      if (blob) showPreview(blob);
    }, 'image/jpeg', 0.85);
  }

  shootBtn.addEventListener('click', capture);

  flipBtn.addEventListener('click', async () => {
    facingMode = facingMode === 'environment' ? 'user' : 'environment';
    stopCamera();
    await startCamera();
  });

  function handleFile(input) {
    input.addEventListener('change', () => {
      const file = input.files && input.files[0];
      if (file) showPreview(file);
      input.value = '';
    });
  }
  handleFile(fileInput);
  handleFile(galleryInput);

  // ---------- Preview + OCR ----------
  let currentBlob = null;
  let currentObjectUrl = null;
  let currentRecord = null;
  let ocrToken = 0;

  function showPreview(blob, rec) {
    stopCamera();
    if (currentObjectUrl) URL.revokeObjectURL(currentObjectUrl);
    currentBlob = blob;
    currentRecord = rec || null;
    currentObjectUrl = URL.createObjectURL(blob);
    previewImg.src = currentObjectUrl;
    ocrText.value = currentRecord && currentRecord.ocr_raw_text ? currentRecord.ocr_raw_text : '';
    setOcrStatus('');
    switchView('preview');
    runOCR(blob);
  }

  function setOcrStatus(msg) {
    ocrStatus.textContent = msg;
  }

  // ---------- Pengaturan mesin OCR ----------
  let engine = localStorage.getItem('ocr_engine') || 'gemini';
  let selectedModel = localStorage.getItem('ocr_model') || '';
  let orSelectedModel = localStorage.getItem('ocr_or_model') || '';
  let serverModels = [];
  let openrouterModels = [];
  let geminiConfigured = false;
  let openrouterConfigured = false;

  function toggleModelField() {
    const isText = engine === 'tesseract';
    modelField.classList.toggle('hidden', isText);
  }

  async function loadGeminiModels() {
    try {
      const res = await fetch('/api/ocr/models');
      if (!res.ok) throw new Error('HTTP ' + res.status);
      const data = await res.json();
      geminiConfigured = !!data.configured;
      serverModels = Array.isArray(data.models) ? data.models : [];
    } catch (e) {
      geminiConfigured = false;
      serverModels = [];
    }
  }

  async function loadOpenRouterModels() {
    try {
      const res = await fetch('/api/ocr/openrouter/models');
      if (!res.ok) throw new Error('HTTP ' + res.status);
      const data = await res.json();
      openrouterConfigured = !!data.configured;
      openrouterModels = Array.isArray(data.models) ? data.models : [];
    } catch (e) {
      openrouterConfigured = false;
      openrouterModels = [];
    }
  }

  function populateModelSelect() {
    modelSelect.textContent = '';
    if (engine === 'gemini') {
      modelLabel.textContent = 'Model Gemini';
      if (!geminiConfigured) {
        const o = document.createElement('option');
        o.value = '';
        o.textContent = 'GEMINI_API_KEY belum diset di server';
        modelSelect.appendChild(o);
        modelSelect.disabled = true;
        return;
      }
      modelSelect.disabled = false;
      for (const m of serverModels) {
        const o = document.createElement('option');
        o.value = m;
        o.textContent = m;
        modelSelect.appendChild(o);
      }
      const usable = serverModels.filter((m) => {
        const l = m.toLowerCase();
        return !l.includes('2.5') && !l.includes('gemini-4');
      });
      const pool = usable.length ? usable : serverModels;
      if (selectedModel && /2\.5|gemini-4/i.test(selectedModel)) {
        selectedModel = '';
        try { localStorage.removeItem('ocr_model'); } catch (e) {}
      }
      if (selectedModel && serverModels.includes(selectedModel)) {
        modelSelect.value = selectedModel;
      } else {
        const needles = ['3.5-flash', '3-flash', '3.1-flash', 'flash'];
        let pick = '';
        for (const n of needles) {
          const found = pool.find((m) => m.toLowerCase().includes(n));
          if (found) { pick = found; break; }
        }
        selectedModel = pick || pool[0] || serverModels[0] || '';
        modelSelect.value = selectedModel;
      }
      if (selectedModel) localStorage.setItem('ocr_model', selectedModel);
    } else if (engine === 'openrouter') {
      modelLabel.textContent = 'Model OpenRouter';
      if (!openrouterConfigured) {
        const o = document.createElement('option');
        o.value = '';
        o.textContent = 'OPENROUTER_API_KEY belum diset di server';
        modelSelect.appendChild(o);
        modelSelect.disabled = true;
        return;
      }
      modelSelect.disabled = false;
      for (const m of openrouterModels) {
        const o = document.createElement('option');
        o.value = m;
        o.textContent = m;
        modelSelect.appendChild(o);
      }
      if (orSelectedModel && openrouterModels.includes(orSelectedModel)) {
        modelSelect.value = orSelectedModel;
      } else {
        orSelectedModel = openrouterModels.find((m) => m.includes('gemini-3.5-flash')) || openrouterModels[0] || '';
        modelSelect.value = orSelectedModel;
      }
      if (orSelectedModel) localStorage.setItem('ocr_or_model', orSelectedModel);
    }
  }

  engineSelect.value = engine;
  toggleModelField();

  engineSelect.addEventListener('change', async () => {
    engine = engineSelect.value;
    localStorage.setItem('ocr_engine', engine);
    toggleModelField();
    if (engine === 'gemini' && !serverModels.length && geminiConfigured === false) await loadGeminiModels();
    if (engine === 'openrouter' && !openrouterModels.length && openrouterConfigured === false) await loadOpenRouterModels();
    populateModelSelect();
    if (currentBlob) setOcrStatus('Mesin OCR diubah. Tekan "Baca Ulang OCR".');
  });

  modelSelect.addEventListener('change', () => {
    if (engine === 'gemini') {
      selectedModel = modelSelect.value;
      if (selectedModel) localStorage.setItem('ocr_model', selectedModel);
    } else if (engine === 'openrouter') {
      orSelectedModel = modelSelect.value;
      if (orSelectedModel) localStorage.setItem('ocr_or_model', orSelectedModel);
    }
    if (currentBlob) setOcrStatus('Model diubah. Tekan "Baca Ulang OCR".');
  });

  rerunBtn.addEventListener('click', () => {
    if (currentBlob) runOCR(currentBlob);
  });

  // ---------- OCR: Tesseract (perangkat) ----------
  let tesseractPromise = null;
  function loadTesseract() {
    if (window.Tesseract) return Promise.resolve(window.Tesseract);
    if (tesseractPromise) return tesseractPromise;
    tesseractPromise = new Promise((resolve, reject) => {
      const s = document.createElement('script');
      s.src = 'https://cdn.jsdelivr.net/npm/tesseract.js@5/dist/tesseract.min.js';
      s.onload = () => resolve(window.Tesseract);
      s.onerror = () => {
        tesseractPromise = null;
        reject(new Error('gagal memuat library OCR'));
      };
      document.head.appendChild(s);
    });
    return tesseractPromise;
  }

  async function runTesseract(blob, token) {
    if (!navigator.onLine) {
      setOcrStatus('Offline: Tesseract butuh koneksi untuk memuat library. Isi teks manual jika perlu.');
      return;
    }
    setOcrStatus('Membaca teks...');
    try {
      const T = await loadTesseract();
      const worker = await T.createWorker('ind+eng', 1, {
        logger: (m) => {
          if (token !== ocrToken) return;
          if (m.status === 'recognizing text') {
            setOcrStatus('Membaca teks... ' + Math.round((m.progress || 0) * 100) + '%');
          } else if (m.status) {
            setOcrStatus('OCR: ' + m.status);
          }
        },
      });
      const { data } = await worker.recognize(blob);
      await worker.terminate();
      if (token !== ocrToken) return;
      const text = (data.text || '').trim();
      ocrText.value = text;
      setOcrStatus(text ? 'Selesai. Periksa teks lalu simpan.' : 'Teks tidak terbaca. Isi manual jika perlu.');
    } catch (e) {
      if (token !== ocrToken) return;
      setOcrStatus('OCR gagal: ' + (e && e.message ? e.message : 'tidak diketahui'));
    }
  }

  // ---------- OCR: Gemini (server) ----------
  function blobToBase64(blob) {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => {
        const s = String(reader.result || '');
        resolve(s.includes(',') ? s.slice(s.indexOf(',') + 1) : s);
      };
      reader.onerror = () => reject(new Error('gagal membaca foto'));
      reader.readAsDataURL(blob);
    });
  }

  async function runGemini(blob, token) {
    if (!navigator.onLine) {
      setOcrStatus('Offline: Gemini butuh koneksi. Isi teks manual atau pilih Tesseract.');
      return;
    }
    if (!geminiConfigured) {
      setOcrStatus('Gemini belum siap: GEMINI_API_KEY belum diset di server.');
      return;
    }
    const model = modelSelect.value || selectedModel;
    if (!model) {
      setOcrStatus('Pilih model Gemini dulu.');
      return;
    }
    setOcrStatus('Mengirim foto ke ' + model + '...');
    try {
      const b64 = await blobToBase64(blob);
      if (token !== ocrToken) return;
      const res = await fetch('/api/ocr/scan', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          model,
          mime_type: blob.type || 'image/jpeg',
          image_base64: b64,
        }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || 'HTTP ' + res.status);
      if (token !== ocrToken) return;
      const text = (data.text || '').trim();
      ocrText.value = text;
      setOcrStatus(
        text
          ? 'Selesai dengan ' + model + '. Periksa teks lalu simpan.'
          : 'Teks tidak terbaca. Isi manual jika perlu.'
      );
    } catch (e) {
      if (token !== ocrToken) return;
      setOcrStatus('Gemini gagal: ' + (e && e.message ? e.message : 'tidak diketahui'));
    }
  }

  async function runOpenRouter(blob, token) {
    if (!navigator.onLine) {
      setOcrStatus('Offline: OpenRouter butuh koneksi. Isi teks manual atau pilih Tesseract.');
      return;
    }
    if (!openrouterConfigured) {
      setOcrStatus('OpenRouter belum siap: OPENROUTER_API_KEY belum diset di server.');
      return;
    }
    const model = modelSelect.value || orSelectedModel;
    if (!model) {
      setOcrStatus('Pilih model OpenRouter dulu.');
      return;
    }
    setOcrStatus('Mengirim foto ke ' + model + '...');
    try {
      const b64 = await blobToBase64(blob);
      if (token !== ocrToken) return;
      const res = await fetch('/api/ocr/openrouter/scan', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          model,
          mime_type: blob.type || 'image/jpeg',
          image_base64: b64,
        }),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || 'HTTP ' + res.status);
      if (token !== ocrToken) return;
      const text = (data.text || '').trim();
      ocrText.value = text;
      setOcrStatus(
        text
          ? 'Selesai dengan ' + model + '. Periksa teks lalu simpan.'
          : 'Teks tidak terbaca. Isi manual jika perlu.'
      );
    } catch (e) {
      if (token !== ocrToken) return;
      setOcrStatus('OpenRouter gagal: ' + (e && e.message ? e.message : 'tidak diketahui'));
    }
  }

  async function runOCR(blob) {
    const token = ++ocrToken;
    if (engine === 'tesseract') {
      await runTesseract(blob, token);
    } else if (engine === 'openrouter') {
      await runOpenRouter(blob, token);
    } else {
      await runGemini(blob, token);
    }
  }

  retakeBtn.addEventListener('click', () => {
    ocrToken++;
    currentBlob = null;
    currentRecord = null;
    switchView('camera');
  });

  function newId() {
    if (window.crypto && crypto.randomUUID) return crypto.randomUUID();
    return Date.now().toString(36) + Math.random().toString(36).slice(2);
  }

  saveBtn.addEventListener('click', async () => {
    if (!currentBlob) return;
    const text = ocrText.value.trim();
    const status = text ? 'needs_review' : 'draft';
    const editing = currentRecord !== null;
    let rec;
    if (editing) {
      const changed =
        (currentRecord.ocr_raw_text || '') !== text || currentRecord.status !== status;
      rec = {
        ...currentRecord,
        photo: currentBlob,
        ocr_raw_text: text,
        status,
        synced: changed ? false : currentRecord.synced,
      };
    } else {
      rec = {
        local_id: newId(),
        photo: currentBlob,
        ocr_raw_text: text,
        status,
        created_at: new Date().toISOString(),
        synced: false,
        server_id: null,
      };
    }
    try {
      await dbPut(rec);
    } catch (e) {
      toast('Gagal menyimpan ke perangkat');
      return;
    }
    toast(editing ? 'Perubahan disimpan di perangkat' : 'Foto disimpan di perangkat');
    currentBlob = null;
    currentRecord = null;
    ocrToken++;
    await updatePending();
    switchView('camera');
    syncNow();
  });

  // ---------- Sync ----------
  let syncing = false;

  async function syncNow() {
    if (syncing) return;
    if (!navigator.onLine) {
      toast('Offline: data menunggu koneksi');
      return;
    }
    syncing = true;
    try {
      const all = await dbAll();
      const pending = all
        .filter((r) => !r.synced)
        .sort((a, b) => String(a.created_at).localeCompare(String(b.created_at)));
      if (!pending.length) {
        toast('Semua data sudah tersinkron');
        return;
      }
      for (const rec of pending) {
        const res = await fetch('/api/ocr', {
          method: 'POST',
          headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({
            ocr_raw_text: rec.ocr_raw_text ? rec.ocr_raw_text : null,
            status: rec.status || 'draft',
          }),
        });
        if (!res.ok) throw new Error('HTTP ' + res.status);
        const data = await res.json().catch(() => ({}));
        rec.synced = true;
        rec.server_id = data && data.id ? data.id : null;
        await dbPut(rec);
      }
      toast(pending.length + ' data tersinkron');
    } catch (e) {
      toast('Sinkron gagal: ' + (e && e.message ? e.message : 'tidak diketahui'));
    } finally {
      syncing = false;
      await updatePending();
      renderHistory();
    }
  }

  syncBtn.addEventListener('click', () => {
    setDrawer(false);
    syncNow();
  });

  // ---------- Status koneksi ----------
  function updateNet() {
    const on = navigator.onLine;
    netDot.classList.toggle('offline', !on);
    netStatus.textContent = on ? 'Online' : 'Offline';
  }

  async function updatePending() {
    try {
      const all = await dbAll();
      pendingCount.textContent = String(all.filter((r) => !r.synced).length);
    } catch (e) {
      pendingCount.textContent = '?';
    }
  }

  // ---------- History ----------
  let historyUrls = [];

  function formatTime(iso) {
    const d = new Date(iso);
    if (isNaN(d.getTime())) return '';
    return d.toLocaleString('id-ID', {
      day: '2-digit',
      month: 'short',
      hour: '2-digit',
      minute: '2-digit',
    });
  }

  async function renderHistory() {
    let all = [];
    try {
      all = await dbAll();
    } catch (e) {
      all = [];
    }
    historyUrls.forEach((u) => URL.revokeObjectURL(u));
    historyUrls = [];
    historyList.textContent = '';

    all.sort((a, b) => String(b.created_at).localeCompare(String(a.created_at)));

    if (!all.length) {
      const p = document.createElement('p');
      p.className = 'empty';
      p.textContent = 'Belum ada foto. Ambil foto dari menu Kamera.';
      historyList.appendChild(p);
      return;
    }

    for (const rec of all) {
      const item = document.createElement('div');
      item.className = 'history-item';

      const img = document.createElement('img');
      if (rec.photo instanceof Blob) {
        const u = URL.createObjectURL(rec.photo);
        historyUrls.push(u);
        img.src = u;
      }
      img.alt = 'Foto';
      item.appendChild(img);

      const meta = document.createElement('div');
      meta.className = 'history-meta';

      const top = document.createElement('div');
      top.className = 'history-top';

      const time = document.createElement('span');
      time.className = 'history-time';
      time.textContent = formatTime(rec.created_at);
      top.appendChild(time);

      const badge = document.createElement('span');
      badge.className = 'badge ' + (rec.synced ? 'ok' : 'pending');
      badge.textContent = rec.synced ? 'Tersinkron' : 'Menunggu sync';
      top.appendChild(badge);

      meta.appendChild(top);

      const text = document.createElement('p');
      text.className = 'history-text';
      text.textContent = rec.ocr_raw_text ? rec.ocr_raw_text : '(tanpa teks OCR)';
      meta.appendChild(text);

      item.appendChild(meta);
      item.style.cursor = 'pointer';
      item.title = 'Klik untuk baca OCR ulang';
      item.addEventListener('click', () => {
        if (rec.photo instanceof Blob) showPreview(rec.photo, rec);
      });
      historyList.appendChild(item);
    }
  }

  // ---------- Parser schema CRUD ----------
  let parsers = [];
  let editingParserId = null;

  function showParserForm(rec) {
    editingParserId = rec ? rec.id : null;
    parserName.value = rec ? rec.name : '';
    parserDesc.value = rec && rec.description ? rec.description : '';
    parserSchema.value = rec ? JSON.stringify(rec.schema, null, 2) : '{\n  \n}';
    parserErr.textContent = '';
    parserFormCard.classList.remove('hidden');
    parserName.focus();
  }

  function hideParserForm() {
    editingParserId = null;
    parserFormCard.classList.add('hidden');
    parserErr.textContent = '';
  }

  async function loadParsers() {
    try {
      const res = await fetch('/api/parsers');
      if (!res.ok) throw new Error('HTTP ' + res.status);
      const data = await res.json();
      parsers = Array.isArray(data) ? data : [];
    } catch (e) {
      parsers = [];
    }
  }

  async function renderParsers() {
    if (!parserList) return;
    await loadParsers();
    parserList.textContent = '';
    if (!parsers.length) {
      const p = document.createElement('p');
      p.className = 'empty';
      p.textContent = 'Belum ada parser. Tekan "+ Tambah" untuk membuat skema baru.';
      parserList.appendChild(p);
      return;
    }
    for (const rec of parsers) {
      const item = document.createElement('div');
      item.className = 'parser-item';

      const top = document.createElement('div');
      top.className = 'parser-top';
      const name = document.createElement('span');
      name.className = 'parser-name';
      name.textContent = rec.name;
      top.appendChild(name);
      item.appendChild(top);

      if (rec.description) {
        const desc = document.createElement('p');
        desc.className = 'parser-desc';
        desc.textContent = rec.description;
        item.appendChild(desc);
      }

      const pre = document.createElement('pre');
      pre.className = 'parser-schema';
      pre.textContent = JSON.stringify(rec.schema, null, 2);
      item.appendChild(pre);

      const actions = document.createElement('div');
      actions.className = 'parser-actions';

      const editBtn = document.createElement('button');
      editBtn.type = 'button';
      editBtn.className = 'btn btn-ghost';
      editBtn.textContent = 'Ubah';
      editBtn.addEventListener('click', () => {
        showParserForm(rec);
        window.scrollTo({ top: 0, behavior: 'smooth' });
      });
      actions.appendChild(editBtn);

      const delBtn = document.createElement('button');
      delBtn.type = 'button';
      delBtn.className = 'btn btn-danger';
      delBtn.textContent = 'Hapus';
      delBtn.addEventListener('click', async () => {
        if (!confirm('Hapus parser "' + rec.name + '"?')) return;
        try {
          const res = await fetch('/api/parsers/' + rec.id, { method: 'DELETE' });
          if (!res.ok) {
            const data = await res.json().catch(() => ({}));
            throw new Error(data.error || 'HTTP ' + res.status);
          }
          toast('Parser dihapus');
          if (editingParserId === rec.id) hideParserForm();
          await renderParsers();
        } catch (e) {
          toast('Gagal menghapus: ' + (e && e.message ? e.message : 'tidak diketahui'));
        }
      });
      actions.appendChild(delBtn);

      item.appendChild(actions);
      parserList.appendChild(item);
    }
  }

  newParserBtn.addEventListener('click', () => {
    showParserForm(null);
    window.scrollTo({ top: 0, behavior: 'smooth' });
  });

  cancelParserBtn.addEventListener('click', hideParserForm);

  saveParserBtn.addEventListener('click', async () => {
    const name = parserName.value.trim();
    if (!name) {
      parserErr.textContent = 'Nama parser wajib diisi.';
      return;
    }
    let schema;
    try {
      schema = JSON.parse(parserSchema.value);
    } catch (e) {
      parserErr.textContent = 'Skema harus JSON yang valid.';
      return;
    }
    parserErr.textContent = '';
    const body = {
      name,
      description: parserDesc.value.trim() || null,
      schema,
    };
    const editing = editingParserId !== null;
    const url = editing ? '/api/parsers/' + editingParserId : '/api/parsers';
    saveParserBtn.disabled = true;
    try {
      const res = await fetch(url, {
        method: editing ? 'PUT' : 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify(body),
      });
      const data = await res.json().catch(() => ({}));
      if (!res.ok) throw new Error(data.error || 'HTTP ' + res.status);
      toast(editing ? 'Parser diperbarui' : 'Parser ditambahkan');
      hideParserForm();
      await renderParsers();
    } catch (e) {
      parserErr.textContent = 'Gagal menyimpan: ' + (e && e.message ? e.message : 'tidak diketahui');
    } finally {
      saveParserBtn.disabled = false;
    }
  });

  // ---------- Event koneksi ----------
  window.addEventListener('online', () => {
    updateNet();
    syncNow();
  });
  window.addEventListener('offline', updateNet);

  // ---------- Service worker ----------
  if ('serviceWorker' in navigator) {
    navigator.serviceWorker.register('/sw.js').catch(() => {});
  }

  // ---------- Start ----------
  (async function init() {
    updateNet();
    await updatePending();
    await loadGeminiModels();
    await loadOpenRouterModels();
    populateModelSelect();
    await renderHistory();
    switchView('camera');
    if (navigator.onLine) syncNow();
  })();
})();
