(function () {
  function normalizeBase(value) {
    return String(value || "").trim().replace(/\/+$/, "");
  }

  function ensurePath(path) {
    const value = String(path || "").trim();
    if (!value) {
      return "/";
    }
    if (/^https?:\/\//i.test(value)) {
      return value;
    }
    return value.startsWith("/") ? value : `/${value}`;
  }

  function join(base, path) {
    const normalizedPath = ensurePath(path);
    if (/^https?:\/\//i.test(normalizedPath)) {
      return normalizedPath;
    }
    return base ? `${base}${normalizedPath}` : normalizedPath;
  }

  function resolveLinkHash() {
    const params = new URLSearchParams(window.location.search);
    const queryHash = params.get("link_hash");
    if (queryHash) {
      return queryHash.trim();
    }

    const segments = window.location.pathname.split("/").filter(Boolean);
    if (segments[0] === "claim" && segments[1]) {
      return decodeURIComponent(segments[1]);
    }
    return "";
  }

  function readInjectedConfig() {
    return window.__APP_CONFIG__ || {};
  }

  function readApiBaseUrl() {
    const injected = readInjectedConfig();
    return normalizeBase(injected.API_BASE_URL || window.APP_API_BASE_URL);
  }

  function readFrontendBaseUrl() {
    const injected = readInjectedConfig();
    return normalizeBase(injected.FRONTEND_BASE_URL || window.APP_FRONTEND_BASE_URL);
  }

  function readAdminFrontendBaseUrl() {
    const injected = readInjectedConfig();
    return normalizeBase(
      injected.ADMIN_FRONTEND_BASE_URL || window.APP_ADMIN_FRONTEND_BASE_URL || readFrontendBaseUrl()
    );
  }

  function readAdminBasePath() {
    const injected = readInjectedConfig();
    const resolved = ensurePath(injected.ADMIN_BASE_PATH || window.APP_ADMIN_BASE_PATH || "/admin");
    return resolved === "/" ? "/admin" : resolved.replace(/\/+$/, "");
  }

  function normalizeAdminPath(path) {
    const normalizedPath = ensurePath(path);
    if (/^https?:\/\//i.test(normalizedPath)) {
      return normalizedPath;
    }

    const adminBasePath = readAdminBasePath();
    if (normalizedPath === "/admin") {
      return adminBasePath;
    }
    if (normalizedPath.startsWith("/admin/")) {
      return `${adminBasePath}${normalizedPath.slice("/admin".length)}`;
    }
    if (normalizedPath === "/login") {
      return `${adminBasePath}/login`;
    }
    if (normalizedPath === "/") {
      return adminBasePath;
    }
    return normalizedPath;
  }

  window.appRuntime = {
    get apiBaseUrl() {
      return readApiBaseUrl();
    },
    get frontendBaseUrl() {
      return readFrontendBaseUrl();
    },
    get adminFrontendBaseUrl() {
      return readAdminFrontendBaseUrl();
    },
    get adminBasePath() {
      return readAdminBasePath();
    },
    apiUrl(path) {
      return join(readApiBaseUrl(), path);
    },
    adminApiUrl(path) {
      return join(readApiBaseUrl(), normalizeAdminPath(path));
    },
    frontendUrl(path) {
      return join(readFrontendBaseUrl(), path);
    },
    adminUrl(path) {
      return join(readAdminFrontendBaseUrl(), normalizeAdminPath(path));
    },
    resolveLinkHash,
    currentPageUrl(linkHash) {
      const current = new URL(window.location.href);
      if (linkHash) {
        current.searchParams.set("link_hash", linkHash);
      }
      return current.pathname + current.search;
    },
  };
})();
