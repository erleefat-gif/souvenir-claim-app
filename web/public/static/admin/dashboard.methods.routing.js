// Route resolution and activity-wide loading methods.
window.adminDashboardRoutingMethods = {
    applyActivityDefaults(activityId) {
      const normalizedId = Number.parseInt(activityId, 10);
      if (!Number.isInteger(normalizedId) || normalizedId < 1) {
        return;
      }
      const activity = this.activities.find((item) => item.id === normalizedId);
      if (!activity) {
        return;
      }
      this.linkGenerator.activityId = String(activity.id);
      this.linkGenerator.expireDays = activity.default_expire_days || this.linkGenerator.expireDays;
      this.linkGenerator.maxSubmissions = activity.default_max_submissions || this.linkGenerator.maxSubmissions;
      this.linkGenerator.pageTemplate = activity.page_template || this.linkGenerator.pageTemplate;
      this.linkGenerator.templateVersionID = this.ensureTemplateSelection(
        activity.default_template_version_id || activity.template_version_id,
        activity.page_template,
      );
    },
    buildSubmissionQuery({ includePaging = true, page = this.submissionPagination.current } = {}) {
      const params = new URLSearchParams();
      if (includePaging) {
        params.set("page", String(page));
        params.set("pageSize", String(this.submissionPagination.pageSize));
      }

      const {
        keyword,
        model,
        activity_id: activityId,
        workflow_status: workflowStatus,
        assignee_name: assigneeName,
        tag,
        dateFrom,
        dateTo,
      } = this.submissionFilters;
      if (keyword) {
        params.set("keyword", keyword);
      }
      if (model) {
        params.set("model", model);
      }
      if (activityId) {
        params.set("activity_id", activityId);
      }
      if (workflowStatus) {
        params.set("workflow_status", workflowStatus);
      }
      if (assigneeName) {
        params.set("assignee_name", assigneeName);
      }
      if (tag) {
        params.set("tag", tag);
      }
      if (dateFrom) {
        params.set("dateFrom", dateFrom);
      }
      if (dateTo) {
        params.set("dateTo", dateTo);
      }

      return params.toString();
    },
    buildAccessAnalyticsQuery({ includePaging = true, page = this.accessAnalyticsPagination.current } = {}) {
      const params = new URLSearchParams();
      if (includePaging) {
        params.set("page", String(page));
        params.set("pageSize", String(this.accessAnalyticsPagination.pageSize));
      }

      const { linkHash, pageTemplate, activity_id: activityId, delivery_scope: deliveryScope, dateFrom, dateTo } = this.accessAnalyticsFilters;
      if (linkHash) {
        params.set("linkHash", linkHash);
      }
      if (pageTemplate) {
        params.set("pageTemplate", pageTemplate);
      }
      if (activityId) {
        params.set("activity_id", activityId);
      }
      if (deliveryScope) {
        params.set("delivery_scope", deliveryScope);
      }
      if (dateFrom) {
        params.set("dateFrom", dateFrom);
      }
      if (dateTo) {
        params.set("dateTo", dateTo);
      }

      return params.toString();
    },
    formatSubmissionField(value, max = 20) {
      if (!value) {
        return "-";
      }
      const normalized = String(value).trim();
      return normalized.length > max ? `${normalized.slice(0, max)}...` : normalized;
    },
    formatClientDimension(value) {
      const normalized = String(value || "").trim();
      if (!normalized || normalized === "unknown") {
        return "未知";
      }
      return normalized;
    },
    formatDeviceType(value) {
      const normalized = String(value || "").trim().toLowerCase();
      if (!normalized || normalized === "unknown") {
        return "未知";
      }
      if (normalized === "desktop") {
        return "桌面端";
      }
      if (normalized === "mobile") {
        return "移动端";
      }
      if (normalized === "tablet") {
        return "平板端";
      }
      if (normalized === "bot") {
        return "爬虫";
      }
      return normalized;
    },
    formatSubmissionAnalyticsCount(submission, fieldName) {
      if (!submission || typeof submission !== "object") {
        return "-";
      }
      if ((fieldName === "same_device_submission_count" || fieldName === "same_device_access_count")
        && !String(submission.client_device_id || "").trim()) {
        return "-";
      }
      if (fieldName === "same_ip_access_count" && !String(submission.ip_address || "").trim()) {
        return "-";
      }
      return String(Number(submission[fieldName] || 0));
    },
    formatSubmissionSourceTemplate(submission) {
      if (!submission || typeof submission !== "object") {
        return "-";
      }
      if (submission.source_page_template_label) {
        return submission.source_page_template_label;
      }
      if (submission.source_page_template) {
        return submission.source_page_template;
      }
      return "未关联链接";
    },
    formatSubmissionLinkedUser(submission) {
      if (!submission || typeof submission !== "object") {
        return "-";
      }
      const userId = Number.parseInt(submission.linked_user_id, 10);
      const username = String(submission.linked_username || "").trim();
      if (Number.isInteger(userId) && userId > 0 && username) {
        return `#${userId} ${username}`;
      }
      if (username) {
        return username;
      }
      if (Number.isInteger(userId) && userId > 0) {
        return `#${userId}`;
      }
      return "-";
    },
    formatAnalyticsDeviceCode(device) {
      if (!device || typeof device !== "object") {
        return "-";
      }
      return String(device.device_code || "").trim() || "-";
    },
    accessAnalyticsRate(numerator, denominator) {
      const base = Number(denominator || 0);
      if (!base) {
        return "0%";
      }
      return `${((Number(numerator || 0) / base) * 100).toFixed(1)}%`;
    },
    normalizeAccessAnalyticsOverview(overview) {
      const normalized = {
        ...defaultAccessAnalyticsOverview(),
        ...(overview || {}),
      };
      normalized.funnel = {
        ...defaultAccessAnalyticsOverview().funnel,
        ...((overview || {}).funnel || {}),
      };
      normalized.daily_trend = Array.isArray(normalized.daily_trend) ? normalized.daily_trend : [];
      normalized.template_breakdown = Array.isArray(normalized.template_breakdown) ? normalized.template_breakdown : [];
      normalized.link_breakdown = Array.isArray(normalized.link_breakdown) ? normalized.link_breakdown : [];
      return normalized;
    },
    resetAccessAnalyticsDetail() {
      this.selectedAccessAnalyticsHash = "";
      this.accessAnalyticsCurrentLink = emptyAccessAnalyticsLink();
      this.accessAnalyticsIPList = [];
      this.accessAnalyticsDeviceList = [];
    },
    formatUserSummary(user) {
      if (!user) {
        return "-";
      }
      return [user.username, user.department].filter(Boolean).join(" / ") || `用户 #${user.id}`;
    },
    formatCompactLinkHash(hash) {
      const normalized = String(hash || "").trim();
      if (!normalized) {
        return "-";
      }
      if (normalized.length <= 10) {
        return normalized;
      }
      return `${normalized.slice(0, 6)}...${normalized.slice(-4)}`;
    },
    formatLinkUrlLabel(link) {
      if (!link || typeof link !== "object") {
        return "-";
      }
      const hash = this.formatCompactLinkHash(link.hash);
      const template = String(link.page_template_label || "").trim();
      return template ? `${hash} / ${template}` : hash;
    },
    async copyText(text, successMessage = "已复制") {
      const normalized = String(text || "").trim();
      if (!normalized) {
        this.pushToast("没有可复制的内容", "error");
        return;
      }

      try {
        if (navigator.clipboard && typeof navigator.clipboard.writeText === "function") {
          await navigator.clipboard.writeText(normalized);
        } else {
          const input = document.createElement("textarea");
          input.value = normalized;
          input.setAttribute("readonly", "readonly");
          input.style.position = "fixed";
          input.style.opacity = "0";
          document.body.appendChild(input);
          input.select();
          document.execCommand("copy");
          input.remove();
        }
        this.pushToast(successMessage, "success");
      } catch (error) {
        console.error("复制失败:", error);
        this.pushToast("复制失败，请稍后重试", "error");
      }
    },
    async copyLinkUrl(link) {
      await this.copyText(link && link.link, "链接已复制");
    },
    buildLinkListQuery() {
      const params = new URLSearchParams();
      if (this.linkListFilters.include_deleted) {
        params.set("include_deleted", "1");
      }
      if (this.linkListFilters.activity_id) {
        params.set("activity_id", this.linkListFilters.activity_id);
      }
      return params.toString();
    },
    linkStatusClass(statusCode) {
      if (String(statusCode || "").startsWith("activity_")) {
        return "bg-slate-100 text-slate-700";
      }
      if (statusCode === "available") {
        return "bg-green-100 text-green-700";
      }
      if (statusCode === "paused") {
        return "bg-blue-100 text-blue-700";
      }
      if (statusCode === "used_up") {
        return "bg-amber-100 text-amber-700";
      }
      if (statusCode === "deleted") {
        return "bg-slate-200 text-slate-700";
      }
      return "bg-red-100 text-red-700";
    },
    linkStatusIcon(statusCode) {
      if (String(statusCode || "").startsWith("activity_")) {
        return "ri-calendar-event-fill";
      }
      if (statusCode === "available") {
        return "ri-checkbox-circle-fill";
      }
      if (statusCode === "paused") {
        return "ri-pause-circle-fill";
      }
      if (statusCode === "used_up") {
        return "ri-error-warning-fill";
      }
      if (statusCode === "deleted") {
        return "ri-delete-bin-5-fill";
      }
      return "ri-time-fill";
    },
    linkStatusIconClass(statusCode) {
      if (String(statusCode || "").startsWith("activity_")) {
        return "text-slate-600";
      }
      if (statusCode === "available") {
        return "text-emerald-600";
      }
      if (statusCode === "paused") {
        return "text-blue-600";
      }
      if (statusCode === "used_up") {
        return "text-amber-600";
      }
      if (statusCode === "deleted") {
        return "text-slate-500";
      }
      return "text-red-500";
    },
    canManageLink(link) {
      return Boolean(link && link.hash) && !Boolean(link.is_deleted);
    },
    formatDateTimeLocalInput(value) {
      const text = String(value || "").trim();
      if (!text) {
        return "";
      }

      if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}$/.test(text)) {
        return text;
      }

      const normalized = text.replace(" ", "T");
      if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}$/.test(normalized)) {
        return normalized.slice(0, 16);
      }

      const date = new Date(text);
      if (Number.isNaN(date.getTime())) {
        return "";
      }

      const pad = (num) => String(num).padStart(2, "0");
      return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}T${pad(date.getHours())}:${pad(date.getMinutes())}`;
    },
    buildLinkEditForm(link) {
      const selectedOption = this.findPublishedTemplateOption(link.template_version_id, link.page_template);
      return {
        ...defaultLinkEditForm(),
        activity_id: String((link.activity || {}).id || ""),
        is_paused: Boolean(link.is_paused),
        max_submissions: Number.parseInt(link.max_submissions, 10) || 1,
        page_template: (selectedOption && selectedOption.template_type) || String(link.page_template || "manual").trim().toLowerCase() || "manual",
        template_version_id: (selectedOption && Number(selectedOption.template_version_id || 0)) || 0,
        expires_at: this.formatDateTimeLocalInput(link.expires_raw || link.expires),
        dingtalk_notify_enabled: Boolean(link.dingtalk_notify_enabled),
        dingtalk_notify_on_first_click: link.dingtalk_notify_on_first_click !== false,
        dingtalk_notify_on_submit: link.dingtalk_notify_on_submit !== false,
      };
    },
    normalizeLinkDetailPayload(payload = {}) {
      return {
        ...emptyLinkDetail(),
        ...payload,
        activity: {
          ...emptyActivitySummary(),
          ...((payload || {}).activity || {}),
        },
        is_paused: Boolean((payload || {}).is_paused),
        is_deleted: Boolean((payload || {}).is_deleted),
        can_delete: Boolean((payload || {}).can_delete),
        page_template: (payload || {}).page_template || "manual",
        page_template_label: (payload || {}).page_template_label || "手动选择页",
        template_id: Number.parseInt((payload || {}).template_id, 10) || 0,
        template_version_id: Number.parseInt((payload || {}).template_version_id, 10) || 0,
        template_key: (payload || {}).template_key || "",
        template_name: (payload || {}).template_name || "",
        template_type: (payload || {}).template_type || (payload || {}).page_template || "manual",
        template_source_type: (payload || {}).template_source_type || "builtin",
        dingtalk_notify_enabled: Boolean((payload || {}).dingtalk_notify_enabled),
        dingtalk_notify_on_first_click: (payload || {}).dingtalk_notify_on_first_click !== false,
        dingtalk_notify_on_submit: (payload || {}).dingtalk_notify_on_submit !== false,
        dingtalk_first_click_notified_at: (payload || {}).dingtalk_first_click_notified_at || "",
        dingtalk_last_submit_notified_at: (payload || {}).dingtalk_last_submit_notified_at || "",
        submissions: Array.isArray((payload || {}).submissions) ? (payload || {}).submissions : [],
      };
    },
    lotteryPrizeStatusClass(prize) {
      if (!prize.is_active) {
        return "bg-slate-100 text-slate-700";
      }
      if (Number(prize.remaining_stock || 0) > 0) {
        return "bg-emerald-100 text-emerald-700";
      }
      return "bg-amber-100 text-amber-700";
    },
    lotteryPrizeStatusLabel(prize) {
      if (!prize.is_active) {
        return "已停用";
      }
      if (Number(prize.remaining_stock || 0) > 0) {
        return "可抽取";
      }
      return "已抽空";
    },
    lotteryRecordStatusClass(status) {
      if (status === "submitted") {
        return "bg-blue-100 text-blue-700";
      }
      return "bg-amber-100 text-amber-700";
    },
    lotteryRecordStatusLabel(status) {
      return status === "submitted" ? "已领取" : "待提交";
    },
    updateServiceStatus(service, data) {
      this.services[service] = {
        version: data.version || "未知",
        connected: data.connected,
        lastCheck: new Date().toLocaleTimeString(),
      };
    },
    navigateToTab(tab) {
      if (!knownTabs.includes(tab)) {
        return;
      }
      if (tab === "activities") {
        this.replaceHashRoute(this.buildHashRoute("activities"));
        return;
      }
      if (tab === "templates") {
        this.replaceHashRoute(this.buildHashRoute("templates"));
        return;
      }
      if (tab === "config") {
        this.navigateToConfigSection("business");
        return;
      }
      this.replaceHashRoute(this.buildHashRoute(tab));
    },
    applySubmissionRouteQuery(query) {
      const activityId = String(query.get("activity_id") || "").trim();
      this.submissionFilters.activity_id = activityId;
    },
    applyAnalyticsRouteQuery(query) {
      const activityId = String(query.get("activity_id") || "").trim();
      this.accessAnalyticsFilters.activity_id = activityId;
      this.accessAnalyticsFilters.delivery_scope = String(query.get("delivery_scope") || "").trim();
    },
    syncRouteFromHash() {
      const route = this.parseHashRoute();
      const parts = route.segments;
      const currentTab = parts[0] || "activities";

      this.closeLotteryPrizeDetail();

      if (currentTab === "activities") {
        this.activeTab = "activities";
        if (parts[1]) {
          const activityId = Number.parseInt(parts[1], 10);
          if (Number.isInteger(activityId) && activityId > 0) {
            const activity = this.findActivityByID(activityId) || this.activityWorkbench.activity || emptyActivitySummary();
            this.activityWorkbench = {
              ...this.activityWorkbench,
              open: true,
              tab: this.normalizeActivityWorkbenchTab(parts[2] || "basic"),
              activity: {
                ...emptyActivitySummary(),
                ...activity,
                id: activityId,
              },
            };
          } else {
            this.resetActivityWorkbenchState();
          }
        } else {
          this.resetActivityWorkbenchState();
        }

        const routeHash = String(route.query.get("hash") || "").trim();
        if (this.activityWorkbench.tab !== "links" || !routeHash) {
          this.resetLinkDetailState();
        }
        return route;
      }

      this.resetActivityWorkbenchState();
      this.activeTab = knownTabs.includes(currentTab) ? currentTab : "activities";

      if (this.activeTab !== "activities") {
        this.resetLinkDetailState();
      }

      if (this.activeTab === "templates") {
        const templateId = Number.parseInt(parts[1], 10);
        const versionId = parts[2] === "versions" ? Number.parseInt(parts[3], 10) : 0;
        const hasTemplateSelection = Number.isInteger(templateId) && templateId > 0;
        const hasVersionSelection = Number.isInteger(versionId) && versionId > 0;
        this.templateManager = {
          ...this.templateManager,
          selectedTemplateId: hasTemplateSelection ? templateId : 0,
          selectedVersionId: hasVersionSelection ? versionId : 0,
          showEditDialog: hasTemplateSelection && !hasVersionSelection,
          showVersionsDialog: hasTemplateSelection && hasVersionSelection,
        };
      }

      if (this.activeTab === "submissions") {
        this.applySubmissionRouteQuery(route.query);
      }
      if (this.activeTab === "analytics") {
        this.applyAnalyticsRouteQuery(route.query);
      }
      if (this.activeTab === "config") {
        this.configSection = this.normalizeConfigSection(parts[1] || "business");
      } else {
        this.configSection = "business";
      }

      return route;
    },
    async redirectLegacyLinkRoute(hash) {
      const normalizedHash = String(hash || "").trim();
      if (!normalizedHash) {
        this.replaceHashRoute(this.buildHashRoute("activities"));
        return true;
      }
      try {
        const response = await this.request(`/admin/links/${encodeURIComponent(normalizedHash)}`);
        const detail = this.normalizeLinkDetailPayload(response.data || {});
        this.linkDetail = detail;
        this.linkEditForm = this.buildLinkEditForm(detail);
        const activityId = Number.parseInt(detail.activity && detail.activity.id, 10);
        if (activityId > 0) {
          this.replaceHashRoute(this.buildHashRoute(`activities/${activityId}/links`, { hash: normalizedHash }));
        } else {
          this.replaceHashRoute(this.buildHashRoute("activities"));
        }
      } catch (error) {
        console.error("旧链接路径跳转失败:", error);
        this.pushToast(`旧链接路径跳转失败: ${error.message}`, "error");
        this.replaceHashRoute(this.buildHashRoute("activities"));
      }
      return true;
    },
    async resolveLegacyHashRoutes(route) {
      const parts = route.segments;
      if (!parts.length) {
        this.replaceHashRoute(this.buildHashRoute("activities"));
        return true;
      }

      if (parts[0] === "monitor") {
        this.replaceHashRoute(this.buildHashRoute("config/system"));
        return true;
      }
      if (parts[0] === "lottery") {
        this.replaceHashRoute(this.buildHashRoute("config/prizes"));
        return true;
      }
      if (parts[0] === "user") {
        this.replaceHashRoute(this.buildHashRoute("users"));
        return true;
      }
      if (parts[0] === "links" && !parts[1]) {
        this.replaceHashRoute(this.buildHashRoute("activities"));
        return true;
      }
      if (parts[0] === "links" && parts[1]) {
        const legacyHash = decodeURIComponent(parts.slice(1).join("/"));
        return this.redirectLegacyLinkRoute(legacyHash);
      }
      if (parts[0] === "config" && !parts[1]) {
        this.replaceHashRoute(this.buildHashRoute("config/business"));
        return true;
      }
      return false;
    },
    async handleHashChange() {
      const route = this.parseHashRoute();
      const redirected = await this.resolveLegacyHashRoutes(route);
      if (redirected) {
        return;
      }
      const resolvedRoute = this.syncRouteFromHash() || route;
      await this.handleRouteActivated(resolvedRoute);
    },
    async handleRouteActivated(route = this.parseHashRoute()) {
      if (this.activeTab === "activities") {
        await this.loadActivities();
        if (!this.activityWorkbench.open || !this.activityWorkbench.activity.id) {
          return;
        }
        const activityId = Number.parseInt(this.activityWorkbench.activity.id, 10);
        const activity = await this.loadActivityDetail(activityId);
        if (!activity) {
          this.closeActivityWorkbench();
          return;
        }

        if (this.activityWorkbench.tab === "form") {
          await this.ensureActivityFormConfig(activityId, activity);
        }
        if (this.activityWorkbench.tab === "delivery") {
          await this.loadActivityDelivery(activityId);
        }
        if (this.activityWorkbench.tab === "links") {
          await this.fetchLatestLinksForActivity(activityId);
          const linkHash = String(route.query.get("hash") || "").trim();
          if (linkHash) {
            if (this.linkDetail.hash !== linkHash) {
              await this.loadLinkDetail(linkHash);
            }
          } else {
            this.resetLinkDetailState();
          }
        }
        if (this.activityWorkbench.tab === "plugins") {
          await this.loadActivityModules(activityId);
        }
        if (this.activityWorkbench.tab === "data") {
          await this.loadActivityInsights(activityId);
        }
        return;
      }

      if (this.activeTab === "submissions") {
        await Promise.all([this.loadSubmissionStats(), this.loadSubmissions()]);
        return;
      }
      if (this.activeTab === "analytics") {
        await this.loadAccessAnalyticsLinks();
        return;
      }
      if (this.activeTab === "users") {
        await this.loadUsers();
        return;
      }
      if (this.activeTab === "templates") {
        await this.loadTemplates();
        if (this.templateManager.selectedTemplateId > 0) {
          await this.loadTemplateDetail(this.templateManager.selectedTemplateId);
        }
        return;
      }
      if (this.activeTab === "config") {
        await this.loadConfig();
        if (this.configSection === "prizes") {
          await this.loadLotteryPrizes();
        } else if (this.configSection === "system") {
          await this.fetchServiceStatus();
        }
      }
    },
    async fetchServiceStatus() {
      try {
        const health = await this.request("/admin/health");
        this.updateServiceStatus("mysql", {
          version: health.mysql_version,
          connected: health.mysql,
        });
        this.updateServiceStatus("redis", {
          version: health.redis_version,
          connected: health.redis,
        });
      } catch (error) {
        console.error("健康检查失败:", error);
      }

      try {
        const resource = await this.request("/admin/resource");
        if (resource.status === "success") {
          this.resourceMetrics = {
            cpu: resource.data.cpu,
            memory: {
              used: resource.data.memory_used,
              total: resource.data.memory_total,
            },
            disk: {
              used: resource.data.disk_used,
              total: resource.data.disk_total,
            },
            lastUpdate: new Date().toLocaleTimeString(),
          };
        }
      } catch (error) {
        console.error("资源监控加载失败:", error);
      }
    },
    async handleLogout() {
      try {
        await this.request("/admin/logout", { method: "POST" });
        window.location.href = window.appRuntime ? window.appRuntime.adminUrl("/admin/login") : "/admin/login";
      } catch (error) {
        this.pushToast(`退出失败: ${error.message}`, "error");
      }
    },
    async loadSubmissionStats() {
      try {
        const query = this.buildSubmissionQuery({ includePaging: false });
        const url = query ? `/admin/submissions/stats?${query}` : "/admin/submissions/stats";
        const response = await this.request(url);
        this.submissionStats = {
          ...defaultSubmissionStats(),
          ...(response.data || {}),
        };
      } catch (error) {
        console.error("提交统计加载失败:", error);
        this.pushToast(`提交统计加载失败: ${error.message}`, "error");
      }
    },
    async loadSubmissions(reset = false) {
      if (reset) {
        this.submissionPagination.current = 1;
      }

      this.isLoadingSubmissions = true;
      try {
        const query = this.buildSubmissionQuery({ page: this.submissionPagination.current });
        const response = await this.request(`/admin/submissions?${query}`);
        this.submissionList = response.list || [];
        this.submissionModels = (response.filters && response.filters.models) || [];
        const pagination = response.pagination || {};
        this.submissionPagination.current = pagination.page || this.submissionPagination.current;
        this.submissionPagination.pageSize = pagination.page_size || this.submissionPagination.pageSize;
        this.submissionPagination.total = pagination.total || 0;
        this.submissionPageJump = String(this.submissionPagination.current);

        const visibleIds = new Set(this.submissionList.map((item) => item.id));
        this.selectedSubmissionIds = this.selectedSubmissionIds.filter((id) => visibleIds.has(id));
      } catch (error) {
        console.error("提交记录加载失败:", error);
        this.pushToast(`提交记录加载失败: ${error.message}`, "error");
      } finally {
        this.isLoadingSubmissions = false;
      }
    },
};
