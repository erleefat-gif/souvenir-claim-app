// Shared shell, request and formatting methods.
window.adminDashboardCoreMethods = {
    pushToast(text, type = "info") {
      const id = ++this.toastSeed;
      this.toasts.push({ id, text, type });
      window.setTimeout(() => {
        this.toasts = this.toasts.filter((toast) => toast.id !== id);
      }, 3200);
    },
    showMessage(text, color) {
      const type = color === "green" ? "success" : color === "red" ? "error" : "info";
      this.pushToast(text, type);
    },
    restoreSidebarState() {
      try {
        this.sidebarCollapsed = window.localStorage.getItem(sidebarStorageKey) === "1";
      } catch (error) {
        this.sidebarCollapsed = false;
      }
    },
    persistSidebarState() {
      try {
        window.localStorage.setItem(sidebarStorageKey, this.sidebarCollapsed ? "1" : "0");
      } catch (error) {
        // ignore storage failure
      }
    },
    toggleSidebar() {
      this.sidebarCollapsed = !this.sidebarCollapsed;
      this.persistSidebarState();
    },
    toggleSidebarOnMobile() {
      this.sidebarHidden = !this.sidebarHidden;
    },
    resolveRequestUrl(url) {
      if (!window.appRuntime || typeof url !== "string" || !url.startsWith("/")) {
        return url;
      }
      if (url === "/admin" || url.startsWith("/admin/")) {
        return window.appRuntime.adminApiUrl(url);
      }
      return window.appRuntime.apiUrl(url);
    },
    async request(url, options = {}) {
      const requestUrl = this.resolveRequestUrl(url);

      const headers = { ...options.headers };
      // 自动从 Cookie 中提取并注入 CSRF Token
      if (!options.method || options.method.toUpperCase() !== "GET") {
        const match = document.cookie.match(/(^|;)\s*XSRF-TOKEN\s*=\s*([^;]+)/);
        if (match) {
          headers["X-CSRF-Token"] = decodeURIComponent(match[2]);
        }
      }

      const response = await fetch(requestUrl, {
        credentials: "include",
        ...options,
        headers: {
          ...options.headers,
          ...headers,
        },
      });
      if (response.status === 401) {
        window.location.href = window.appRuntime ? window.appRuntime.adminUrl("/admin/login") : "/admin/login";
        throw new Error("登录已失效，请重新登录");
      }

      const contentType = response.headers.get("content-type") || "";
      let payload = null;
      if (contentType.includes("application/json")) {
        payload = await response.json();
      } else {
        payload = await response.text();
      }

      if (!response.ok) {
        if (payload && typeof payload === "object") {
          const error = new Error(payload.error || payload.message || "请求失败");
          error.payload = payload;
          throw error;
        }
        if (typeof payload === "string" && payload.trim()) {
          throw new Error(payload.trim());
        }
        throw new Error("请求失败");
      }

      return payload;
    },
    extractDownloadFilename(response, fallback) {
      const disposition = response.headers.get("content-disposition") || "";
      const utf8Match = disposition.match(/filename\*=UTF-8''([^;]+)/i);
      if (utf8Match && utf8Match[1]) {
        try {
          return decodeURIComponent(utf8Match[1]);
        } catch (error) {
          console.warn("解析导出文件名失败:", error);
        }
      }
      const plainMatch = disposition.match(/filename="?([^";]+)"?/i);
      if (plainMatch && plainMatch[1]) {
        return plainMatch[1];
      }
      return fallback;
    },
    async download(url, fallbackFilename) {
      const requestUrl = this.resolveRequestUrl(url);
      const response = await fetch(requestUrl, {
        credentials: "include",
      });

      if (response.status === 401) {
        window.location.href = window.appRuntime ? window.appRuntime.adminUrl("/admin/login") : "/admin/login";
        throw new Error("登录已失效，请重新登录");
      }

      if (!response.ok) {
        const contentType = response.headers.get("content-type") || "";
        let message = "下载失败";
        if (contentType.includes("application/json")) {
          const payload = await response.json();
          message = payload.error || payload.message || message;
        } else {
          const text = await response.text();
          if (text.trim()) {
            message = text.trim();
          }
        }
        throw new Error(message);
      }

      const blob = await response.blob();
      const objectUrl = URL.createObjectURL(blob);
      const anchor = document.createElement("a");
      anchor.href = objectUrl;
      anchor.download = this.extractDownloadFilename(response, fallbackFilename);
      document.body.appendChild(anchor);
      anchor.click();
      anchor.remove();
      window.setTimeout(() => URL.revokeObjectURL(objectUrl), 1000);
    },
    rememberUsers(users = []) {
      users.forEach((user) => {
        if (!user || !user.id) {
          return;
        }
        this.knownUsers[user.id] = {
          id: user.id,
          username: user.username || "",
          email: user.email || "",
          department: user.department || "",
        };
      });
    },
    formatActivityDateTime(value) {
      const normalized = String(value || "").trim();
      return normalized || "-";
    },
    formatActivityWindow(activity) {
      if (!activity || typeof activity !== "object") {
        return "未设置";
      }
      const start = this.formatActivityDateTime(activity.start_at);
      const end = this.formatActivityDateTime(activity.end_at);
      if (start === "-" && end === "-") {
        return "未设置";
      }
      if (start !== "-" && end !== "-") {
        return `${start} 至 ${end}`;
      }
      if (start !== "-") {
        return `开始：${start}`;
      }
      return `结束：${end}`;
    },
    formatActivityName(activity) {
      if (!activity || typeof activity !== "object") {
        return "-";
      }
      return String(activity.title || "").trim() || "未命名活动";
    },
    normalizeEmailProviderKey(value) {
      const normalized = String(value || "").trim().toLowerCase();
      return Object.prototype.hasOwnProperty.call(emailProviderPresetMap, normalized) ? normalized : defaultEmailProviderKey;
    },
    emailSecurityModeLabel(mode) {
      const normalized = String(mode || "").trim().toLowerCase();
      if (!normalized) {
        return "请手动选择";
      }
      if (normalized === "ssl") {
        return "SSL / TLS";
      }
      if (normalized === "none") {
        return "不加密";
      }
      return "STARTTLS";
    },
    buildEmailConfigState(data = {}) {
      return {
        ...this.emailConfig,
        ...data,
        provider_key: this.normalizeEmailProviderKey(data.provider_key),
      };
    },
    applyEmailProviderPreset(providerKey) {
      const normalizedProviderKey = this.normalizeEmailProviderKey(providerKey);
      if (normalizedProviderKey === defaultEmailProviderKey) {
        this.emailConfig = {
          ...this.emailConfig,
          provider_key: defaultEmailProviderKey,
        };
        return;
      }
      const preset = emailProviderPresetMap[normalizedProviderKey] || emailProviderPresetMap[defaultEmailProviderKey];
      this.emailConfig = {
        ...this.emailConfig,
        provider_key: normalizedProviderKey,
        host: preset.host,
        port: preset.port,
        security_mode: preset.security_mode,
      };
    },
    syncEmailProviderFromConnectionFields() {
      const currentProviderKey = this.normalizeEmailProviderKey(this.emailConfig.provider_key);
      if (currentProviderKey === defaultEmailProviderKey) {
        this.emailConfig = {
          ...this.emailConfig,
          provider_key: defaultEmailProviderKey,
        };
        return;
      }
      const preset = emailProviderPresetMap[currentProviderKey];
      const currentHost = String(this.emailConfig.host || "").trim().toLowerCase();
      const currentPort = Number.parseInt(this.emailConfig.port, 10);
      const currentSecurityMode = String(this.emailConfig.security_mode || "").trim().toLowerCase();
      const matchesPreset = preset
        && currentHost === String(preset.host || "").trim().toLowerCase()
        && currentPort === Number(preset.port || 0)
        && currentSecurityMode === String(preset.security_mode || "").trim().toLowerCase();
      if (!matchesPreset) {
        this.emailConfig = {
          ...this.emailConfig,
          provider_key: defaultEmailProviderKey,
        };
      }
    },
    friendlyEmailConfigErrorMessage(error) {
      const rawMessage = String((error && error.message) || "测试邮件发送失败").trim() || "测试邮件发送失败";
      if (/503.*mailfrom first/i.test(rawMessage)) {
        return `${rawMessage}。请确认：1. SMTP 用户名填写的是完整邮箱地址；2. 发件人邮箱与 SMTP 认证账号保持一致；3. 当前邮箱已开启 SMTP 服务；4. 使用的是授权码 / 安全码，而不是邮箱登录密码。`;
      }
      if (/(535|auth|authentication|authenticate|认证|用户名和密码|username and password)/i.test(rawMessage)) {
        return `${rawMessage}。请确认填写的是 SMTP 授权码 / 安全码 / 独立密码，而不是邮箱登录密码。`;
      }
      return rawMessage;
    },
    activityStatusClass(activity) {
      const status = String((activity && activity.status) || "").trim();
      if (status === "published") {
        return "bg-emerald-100 text-emerald-700";
      }
      if (status === "offline") {
        return "bg-amber-100 text-amber-700";
      }
      if (status === "archived") {
        return "bg-slate-100 text-slate-700";
      }
      return "bg-blue-100 text-blue-700";
    },
    activityAvailabilityText(activity) {
      if (!activity || typeof activity !== "object") {
        return "-";
      }
      return String(activity.availability_label || "").trim() || "可访问";
    },
    normalizeActivityWorkbenchTab(tab) {
      const normalized = String(tab || "").trim().toLowerCase();
      return validActivityWorkbenchTabs.has(normalized) ? normalized : "basic";
    },
    normalizeConfigSection(section) {
      const normalized = String(section || "").trim().toLowerCase();
      return validConfigSections.has(normalized) ? normalized : "business";
    },
    activityWorkbenchTabLabel(tab) {
      return this.activityWorkbenchTabOptions.find((option) => option.value === this.normalizeActivityWorkbenchTab(tab))?.label || "基础信息";
    },
    configSectionLabel(section) {
      return this.configSectionOptions.find((option) => option.value === this.normalizeConfigSection(section))?.label || "业务设置";
    },
    resetLinkDetailState() {
      this.linkDetail = emptyLinkDetail();
      this.linkEditForm = defaultLinkEditForm();
    },
    resetActivityWorkbenchState() {
      this.activityWorkbench = emptyActivityWorkbench();
      this.activityFormTarget = emptyActivitySummary();
      this.activityFormConfig = emptyActivityFormConfig();
      this.activityDeliveryConfig = emptyActivityDeliveryConfig();
      this.activityDeliverySummary = defaultActivityDeliverySummary();
      this.activityDeliveryRecipientSummary = defaultActivityDeliveryRecipientSummary();
      this.activityDeliveryRecipients = [];
      this.activityDeliveryBatches = [];
      this.activityDeliveryItems = [];
      this.selectedActivityDeliveryBatchId = "";
      this.activityDeliveryTemplateVariables = [];
      this.activityDeliveryTestRecipient = "";
      this.activityDeliveryManualRecipient = emptyActivityDeliveryManualRecipient();
      this.activityDeliveryBulkContent = "";
      this.activityDeliveryBulkResult = null;
      this.activityDeliveryUserSearchKeyword = "";
      this.activityDeliveryUserResults = [];
      this.activityDeliverySelectedImportedUserIds = [];
      this.isLoadingActivityDelivery = false;
      this.isLoadingActivityDeliveryRecipients = false;
      this.isSavingActivityDelivery = false;
      this.isSendingActivityDelivery = false;
      this.isTestingActivityDelivery = false;
      this.isSavingActivityDeliveryManualRecipient = false;
      this.isSavingActivityDeliveryBulkRecipients = false;
      this.isSearchingActivityDeliveryUsers = false;
      this.isAddingActivityDeliveryImportedUsers = false;
      this.busyActivityDeliveryRecipientId = 0;
      this.busyActivityDeliveryRecipientAction = "";
      this.isLoadingActivityForm = false;
      this.isSavingActivityForm = false;
    },
    findActivityByID(activityId) {
      const normalizedId = Number.parseInt(activityId, 10);
      if (!Number.isInteger(normalizedId) || normalizedId < 1) {
        return null;
      }
      return this.activities.find((activity) => activity.id === normalizedId) || null;
    },
    mergeActivityRecord(activity) {
      if (!activity || !activity.id) {
        return;
      }
      const nextActivity = {
        ...emptyActivitySummary(),
        ...activity,
      };
      const index = this.activities.findIndex((item) => item.id === nextActivity.id);
      if (index === -1) {
        this.activities = [nextActivity, ...this.activities];
        return;
      }
      const nextList = [...this.activities];
      nextList[index] = {
        ...nextList[index],
        ...nextActivity,
      };
      this.activities = nextList;
    },
    parseHashRoute() {
      const hash = String(window.location.hash || "").replace(/^#/, "");
      const normalizedHash = hash.startsWith("/") ? hash : `/${hash}`;
      const [pathPart, queryPart = ""] = normalizedHash.split("?");
      const segments = pathPart.split("/").filter(Boolean);
      return {
        hash: normalizedHash,
        segments,
        query: new URLSearchParams(queryPart),
      };
    },
    buildHashRoute(path, query = {}) {
      const normalizedPath = String(path || "")
        .replace(/^#?\/?/, "")
        .replace(/\/+/g, "/")
        .replace(/\/$/, "");
      const params = new URLSearchParams();
      Object.entries(query || {}).forEach(([key, value]) => {
        const normalizedValue = value === null || value === undefined ? "" : String(value).trim();
        if (normalizedValue) {
          params.set(key, normalizedValue);
        }
      });
      const suffix = params.toString();
      return `#/${normalizedPath}${suffix ? `?${suffix}` : ""}`;
    },
    replaceHashRoute(nextHash) {
      if (!nextHash) {
        return;
      }
      if (window.location.hash === nextHash) {
        this.handleHashChange();
        return;
      }
      window.location.hash = nextHash;
    },
    navigateToConfigSection(section = "business") {
      const normalizedSection = this.normalizeConfigSection(section);
      this.replaceHashRoute(this.buildHashRoute(`config/${normalizedSection}`));
    },
    navigateToActivitySection(activityOrId, section = "basic", query = {}) {
      const activityId = Number.parseInt(
        typeof activityOrId === "object" && activityOrId !== null ? activityOrId.id : activityOrId,
        10,
      );
      if (!Number.isInteger(activityId) || activityId < 1) {
        this.replaceHashRoute(this.buildHashRoute("activities"));
        return;
      }
      const normalizedSection = this.normalizeActivityWorkbenchTab(section);
      this.replaceHashRoute(this.buildHashRoute(`activities/${activityId}/${normalizedSection}`, query));
    },
    openActivitySubmissions(activity) {
      const activityId = Number.parseInt(activity && activity.id, 10);
      this.replaceHashRoute(this.buildHashRoute("submissions", activityId > 0 ? { activity_id: activityId } : {}));
    },
    openActivityAnalytics(activity) {
      const activityId = Number.parseInt(activity && activity.id, 10);
      this.replaceHashRoute(this.buildHashRoute("analytics", activityId > 0 ? { activity_id: activityId } : {}));
    },
    submissionWorkflowClass(status) {
      const normalized = String(status || "").trim();
      if (normalized === "processing") {
        return "bg-amber-100 text-amber-700";
      }
      if (normalized === "completed") {
        return "bg-emerald-100 text-emerald-700";
      }
      if (normalized === "rejected") {
        return "bg-red-100 text-red-700";
      }
      if (normalized === "archived") {
        return "bg-slate-100 text-slate-700";
      }
      return "bg-blue-100 text-blue-700";
    },
    formatSubmissionTags(tags) {
      return Array.isArray(tags) ? tags.filter(Boolean).join("、") : "";
    },
    parseSubmissionTagsText(text) {
      return String(text || "")
        .split(/[,\n，]+/)
        .map((item) => item.trim())
        .filter(Boolean);
    },
};
