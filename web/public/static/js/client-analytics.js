(function () {
  const STORAGE_KEY = "souvenir_claim_device_id";
  let memoryDeviceId = "";
  let accessReported = false;
  const reportedActivityEvents = Object.create(null);

  function normalize(value) {
    return String(value || "").trim();
  }

  function apiUrl(path) {
    return window.appRuntime ? window.appRuntime.apiUrl(path) : path;
  }

  function resolveLinkHash() {
    if (window.appRuntime && typeof window.appRuntime.resolveLinkHash === "function") {
      return normalize(window.appRuntime.resolveLinkHash());
    }

    const params = new URLSearchParams(window.location.search);
    const queryHash = normalize(params.get("link_hash"));
    if (queryHash) {
      return queryHash;
    }

    const parts = window.location.pathname.split("/").filter(Boolean);
    if (parts[0] === "claim" && parts[1]) {
      return normalize(decodeURIComponent(parts[1]));
    }
    return "";
  }

  function currentPageUrl(linkHash) {
    if (window.appRuntime && typeof window.appRuntime.currentPageUrl === "function") {
      return normalize(window.appRuntime.currentPageUrl(linkHash));
    }

    const current = new URL(window.location.href);
    if (linkHash) {
      current.searchParams.set("link_hash", linkHash);
    }
    return `${current.pathname}${current.search}`;
  }

  function generateDeviceId() {
    if (window.crypto && typeof window.crypto.randomUUID === "function") {
      return window.crypto.randomUUID().replace(/-/g, "");
    }

    if (window.crypto && typeof window.crypto.getRandomValues === "function") {
      const bytes = new Uint8Array(16);
      window.crypto.getRandomValues(bytes);
      return Array.from(bytes, (byte) => byte.toString(16).padStart(2, "0")).join("");
    }

    return `fallback${Date.now().toString(16)}${Math.random().toString(16).slice(2, 18)}`;
  }

  function readStoredDeviceId() {
    if (memoryDeviceId) {
      return memoryDeviceId;
    }

    try {
      const stored = normalize(window.localStorage.getItem(STORAGE_KEY));
      if (stored) {
        memoryDeviceId = stored;
        return stored;
      }
    } catch (error) {
      // 忽略 localStorage 不可用的情况，回退到内存态。
    }

    return "";
  }

  function getDeviceId() {
    const existing = readStoredDeviceId();
    if (existing) {
      return existing;
    }

    const nextId = generateDeviceId();
    memoryDeviceId = nextId;

    try {
      window.localStorage.setItem(STORAGE_KEY, nextId);
    } catch (error) {
      // localStorage 不可用时保留内存态，不阻塞页面使用。
    }

    return nextId;
  }

  function readPageMeta() {
    const meta = window.__CLIENT_ANALYTICS_PAGE__ || {};
    return {
      pageTemplate: normalize(meta.pageTemplate),
      pageStage: normalize(meta.pageStage),
    };
  }

  function getClientContext() {
    return {
      device_id: getDeviceId(),
    };
  }

  async function postJSON(path, payload) {
    await fetch(apiUrl(path), {
      method: "POST",
      credentials: "same-origin",
      keepalive: true,
      headers: {
        "Content-Type": "application/json",
      },
      body: JSON.stringify(payload),
    });
  }

  async function reportAccessEvent() {
    if (accessReported) {
      return false;
    }

    const linkHash = resolveLinkHash();
    if (!linkHash) {
      return false;
    }

    accessReported = true;
    const meta = readPageMeta();
    const payload = {
      device_id: getDeviceId(),
      link_hash: linkHash,
      page_template: meta.pageTemplate,
      page_path: currentPageUrl(linkHash),
    };

    try {
      await postJSON("/api/access-events", payload);
      return true;
    } catch (error) {
      return false;
    }
  }

  async function reportActivityEvent(eventType) {
    const normalizedType = normalize(eventType).toLowerCase();
    if (!normalizedType || reportedActivityEvents[normalizedType]) {
      return false;
    }

    const linkHash = resolveLinkHash();
    if (!linkHash) {
      return false;
    }

    reportedActivityEvents[normalizedType] = true;
    const meta = readPageMeta();
    const payload = {
      device_id: getDeviceId(),
      link_hash: linkHash,
      page_template: meta.pageTemplate,
      page_path: currentPageUrl(linkHash),
      event_type: normalizedType,
    };

    try {
      await postJSON("/api/activity-events", payload);
      return true;
    } catch (error) {
      return false;
    }
  }

  function reportFormStartEvent() {
    return reportActivityEvent("form_start");
  }

  function init() {
    void reportAccessEvent();
  }

  window.clientAnalytics = {
    storageKey: STORAGE_KEY,
    getDeviceId,
    getClientContext,
    getPageMeta: readPageMeta,
    reportAccessEvent,
    reportFormStartEvent,
    reportActivityEvent,
  };

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", init, { once: true });
  } else {
    init();
  }
})();
