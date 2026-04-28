// Load large admin page sections from static HTML partials before Vue mounts.
(function bootstrapAdminPartials() {
  const placeholders = Array.from(
    document.querySelectorAll("[data-admin-partial]")
  );

  if (!placeholders.length) {
    window.adminPartialsReady = Promise.resolve();
    return;
  }

  function escapeHtml(value) {
    return String(value)
      .replaceAll("&", "&amp;")
      .replaceAll("<", "&lt;")
      .replaceAll(">", "&gt;")
      .replaceAll('"', "&quot;")
      .replaceAll("'", "&#39;");
  }

  async function loadPartial(placeholder) {
    const url = placeholder.getAttribute("data-admin-partial");
    if (!url) {
      placeholder.remove();
      return;
    }

    try {
      const response = await fetch(url, { credentials: "same-origin" });
      if (!response.ok) {
        throw new Error("HTTP " + response.status);
      }

      const html = await response.text();
      placeholder.insertAdjacentHTML("beforebegin", html);
      placeholder.remove();
    } catch (error) {
      console.error("Failed to load admin partial:", url, error);
      placeholder.outerHTML =
        '<div class="console-panel mx-6 my-4 border border-amber-200 bg-amber-50 px-4 py-3 text-sm text-amber-700">' +
        '<div class="font-medium">页面片段加载失败</div>' +
        '<div class="mt-1">' +
        escapeHtml(url) +
        "</div>" +
        "</div>";
    }
  }

  window.adminPartialsReady = Promise.all(placeholders.map(loadPartial)).then(
    function onReady() {
      return undefined;
    }
  );
})();
