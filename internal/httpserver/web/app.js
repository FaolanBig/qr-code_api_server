(() => {
  "use strict";

  const $ = (selector) => document.querySelector(selector);
  const fieldsHost = $("#formFields");
  const qrPreview = $("#qrPreview");
  const emptyState = $("#emptyState");
  const loader = $("#previewLoader");
  const previewStage = $("#previewStage");
  const statusMessage = $("#statusMessage");
  const generateButton = $("#generateButton");
  const downloadButton = $("#downloadButton");
  const copyButton = $("#copyButton");
  const liveBadge = $("#liveBadge");
  const apiKeyInput = $("#apiKey");
  const keyStatus = $("#keyStatus");
  const apiKeyEnabled = document.body.dataset.apiKeyEnabled === "true";
  const typeNav = $(".type-nav");
  const typeMenu = $("#typeMenu");
  const typeSelect = $("#typeSelect");

  let activeType = "url";
  let currentDataUri = "";
  let lastRequest = null;
  let debounceTimer = null;
  let logoBase64 = "";
  let batchMode = false;
  let batchBlob = null;

  const typeLabels = {
    url: "Website", text: "Text", vcard: "Contact", wifi: "Wi-Fi",
    calendar: "Event", email: "Email", sms: "SMS", number: "Number",
    geolocation: "Location", file: "Small file"
  };

  const formDefinitions = {
    url: [
      { name: "url", label: "Website URL", type: "url", placeholder: "https://example.com", required: true }
    ],
    text: [
      { name: "text", label: "Text", type: "textarea", placeholder: "Enter the text you want to encode", required: true }
    ],
    vcard: [
      { row: [
        { name: "first_name", label: "First name", type: "text", placeholder: "Ada" },
        { name: "last_name", label: "Last name", type: "text", placeholder: "Lovelace" }
      ]},
      { name: "organization", label: "Organization", type: "text", placeholder: "Analytical Engines" },
      { name: "title", label: "Job title", type: "text", placeholder: "Mathematician" },
      { row: [
        { name: "phone", label: "Phone", type: "tel", placeholder: "+44 1234 567890" },
        { name: "email", label: "Email", type: "email", placeholder: "ada@example.com" }
      ]},
      { name: "website", label: "Website", type: "url", placeholder: "https://example.com" },
      { name: "address", label: "Address", type: "text", placeholder: "London" }
    ],
    wifi: [
      { name: "ssid", label: "Network name", type: "text", placeholder: "Office-Guest", required: true },
      { name: "password", label: "Password", type: "password", placeholder: "Enter network password" },
      { row: [
        { name: "security", label: "Security", type: "select", options: [["WPA", "WPA"], ["WEP", "WEP"], ["NOPASS", "Open network"]], value: "WPA" },
        { name: "hidden", label: "Hidden network", type: "checkbox", checkboxLabel: "This network is hidden" }
      ]}
    ],
    calendar: [
      { name: "title", label: "Event title", type: "text", placeholder: "Project review", required: true },
      { name: "description", label: "Description", type: "textarea", placeholder: "Review the release" },
      { name: "location", label: "Location", type: "text", placeholder: "Conference Room A" },
      { name: "timezone", label: "Timezone", type: "text", placeholder: "Europe/London" },
      { name: "all_day", label: "All-day event", type: "checkbox", checkboxLabel: "Make this an all-day event" },
      { row: [
        { name: "start", label: "Starts", type: "datetime-local", required: true },
        { name: "end", label: "Ends", type: "datetime-local" }
      ]}
    ],
    email: [
      { name: "email", label: "Email address", type: "email", placeholder: "hello@example.com", required: true },
      { name: "subject", label: "Subject", type: "text", placeholder: "Hello" },
      { name: "body", label: "Message", type: "textarea", placeholder: "Please send me more information." }
    ],
    sms: [
      { name: "phone", label: "Phone number", type: "tel", placeholder: "+15551234567", required: true },
      { name: "body", label: "Message", type: "textarea", placeholder: "Hello" }
    ],
    number: [
      { name: "number", label: "Number", type: "text", placeholder: "+1 (555) 123-4567", required: true }
    ],
    geolocation: [
      { row: [
        { name: "latitude", label: "Latitude", type: "number", placeholder: "51.5074", step: "any", min: "-90", max: "90", required: true },
        { name: "longitude", label: "Longitude", type: "number", placeholder: "-0.1278", step: "any", min: "-180", max: "180", required: true }
      ]},
      { type: "location-controls" },
      { name: "label", label: "Location label", type: "text", placeholder: "London" }
    ],
    file: [
      { name: "filename", label: "Filename", type: "text", placeholder: "hello.txt", required: true },
      { name: "mime_type", label: "MIME type", type: "text", placeholder: "text/plain", value: "application/octet-stream" },
      { name: "file", label: "File", type: "file", accept: "*/*", required: true }
    ]
  };

  function escapeHTML(value) {
    return String(value).replace(/[&<>'"]/g, (char) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", "'": "&#39;", '"': "&quot;" })[char]);
  }

  function fieldHTML(field) {
    const value = field.value ? ` value="${escapeHTML(field.value)}"` : "";
    const required = field.required ? " required" : "";
    const placeholder = field.placeholder ? ` placeholder="${escapeHTML(field.placeholder)}"` : "";

    if (field.type === "location-controls") {
      return `<div class="location-shortcuts">
        <button id="useCurrentLocation" class="location-button" type="button"><span aria-hidden="true">⌖</span><span>Use my current location</span></button>
        <small id="locationPermissionHint">Your browser will ask for permission only when you choose this option</small>
        <div id="mapPreview" class="map-preview" hidden>
          <iframe id="locationMap" title="Location map preview" loading="lazy" referrerpolicy="no-referrer"></iframe>
          <a id="openMapLink" href="#" target="_blank" rel="noopener noreferrer">Open in OpenStreetMap <span aria-hidden="true">↗</span></a>
        </div>
      </div>`;
    }
    if (field.type === "textarea") {
      return `<label class="field"><span>${escapeHTML(field.label)}</span><textarea name="${field.name}"${placeholder}${required}></textarea></label>`;
    }
    if (field.type === "select") {
      const options = field.options.map(([valueOption, label]) => `<option value="${escapeHTML(valueOption)}"${valueOption === field.value ? " selected" : ""}>${escapeHTML(label)}</option>`).join("");
      return `<label class="field"><span>${escapeHTML(field.label)}</span><select name="${field.name}">${options}</select></label>`;
    }
    if (field.type === "checkbox") {
      return `<label class="checkbox-row"><input name="${field.name}" type="checkbox"><span>${escapeHTML(field.checkboxLabel || field.label)}</span></label>`;
    }
    if (field.type === "file") {
      return `<label class="upload"><input name="${field.name}" type="file" accept="${escapeHTML(field.accept || "")}"${required}><span class="upload-icon">⇧</span><span><strong id="fileUploadName">Choose a file</strong><small>Maximum 1,024 bytes</small></span></label>`;
    }

    const step = field.step ? ` step="${escapeHTML(field.step)}"` : "";
    const min = field.min !== undefined ? ` min="${escapeHTML(field.min)}"` : "";
    const max = field.max !== undefined ? ` max="${escapeHTML(field.max)}"` : "";
    return `<label class="field"><span>${escapeHTML(field.label)}</span><input name="${field.name}" type="${field.type}"${placeholder}${value}${required}${step}${min}${max}></label>`;
  }

  function renderForm() {
    const html = formDefinitions[activeType].map((item) => {
      if (item.row) {
        return `<div class="field-row">${item.row.map(fieldHTML).join("")}</div>`;
      }
      return fieldHTML(item);
    }).join("");
    fieldsHost.innerHTML = html;

    if (activeType === "calendar") {
      const allDay = fieldsHost.querySelector('[name="all_day"]');
      allDay.addEventListener("change", updateCalendarFields);
      updateCalendarFields();
    }

    if (activeType === "file") {
      const fileInput = fieldsHost.querySelector('[name="file"]');
      fileInput.addEventListener("change", () => {
        $("#fileUploadName").textContent = fileInput.files[0] ? fileInput.files[0].name : "Choose a file";
        scheduleGenerate();
      });
    }

    if (activeType === "geolocation") {
      setupGeolocationControls();
    }

    fieldsHost.querySelectorAll("input, textarea, select").forEach((control) => {
      control.addEventListener("input", scheduleGenerate);
      control.addEventListener("change", scheduleGenerate);
    });
  }

  function updateCalendarFields() {
    const allDay = fieldsHost.querySelector('[name="all_day"]')?.checked;
    fieldsHost.querySelectorAll('[name="start"], [name="end"]').forEach((input) => {
      input.type = allDay ? "date" : "datetime-local";
      input.value = "";
    });
    updateCalendarRangeConstraints();
  }

  function updateCalendarRangeConstraints() {
    const allDay = fieldsHost.querySelector('[name="all_day"]')?.checked;
    if (allDay === undefined) return;

    const start = fieldsHost.querySelector('[name="start"]');
    const end = fieldsHost.querySelector('[name="end"]');
    if (!start || !end) return;

    end.min = start.value || "";
    start.oninput = () => {
      end.min = start.value || "";
      if (end.value && start.value && end.value <= start.value) {
        end.setCustomValidity("Ends must be after Starts");
      } else {
        end.setCustomValidity("");
      }
    };
    end.oninput = () => {
      if (end.value && start.value && end.value <= start.value) {
        end.setCustomValidity("Ends must be after Starts");
      } else {
        end.setCustomValidity("");
      }
    };
  }

  function setupGeolocationControls() {
    const latitude = fieldsHost.querySelector('[name="latitude"]');
    const longitude = fieldsHost.querySelector('[name="longitude"]');
    const useLocation = $("#useCurrentLocation");
    const permissionHint = $("#locationPermissionHint");
    const mapPreview = $("#mapPreview");
    const mapFrame = $("#locationMap");
    const openMapLink = $("#openMapLink");

    const updateMapPreview = () => {
      const lat = Number(latitude.value);
      const lon = Number(longitude.value);
      if (!latitude.value || !longitude.value || !Number.isFinite(lat) || !Number.isFinite(lon) || lat < -90 || lat > 90 || lon < -180 || lon > 180) {
        mapPreview.hidden = true;
        mapFrame.removeAttribute("src");
        openMapLink.href = "#";
        return;
      }

      const latPadding = 0.01;
      const lonPadding = 0.01;
      const west = Math.max(-180, lon - lonPadding);
      const east = Math.min(180, lon + lonPadding);
      const south = Math.max(-90, lat - latPadding);
      const north = Math.min(90, lat + latPadding);
      const bbox = `${west.toFixed(6)},${south.toFixed(6)},${east.toFixed(6)},${north.toFixed(6)}`;
      mapFrame.src = `https://www.openstreetmap.org/export/embed.html?bbox=${encodeURIComponent(bbox)}&layer=mapnik&marker=${encodeURIComponent(`${lat.toFixed(6)},${lon.toFixed(6)}`)}`;
      openMapLink.href = `https://www.openstreetmap.org/?mlat=${lat.toFixed(6)}&mlon=${lon.toFixed(6)}#map=16/${lat.toFixed(6)}/${lon.toFixed(6)}`;
      mapPreview.hidden = false;
    };

    latitude.addEventListener("input", updateMapPreview);
    longitude.addEventListener("input", updateMapPreview);
    updateMapPreview();

    if (window.isSecureContext === false || !navigator.geolocation) {
      useLocation.disabled = true;
      permissionHint.textContent = "Use HTTPS or localhost to enable optional current-location access";
      return;
    }

    useLocation.addEventListener("click", () => {
      useLocation.disabled = true;
      useLocation.querySelector("span:last-child").textContent = "Requesting location…";
      permissionHint.textContent = "Waiting for your browser to grant or deny location permission";

      navigator.geolocation.getCurrentPosition((position) => {
        latitude.value = position.coords.latitude.toFixed(6);
        longitude.value = position.coords.longitude.toFixed(6);
        updateMapPreview();
        useLocation.disabled = false;
        useLocation.querySelector("span:last-child").textContent = "Use my current location";
        permissionHint.textContent = "Location added from your browser. You can edit either coordinate.";
        setStatus("Current location added", "success");
        scheduleGenerate();
      }, (error) => {
        useLocation.disabled = false;
        useLocation.querySelector("span:last-child").textContent = "Use my current location";
        let message = "Could not determine your location";
        if (error.code === error.PERMISSION_DENIED) message = "Location permission denied. Coordinates can still be entered manually.";
        if (error.code === error.POSITION_UNAVAILABLE) message = "Your location is unavailable. Coordinates can still be entered manually.";
        if (error.code === error.TIMEOUT) message = "Location request timed out. Coordinates can still be entered manually.";
        permissionHint.textContent = message;
        setStatus(message, "error");
      }, {
        enableHighAccuracy: true,
        timeout: 10000,
        maximumAge: 60000
      });
    });
  }

  function collectValues() {
    const values = { size: Number($("#size").value), recovery: $("#recovery").value };
    fieldsHost.querySelectorAll("[name]").forEach((control) => {
      if (control.type === "file") return;
      if (control.type === "checkbox") values[control.name] = control.checked;
      else if (control.value !== "") {
        if (control.type === "number") values[control.name] = Number(control.value);
        else if (activeType === "calendar" && (control.name === "start" || control.name === "end") && control.type === "datetime-local") {
          const date = new Date(control.value);
          values[control.name] = Number.isNaN(date.getTime()) ? control.value : date.toISOString();
        }
        else values[control.name] = control.value;
      }
    });

    if ($("#showLogo").checked) {
      values.show_logo = true;
      if (logoBase64) values.logo_png_base64 = logoBase64;
    }

    if (activeType === "file") {
      values.mime_type = values.mime_type || "application/octet-stream";
    }
    return values;
  }

  function missingRequiredField() {
    const requiredControls = fieldsHost.querySelectorAll("[required]");
    for (const control of requiredControls) {
      if (control.type === "file") {
        if (!control.files || !control.files[0]) return control.name === "file" ? "Choose a file" : fieldLabel(control);
      } else if (!String(control.value).trim()) {
        return fieldLabel(control);
      }
    }

    if (activeType === "calendar") {
      const start = fieldsHost.querySelector('[name="start"]')?.value;
      const end = fieldsHost.querySelector('[name="end"]')?.value;
      if (start && end && end <= start) return "Ends must be after Starts";
    }
    if (activeType === "vcard") {
      const first = fieldsHost.querySelector('[name="first_name"]')?.value.trim();
      const last = fieldsHost.querySelector('[name="last_name"]')?.value.trim();
      if (!first && !last) return "First or last name";
    }
    if (activeType === "wifi") {
      const security = fieldsHost.querySelector('[name="security"]')?.value;
      const password = fieldsHost.querySelector('[name="password"]')?.value;
      if (security !== "NOPASS" && !password) return "Wi-Fi password";
    }
    if (activeType === "geolocation") {
      const latitude = fieldsHost.querySelector('[name="latitude"]')?.value;
      const longitude = fieldsHost.querySelector('[name="longitude"]')?.value;
      if (!latitude || !longitude) return "Latitude and longitude";
    }
    return "";
  }

  function fieldLabel(control) {
    return control.closest(".field")?.querySelector("span")?.textContent || control.name;
  }

  async function prepareFilePayload(values) {
    const fileInput = fieldsHost.querySelector('[name="file"]');
    const file = fileInput?.files[0];
    if (!file) return true;
    if (file.size > 1024) {
      setStatus("File payloads are limited to 1,024 bytes", "error");
      return false;
    }
    values.filename = values.filename || file.name;
    values.base64_content = await fileToBase64(file);
    return true;
  }

  function fileToBase64(file) {
    return new Promise((resolve, reject) => {
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result).split(",", 2)[1]);
      reader.onerror = () => reject(reader.error);
      reader.readAsDataURL(file);
    });
  }

  function fileToLogoBase64(file) {
    return new Promise((resolve, reject) => {
      if (file.size > 1024 * 1024) {
        reject(new Error("Logo exceeds 1 MB"));
        return;
      }
      const reader = new FileReader();
      reader.onload = () => resolve(String(reader.result).split(",", 2)[1]);
      reader.onerror = () => reject(reader.error);
      reader.readAsDataURL(file);
    });
  }

  async function generateBatch(manual = false) {
    const valuesText = $("#batchValues").value;
    const batchFile = $("#batchFile").files[0];
    if (!valuesText.trim() && !batchFile) {
      if (manual) setStatus("Paste inputs or choose a CSV/XLSX file", "error");
      return;
    }

    const key = apiKeyEnabled ? apiKeyInput.value.trim() : "";
    const form = new FormData();
    if (valuesText.trim()) form.set("values", valuesText);
    if (batchFile) form.set("batch_file", batchFile);
    form.set("size", $("#size").value);
    form.set("recovery", $("#recovery").value);
    if ($("#showLogo").checked) {
      form.set("show_logo", "true");
      if (logoBase64) form.set("logo_png_base64", logoBase64);
      const logoFile = $("#logoUpload").files[0];
      if (logoFile) form.set("logo_file", logoFile);
    } else {
      form.set("show_logo", "false");
    }

    const request = new AbortController();
    lastRequest = request;
    setLoading(true);
    setStatus("Generating batch QR codes…");

    try {
      const headers = {};
      if (key) headers["X-API-Key"] = key;
      const endpoint = apiKeyEnabled ? "/api/v1/batch/" : "/website/api/v1/batch/";
      const response = await fetch(`${endpoint}${activeType}`, {
        method: "POST",
        headers,
        body: form,
        signal: request.signal
      });
      if (!response.ok) {
        const body = await response.json().catch(() => null);
        throw new Error(body?.error?.message || `Batch request failed (${response.status})`);
      }

      batchBlob = await response.blob();
      if (batchBlob.type !== "application/zip") {
        batchBlob = new Blob([batchBlob], { type: "application/zip" });
      }
      batchBlob.name = `qr-batch-${activeType}-${Date.now()}.zip`;
      qrPreview.hidden = true;
      emptyState.hidden = false;
      emptyState.querySelector("strong").textContent = "Batch ready";
      emptyState.querySelector("span").textContent = "Download the ZIP containing PNG files and manifest.csv";
      currentDataUri = "";
      downloadButton.disabled = false;
      copyButton.disabled = true;
      $("#previewMeta").textContent = "ZIP archive";
      setStatus("Ready — download the batch ZIP", "success");
    } catch (error) {
      if (error.name === "AbortError" || lastRequest !== request) return;
      setStatus(error.message, "error");
    } finally {
      if (lastRequest === request) {
        lastRequest = null;
        setLoading(false);
      }
    }
  }

  async function generate(manual = false) {
    if (batchMode) {
      await generateBatch(manual);
      return;
    }
    if (lastRequest) {
      lastRequest.abort();
      lastRequest = null;
    }
    setLoading(false);

    const key = apiKeyEnabled ? apiKeyInput.value.trim() : "";

    const missing = missingRequiredField();
    if (missing) {
      if (manual) setStatus(missing === "Ends must be after Starts" ? missing : `${missing} is required`, "error");
      return;
    }

    const values = collectValues();
    if (activeType === "file") {
      const prepared = await prepareFilePayload(values);
      if (!prepared) return;
    }

    const request = new AbortController();
    lastRequest = request;

    setLoading(true);
    setStatus("Generating QR code…");

    try {
      const headers = { "Content-Type": "application/json" };
      if (key) headers["X-API-Key"] = key;
      const endpoint = apiKeyEnabled ? "/api/v1/qr/" : "/website/api/v1/qr/";
      const response = await fetch(`${endpoint}${activeType}`, {
        method: "POST",
        headers,
        body: JSON.stringify(values),
        signal: request.signal
      });
      const body = await response.json();
      if (!response.ok) {
        throw new Error(body.error?.message || `Request failed (${response.status})`);
      }

      currentDataUri = body.qr_code.data_uri;
      qrPreview.src = currentDataUri;
      qrPreview.hidden = false;
      emptyState.hidden = true;

      if (typeof qrPreview.decode === "function") {
        await qrPreview.decode();
      } else if (!qrPreview.complete) {
        await new Promise((resolve, reject) => {
          qrPreview.onload = resolve;
          qrPreview.onerror = () => reject(new Error("QR preview could not be displayed"));
        });
      }

      if (lastRequest !== request) return;
      downloadButton.disabled = false;
      copyButton.disabled = false;
      qrPreview.tabIndex = 0;
      qrPreview.setAttribute("aria-disabled", "false");
      $("#previewMeta").textContent = `${body.qr_code.size} × ${body.qr_code.size} px`;
      setStatus("Ready — click the QR code to copy or download to save", "success");
    } catch (error) {
      if (error.name === "AbortError" || lastRequest !== request) return;
      setStatus(error.message, "error");
    } finally {
      if (lastRequest === request) {
        lastRequest = null;
        setLoading(false);
      }
    }
  }

  function scheduleGenerate() {
    clearTimeout(debounceTimer);
    debounceTimer = null;
    if (batchMode) {
      if (lastRequest) {
        lastRequest.abort();
        lastRequest = null;
        setLoading(false);
      }
      batchBlob = null;
      downloadButton.disabled = true;
      qrPreview.hidden = true;
      emptyState.hidden = false;
      emptyState.querySelector("strong").textContent = "Batch ready to generate";
      emptyState.querySelector("span").textContent = "Press Generate QR code to create the batch ZIP";
      $("#previewMeta").textContent = "Batch";
      setStatus("Batch inputs changed — press Generate QR code");
      return;
    }
    debounceTimer = setTimeout(() => generate(false), 550);
  }

  function setLoading(loading) {
    loader.hidden = !loading;
    previewStage.setAttribute("aria-busy", String(loading));
    generateButton.disabled = loading;
  }

  function setStatus(message, kind = "") {
    statusMessage.textContent = message;
    statusMessage.className = `status-message${kind ? ` ${kind}` : ""}`;
  }

  function downloadQR() {
    if (batchMode && batchBlob) {
      const link = document.createElement("a");
      link.href = URL.createObjectURL(batchBlob);
      link.download = batchBlob.name;
      document.body.appendChild(link);
      link.click();
      link.remove();
      setTimeout(() => URL.revokeObjectURL(link.href), 1000);
      return;
    }
    if (!currentDataUri) return;
    const link = document.createElement("a");
    link.href = currentDataUri;
    link.download = `qr-${activeType}-${Date.now()}.png`;
    document.body.appendChild(link);
    link.click();
    link.remove();
  }

  function dataUriToBlob(dataUri) {
    const separator = dataUri.indexOf(",");
    if (separator < 0) throw new Error("Invalid QR image data");

    const metadata = dataUri.slice(5, separator);
    const mimeType = metadata.split(";")[0] || "image/png";
    const binary = atob(dataUri.slice(separator + 1));
    const bytes = new Uint8Array(binary.length);
    for (let index = 0; index < binary.length; index += 1) {
      bytes[index] = binary.charCodeAt(index);
    }
    return new Blob([bytes], { type: mimeType });
  }

  async function copyQR() {
    if (!currentDataUri) return;

    if (window.isSecureContext === false) {
      setStatus("Image copying requires HTTPS or localhost. Use Download PNG instead.", "error");
      return;
    }

    if (!navigator.clipboard || typeof navigator.clipboard.write !== "function" || typeof window.ClipboardItem !== "function") {
      setStatus("This browser does not support copying images. Use Download PNG instead.", "error");
      return;
    }

    try {
      const blob = dataUriToBlob(currentDataUri);
      await navigator.clipboard.write([new window.ClipboardItem({ "image/png": blob })]);
      setStatus("QR code copied to clipboard", "success");
    } catch (error) {
      if (error && error.name === "NotAllowedError") {
        setStatus("Clipboard permission denied. Allow clipboard access or use Download PNG.", "error");
      } else {
        setStatus("Could not copy the QR image. Use Download PNG instead.", "error");
      }
    }
  }

  $("#batchValues").addEventListener("input", () => {
    const count = $("#batchValues").value.split(/\r?\n/).filter((line) => line.trim()).length;
    $("#batchLineCount").textContent = `${count} ${count === 1 ? "line" : "lines"}`;
    scheduleGenerate();
  });
  $("#batchFile").addEventListener("change", (event) => {
    $("#batchFileName").textContent = event.target.files[0] ? event.target.files[0].name : "Choose CSV or XLSX";
    scheduleGenerate();
  });

  function setBatchMode(enabled) {
    clearTimeout(debounceTimer);
    debounceTimer = null;
    if (lastRequest) {
      lastRequest.abort();
      lastRequest = null;
      setLoading(false);
    }
    batchMode = enabled;
    batchBlob = null;
    $("#singleModeButton").classList.toggle("active", !enabled);
    $("#batchModeButton").classList.toggle("active", enabled);
    $("#singleModeButton").setAttribute("aria-selected", String(!enabled));
    $("#batchModeButton").setAttribute("aria-selected", String(enabled));
    $("#formFields").classList.toggle("hidden", enabled);
    $("#batchFields").classList.toggle("hidden", !enabled);
    $("#batchValueHint").textContent = activeType === "geolocation"
      ? "Pasted lines may use latitude,longitude,label. CSV/XLSX should use latitude, longitude, and label columns."
      : activeType === "wifi"
        ? "Pasted lines may use ssid,password,security,hidden. CSV/XLSX should use ssid, password, security, and hidden columns."
        : "CSV/XLSX should use existing API field names as column headers.";
    qrPreview.hidden = true;
    qrPreview.removeAttribute("src");
    qrPreview.tabIndex = -1;
    qrPreview.setAttribute("aria-disabled", "true");
    emptyState.hidden = false;
    emptyState.querySelector("strong").textContent = "Your QR code appears here";
    emptyState.querySelector("span").textContent = enabled ? "Add batch inputs to get started" : "Add your content to get started";
    currentDataUri = "";
    downloadButton.disabled = true;
    copyButton.disabled = true;
    $("#downloadButton span:last-child").textContent = enabled ? "Download ZIP" : "Download PNG";
    liveBadge.textContent = enabled ? "Manual" : "Live";
  }

  $("#singleModeButton").addEventListener("click", () => setBatchMode(false));
  $("#batchModeButton").addEventListener("click", () => setBatchMode(true));

  function selectType(type) {
    const button = document.querySelector(`.type-button[data-type="${type}"]`);
    if (!button) return;

    if (lastRequest) {
      lastRequest.abort();
      lastRequest = null;
    }
    setLoading(false);

    document.querySelectorAll(".type-button").forEach((item) => item.classList.remove("active"));
    button.classList.add("active");
    document.querySelectorAll(".type-button").forEach((item) => item.setAttribute("aria-pressed", String(item === button)));
    activeType = type;
    $("#typeTitle").textContent = typeLabels[activeType];
    qrPreview.hidden = true;
    qrPreview.removeAttribute("src");
    qrPreview.tabIndex = -1;
    qrPreview.setAttribute("aria-disabled", "true");
    emptyState.hidden = false;
    currentDataUri = "";
    downloadButton.disabled = true;
    copyButton.disabled = true;
    setStatus("Choose the details for your QR code");
    renderForm();
    if (batchMode) setBatchMode(true);
  }

  document.querySelectorAll(".type-button").forEach((button) => {
    button.addEventListener("click", () => selectType(button.dataset.type));
  });

  typeSelect.addEventListener("change", () => {
    if (typeSelect.value) selectType(typeSelect.value);
  });

  function syncResponsiveTypeNav() {
    const buttons = Array.from(typeNav.querySelectorAll(".type-button"));
    if (!buttons.length) return;

    buttons.forEach((button) => button.hidden = false);
    typeMenu.hidden = true;
    typeSelect.replaceChildren();

    const availableWidth = typeNav.clientWidth;
    if (availableWidth <= 0) return;

    const gap = parseFloat(getComputedStyle(typeNav).columnGap)
      || parseFloat(getComputedStyle(typeNav).gap)
      || 4;
    let naturalWidth = 0;
    buttons.forEach((button, index) => {
      naturalWidth += button.offsetWidth + (index > 0 ? gap : 0);
    });
    if (naturalWidth <= availableWidth) return;

    typeMenu.hidden = false;
    const menuWidth = typeMenu.offsetWidth || 132;
    let usedWidth = 0;
    let visibleCount = 0;

    buttons.forEach((button) => {
      const separatorWidth = visibleCount > 0 ? gap : 0;
      if (usedWidth + separatorWidth + button.offsetWidth + gap + menuWidth <= availableWidth) {
        usedWidth += separatorWidth + button.offsetWidth;
        visibleCount++;
      }
    });

    if (visibleCount === buttons.length) {
      typeMenu.hidden = true;
      return;
    }

    const overflowTypes = [];
    buttons.forEach((button, index) => {
      if (index >= visibleCount) {
        button.hidden = true;
        overflowTypes.push({
          value: button.dataset.type,
          label: typeLabels[button.dataset.type]
        });
      }
    });

    const placeholder = document.createElement("option");
    placeholder.value = "";
    placeholder.textContent = "More types";
    placeholder.disabled = true;
    typeSelect.appendChild(placeholder);
    overflowTypes.forEach(({ value, label }) => {
      const option = document.createElement("option");
      option.value = value;
      option.textContent = label;
      typeSelect.appendChild(option);
    });

    if (overflowTypes.some(({ value }) => value === activeType)) {
      typeSelect.value = activeType;
    } else {
      typeSelect.value = "";
    }
  }

  $("#size").addEventListener("input", (event) => {
    $("#sizeOutput").textContent = `${event.target.value} px`;
    $("#previewMeta").textContent = `${event.target.value} × ${event.target.value} px`;
    if (batchMode) scheduleGenerate();
  });

  $("#recovery").addEventListener("change", () => {
    if (batchMode) scheduleGenerate();
  });

  $("#showLogo").addEventListener("change", (event) => {
    $("#logoUploadWrap").classList.toggle("hidden", !event.target.checked);
    scheduleGenerate();
  });

  $("#logoUpload").addEventListener("change", async (event) => {
    const file = event.target.files[0];
    if (!file) {
      logoBase64 = "";
      $("#logoUploadName").textContent = "Choose a PNG logo";
      scheduleGenerate();
      return;
    }
    try {
      logoBase64 = await fileToLogoBase64(file);
      $("#logoUploadName").textContent = file.name;
      scheduleGenerate();
    } catch (error) {
      logoBase64 = "";
      event.target.value = "";
      $("#logoUploadName").textContent = "Choose a PNG logo";
      setStatus(error.message, "error");
    }
  });

  $("#saveKey").addEventListener("click", () => {
    const key = apiKeyInput.value.trim();
    if (!key) {
      keyStatus.className = "status-dot";
      keyStatus.title = "No API key entered";
      setStatus("API key cleared", "error");
      return;
    }
    keyStatus.className = "status-dot online";
    keyStatus.title = "API key ready for this page";
    if (batchMode) {
      batchBlob = null;
      downloadButton.disabled = true;
      setStatus("API key ready — press Generate QR code", "success");
      return;
    }
    setStatus("API key ready — generate a QR code", "success");
    generate(false);
  });

  apiKeyInput.addEventListener("keydown", (event) => {
    if (event.key === "Enter") $("#saveKey").click();
  });

  generateButton.addEventListener("click", () => generate(true));
  downloadButton.addEventListener("click", downloadQR);
  copyButton.addEventListener("click", copyQR);
  qrPreview.addEventListener("click", copyQR);
  qrPreview.addEventListener("keydown", (event) => {
    if (event.key === "Enter" || event.key === " ") {
      event.preventDefault();
      copyQR();
    }
  });

  if (!apiKeyEnabled) {
    apiKeyInput.value = "";
  }

  renderForm();
  syncResponsiveTypeNav();
  window.addEventListener("resize", () => {
    window.requestAnimationFrame(syncResponsiveTypeNav);
  });
  if ("ResizeObserver" in window) {
    new ResizeObserver(syncResponsiveTypeNav).observe(typeNav);
  }
})();
