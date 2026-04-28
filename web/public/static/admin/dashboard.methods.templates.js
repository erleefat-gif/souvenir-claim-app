// Template workspace methods.
window.adminDashboardTemplateMethods = {
    normalizePublishedTemplateOption(option = {}) {
      const templateType = String(option.template_type || option.value || "manual").trim().toLowerCase();
      return {
        template_id: Number.parseInt(option.template_id, 10) || 0,
        template_version_id: Number.parseInt(option.template_version_id, 10) || 0,
        template_key: String(option.template_key || option.value || "").trim(),
        template_name: String(option.template_name || option.name || option.label || pageTemplateLabel(templateType)).trim() || pageTemplateLabel(templateType),
        template_description: String(option.template_description || option.description || "").trim(),
        template_type: validLinkTemplateValues.has(templateType) ? templateType : "manual",
        template_type_label: String(option.template_type_label || pageTemplateLabel(templateType)).trim() || pageTemplateLabel(templateType),
        template_source_type: String(option.template_source_type || option.source_type || "uploaded").trim() || "uploaded",
        template_source_label: String(option.template_source_label || option.source_type_label || "").trim() || "上传模板",
        version_no: Number.parseInt(option.version_no, 10) || 0,
        preview_image_path: String(option.preview_image_path || "").trim(),
        preview_url: String(option.preview_url || "").trim(),
        runtime_preview_url: String(option.runtime_preview_url || "").trim(),
      };
    },
    findPublishedTemplateOption(versionID, fallbackType = "") {
      const normalizedVersionID = Number.parseInt(versionID, 10) || 0;
      if (normalizedVersionID !== 0) {
        return this.publishedTemplateOptions.find((option) => Number(option.template_version_id) === normalizedVersionID)
          || null;
      }
      const normalizedType = String(fallbackType || "").trim().toLowerCase();
      if (normalizedType) {
        return this.publishedTemplateOptions.find((option) => option.template_type === normalizedType) || null;
      }
      return this.publishedTemplateOptions[0] || null;
    },
    async previewPublishedTemplate(versionID, fallbackType = "", mode = "mock") {
      await this.ensureTemplatesLoaded(true);
      const option = this.findPublishedTemplateOption(versionID, fallbackType);
      if (!option) {
        this.pushToast("当前没有可预览的模板版本", "error");
        return;
      }
      this.openTemplatePreview({
        id: option.template_version_id,
        template_id: option.template_id,
        preview_url: option.preview_url,
        runtime_preview_url: option.runtime_preview_url,
        template_source_type: option.template_source_type,
      }, mode);
    },
    templateTypeLabel(type = "") {
      return pageTemplateLabel(type);
    },
    templateSourceDisplay(sourceType = "") {
      const normalized = String(sourceType || "").trim().toLowerCase();
      if (!normalized || normalized === "builtin") {
        return "系统内置";
      }
      return "上传模板";
    },
    canApplyTemplateVersion(version = {}) {
      const target = this.normalizeTemplateVersionRecord(version);
      return Boolean(target.id && target.template_id && target.status === "published");
    },
    async openTemplateLibraryForVersion(versionID, fallbackType = "", options = {}) {
      await this.ensureTemplatesLoaded(true);
      const closeActivityDialog = Boolean(options.closeActivityDialog);
      const closeLinkDialog = Boolean(options.closeLinkDialog);
      const option = this.findPublishedTemplateOption(versionID, fallbackType);
      if (!option || !option.template_id) {
        this.navigateToTab("templates");
        return;
      }
      if (closeActivityDialog) {
        this.closeActivityDialog();
      }
      if (closeLinkDialog) {
        this.closeLinkGenerator();
      }
      this.navigateToTemplateVersion(option.template_id, option.template_version_id);
    },
    openTemplateUploadDialog() {
      this.clearTemplateUploadFile();
      this.templateManager = {
        ...this.templateManager,
        showUploadDialog: true,
      };
    },
    closeTemplateUploadDialog() {
      this.clearTemplateUploadFile();
      this.templateManager = {
        ...this.templateManager,
        showUploadDialog: false,
      };
    },
    openTemplateEditDialog(template = {}) {
      const target = this.normalizeTemplateRecord(template);
      if (!target.id) {
        this.pushToast("当前模板记录无效", "error");
        return;
      }
      this.navigateToTemplateDetail(target.id);
    },
    closeTemplateEditDialog() {
      this.navigateToTemplateList();
    },
    resolveTemplatePreferredVersion(template = {}) {
      const target = this.normalizeTemplateRecord(template);
      if (target.published_version && target.published_version.id) {
        return this.normalizeTemplateVersionRecord(target.published_version);
      }
      if (target.latest_draft_version && target.latest_draft_version.id) {
        return this.normalizeTemplateVersionRecord(target.latest_draft_version);
      }
      if (target.latest_version && target.latest_version.id) {
        return this.normalizeTemplateVersionRecord(target.latest_version);
      }
      return emptyTemplateVersion();
    },
    resolveTemplateLatestDraftVersion(template = {}) {
      const target = this.normalizeTemplateRecord(template);
      if (target.latest_draft_version && target.latest_draft_version.id) {
        return this.normalizeTemplateVersionRecord(target.latest_draft_version);
      }
      return emptyTemplateVersion();
    },
    resolveTemplatePublishedVersion(template = {}) {
      const target = this.normalizeTemplateRecord(template);
      if (target.published_version && target.published_version.id) {
        return this.normalizeTemplateVersionRecord(target.published_version);
      }
      return emptyTemplateVersion();
    },
    openTemplateVersionsDialog(template = {}, version = null) {
      const target = this.normalizeTemplateRecord(template);
      if (!target.id) {
        this.pushToast("当前模板记录无效", "error");
        return;
      }
      const preferredVersion = version && version.id
        ? this.normalizeTemplateVersionRecord(version)
        : this.resolveTemplatePreferredVersion(target);
      if (!preferredVersion.id) {
        this.navigateToTemplateDetail(target.id);
        return;
      }
      this.navigateToTemplateVersion(target.id, preferredVersion.id);
    },
    closeTemplateVersionsDialog() {
      this.navigateToTemplateList();
    },
    async openTemplateApplyDialog(version = this.currentTemplatePublishedVersionRecord) {
      const target = this.normalizeTemplateVersionRecord(version);
      if (!this.canApplyTemplateVersion(target)) {
        this.pushToast("请先选择一个已发布的模板版本", "error");
        return;
      }
      if (!this.activities.length) {
        await this.loadActivities({ silent: true });
      }
      const defaultActivityId = Number.parseInt(
        (this.activityWorkbench.activity && this.activityWorkbench.activity.id) || this.templateManager.lastAppliedActivityId || 0,
        10,
      ) || 0;
      this.templateManager = {
        ...this.templateManager,
        showApplyDialog: true,
        applySearchKeyword: "",
        applyTemplateId: target.template_id,
        applyVersionId: target.id,
        applySelectedActivityId: defaultActivityId,
        lastAppliedActivityId: 0,
        lastAppliedActivityTitle: "",
      };
    },
    closeTemplateApplyDialog() {
      this.templateManager = {
        ...this.templateManager,
        showApplyDialog: false,
        applySearchKeyword: "",
        applyTemplateId: 0,
        applyVersionId: 0,
        applySelectedActivityId: 0,
        lastAppliedActivityId: 0,
        lastAppliedActivityTitle: "",
        isApplying: false,
      };
    },
    async applyTemplateToSelectedActivity() {
      const version = this.templateApplyTargetVersion;
      if (!this.canApplyTemplateVersion(version)) {
        this.pushToast("请选择可用的已发布模板版本", "error");
        return;
      }
      const activity = this.findActivityByID(this.templateManager.applySelectedActivityId);
      if (!activity || !activity.id) {
        this.pushToast("请先选择一个活动", "error");
        return;
      }

      const payload = {
        title: String(activity.title || "").trim(),
        description: String(activity.description || "").trim(),
        status: String(activity.status || "draft").trim(),
        page_template: String(version.template_type || activity.page_template || "manual").trim().toLowerCase(),
        default_template_version_id: Number(version.id || 0),
        default_expire_days: Number.parseInt(activity.default_expire_days, 10) || 7,
        default_max_submissions: Number.parseInt(activity.default_max_submissions, 10) || 1,
        start_at: this.formatDateTimeLocalInput(activity.start_at_raw || activity.start_at),
        end_at: this.formatDateTimeLocalInput(activity.end_at_raw || activity.end_at),
      };

      this.templateManager = {
        ...this.templateManager,
        isApplying: true,
      };
      try {
        const response = await this.request(`/admin/activities/${activity.id}`, {
          method: "PUT",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify(payload),
        });
        const savedActivity = {
          ...emptyActivitySummary(),
          ...((response.data || {}) || {}),
        };
        this.mergeActivityRecord(savedActivity);
        if (this.activityWorkbench.open && Number(this.activityWorkbench.activity && this.activityWorkbench.activity.id) === savedActivity.id) {
          this.activityWorkbench = {
            ...this.activityWorkbench,
            activity: savedActivity,
          };
        }
        this.templateManager = {
          ...this.templateManager,
          isApplying: false,
          lastAppliedActivityId: savedActivity.id,
          lastAppliedActivityTitle: savedActivity.title || activity.title || "",
        };
        this.pushToast(`已将模板设为“${savedActivity.title || activity.title || "目标活动"}”的默认模板`, "success");
      } catch (error) {
        console.error("模板套用到活动失败:", error);
        this.templateManager = {
          ...this.templateManager,
          isApplying: false,
        };
        this.pushToast(`模板套用失败: ${error.message}`, "error");
      }
    },
    openAppliedTemplateActivity() {
      const activityId = Number.parseInt(this.templateManager.lastAppliedActivityId, 10) || 0;
      if (activityId < 1) {
        this.pushToast("请先完成模板套用", "error");
        return;
      }
      this.closeTemplateApplyDialog();
      this.navigateToActivitySection(activityId, "basic");
    },
    openAppliedTemplateLinkGenerator() {
      const activityId = Number.parseInt(this.templateManager.lastAppliedActivityId, 10) || 0;
      if (activityId < 1) {
        this.pushToast("请先完成模板套用", "error");
        return;
      }
      this.closeTemplateApplyDialog();
      this.navigateToActivitySection(activityId, "links");
      this.openLinkGenerator({ source: "links", activityId });
    },
    templateSelectOptionsByActivity(activity = null) {
      const targetActivity = activity && typeof activity === "object" ? activity : null;
      const moduleMap = new Map(
        Array.isArray(this.activityWorkbench.modules)
          ? this.activityWorkbench.modules.map((module) => [String(module.module_key || "").trim(), Boolean(module.enabled)])
          : [],
      );
      const isCurrentActivity = targetActivity && Number(targetActivity.id || 0) === Number(this.activityWorkbench.activity && this.activityWorkbench.activity.id || 0);
      return this.publishedTemplateOptions.filter((option) => {
        if (!isCurrentActivity) {
          return true;
        }
        if (option.template_type === "lottery") {
          return moduleMap.get("lottery") !== false;
        }
        if (option.template_type === "benefits") {
          return moduleMap.get("benefits") !== false;
        }
        if (option.template_type === "weak-password-check") {
          return moduleMap.get("weak-password-check") !== false;
        }
        return true;
      });
    },
    ensureTemplateSelection(versionID, fallbackType = "") {
      const option = this.findPublishedTemplateOption(versionID, fallbackType);
      return option ? Number(option.template_version_id || 0) : 0;
    },
    resetTemplateManagerState() {
      this.templateManager = {
        ...defaultTemplateManager(),
        options: this.templateManager.options && this.templateManager.options.length
          ? this.templateManager.options.map((option) => this.normalizePublishedTemplateOption(option))
          : [],
      };
    },
    handleTemplateUploadFileSelect(event) {
      const file = event && event.target && event.target.files ? event.target.files[0] : null;
      this.templateManager = {
        ...this.templateManager,
        uploadFile: file || null,
        uploadDirectoryFiles: [],
        uploadDirectoryRoot: "",
        uploadFeedbackType: "",
        uploadFeedbackText: "",
      };
      const directoryInput = document.getElementById("templatePackageDirectory");
      if (directoryInput) {
        directoryInput.value = "";
      }
    },
    handleTemplateUploadDirectorySelect(event) {
      const files = event && event.target && event.target.files ? Array.from(event.target.files) : [];
      const root = files.length
        ? String(files[0].webkitRelativePath || "").split("/")[0] || ""
        : "";
      this.templateManager = {
        ...this.templateManager,
        uploadFile: null,
        uploadDirectoryFiles: files,
        uploadDirectoryRoot: root,
        uploadFeedbackType: "",
        uploadFeedbackText: "",
      };
      const zipInput = document.getElementById("templatePackageFile");
      if (zipInput) {
        zipInput.value = "";
      }
    },
    setTemplateUploadFeedback(text = "", type = "") {
      this.templateManager = {
        ...this.templateManager,
        uploadFeedbackType: type,
        uploadFeedbackText: text,
      };
    },
    clearTemplateUploadFile() {
      this.templateManager = {
        ...this.templateManager,
        uploadFile: null,
        uploadDirectoryFiles: [],
        uploadDirectoryRoot: "",
        uploadFeedbackType: "",
        uploadFeedbackText: "",
      };
      const zipInput = document.getElementById("templatePackageFile");
      if (zipInput) {
        zipInput.value = "";
      }
      const directoryInput = document.getElementById("templatePackageDirectory");
      if (directoryInput) {
        directoryInput.value = "";
      }
    },
    normalizeTemplateRecord(record = {}) {
      return {
        ...emptyTemplateRecord(),
        ...record,
        can_delete: Boolean(record && record.can_delete),
        delete_block_reason: String((record && record.delete_block_reason) || "").trim(),
        latest_version: record && record.latest_version
          ? this.normalizeTemplateVersionRecord(record.latest_version)
          : null,
        latest_draft_version: record && record.latest_draft_version
          ? this.normalizeTemplateVersionRecord(record.latest_draft_version)
          : null,
        usage_summary: record && typeof record.usage_summary === "object" && record.usage_summary
          ? {
              activity_ref_count: Number.parseInt(record.usage_summary.activity_ref_count, 10) || 0,
              link_ref_count: Number.parseInt(record.usage_summary.link_ref_count, 10) || 0,
            }
          : {
              activity_ref_count: 0,
              link_ref_count: 0,
            },
        published_version: record && record.published_version
          ? this.normalizeTemplateVersionRecord(record.published_version)
          : null,
      };
    },
    normalizeTemplateVersionRecord(record = {}) {
      return {
        ...emptyTemplateVersion(),
        ...record,
        validation_report: record && typeof record.validation_report === "object" && record.validation_report
          ? record.validation_report
          : {},
      };
    },
    async ensureTemplatesLoaded(silent = true) {
      if (this.templateManager.options.length) {
        return;
      }
      await this.loadTemplates({ silent });
    },
    async loadTemplates(options = {}) {
      const { silent = false } = options;
      this.templateManager = {
        ...this.templateManager,
        isLoading: !silent,
      };
      try {
        const response = await this.request("/admin/templates");
        const data = response.data || {};
        const list = Array.isArray(data.list) ? data.list.map((item) => this.normalizeTemplateRecord(item)) : [];
        const publishedOptions = Array.isArray(data.options)
          ? data.options.map((option) => this.normalizePublishedTemplateOption(option))
          : [];
        this.templateManager = {
          ...this.templateManager,
          list,
          options: publishedOptions,
          isLoading: false,
        };
      } catch (error) {
        console.error("模板库加载失败:", error);
        this.templateManager = {
          ...this.templateManager,
          isLoading: false,
        };
        if (!silent) {
          this.pushToast(`模板库加载失败: ${error.message}`, "error");
        }
      }
    },
    async loadTemplateDetail(templateId) {
      const normalizedId = Number.parseInt(templateId, 10);
      if (!Number.isInteger(normalizedId) || normalizedId < 1) {
        return;
      }
      this.templateManager = {
        ...this.templateManager,
        isLoading: true,
      };
      try {
        const response = await this.request(`/admin/templates/${normalizedId}`);
        const data = response.data || {};
        const normalizedTemplate = this.normalizeTemplateRecord(data.template || {});
        const normalizedVersions = Array.isArray(data.versions)
          ? data.versions.map((item) => this.normalizeTemplateVersionRecord(item))
          : [];
        const nextVersionId = Number.parseInt(this.templateManager.selectedVersionId, 10) > 0
          ? Number.parseInt(this.templateManager.selectedVersionId, 10)
          : Number.parseInt(normalizedTemplate.published_version_id, 10)
            || Number.parseInt((normalizedTemplate.latest_draft_version || {}).id, 10)
            || Number.parseInt((normalizedTemplate.latest_version || {}).id, 10)
            || (normalizedVersions[0] && normalizedVersions[0].id)
            || 0;
        this.templateManager = {
          ...this.templateManager,
          currentTemplate: normalizedTemplate,
          versions: normalizedVersions,
          selectedVersionId: nextVersionId,
          isLoading: false,
        };
      } catch (error) {
        console.error("模板详情加载失败:", error);
        this.templateManager = {
          ...this.templateManager,
          isLoading: false,
        };
        this.pushToast(`模板详情加载失败: ${error.message}`, "error");
      }
    },
    navigateToTemplateList() {
      this.templateManager = {
        ...this.templateManager,
        showUploadDialog: false,
        showEditDialog: false,
        showVersionsDialog: false,
        showApplyDialog: false,
      };
      this.replaceHashRoute(this.buildHashRoute("templates"));
    },
    navigateToTemplateDetail(templateId) {
      const normalizedId = Number.parseInt(templateId, 10);
      if (!Number.isInteger(normalizedId) || normalizedId < 1) {
        this.navigateToTemplateList();
        return;
      }
      this.templateManager = {
        ...this.templateManager,
        showEditDialog: true,
        showVersionsDialog: false,
        showApplyDialog: false,
      };
      this.replaceHashRoute(this.buildHashRoute(`templates/${normalizedId}`));
    },
    navigateToTemplateVersion(templateId, versionId) {
      const normalizedTemplateId = Number.parseInt(templateId, 10);
      const normalizedVersionId = Number.parseInt(versionId, 10);
      if (!Number.isInteger(normalizedTemplateId) || normalizedTemplateId < 1 || !Number.isInteger(normalizedVersionId) || normalizedVersionId < 1) {
        this.navigateToTemplateDetail(templateId);
        return;
      }
      this.templateManager = {
        ...this.templateManager,
        showEditDialog: false,
        showVersionsDialog: true,
        showApplyDialog: false,
      };
      this.replaceHashRoute(this.buildHashRoute(`templates/${normalizedTemplateId}/versions/${normalizedVersionId}`));
    },
    async uploadTemplatePackage() {
      if (!this.templateManager.uploadFile && !(Array.isArray(this.templateManager.uploadDirectoryFiles) && this.templateManager.uploadDirectoryFiles.length)) {
        this.pushToast("请先选择 ZIP 模板包或模板目录", "error");
        this.setTemplateUploadFeedback("请先选择 ZIP 模板包或模板目录。", "error");
        return;
      }
      this.templateManager = {
        ...this.templateManager,
        isUploading: true,
      };
      this.setTemplateUploadFeedback("", "");
      try {
        const formData = new FormData();
        if (this.templateManager.uploadFile) {
          formData.append("file", this.templateManager.uploadFile);
        } else {
          this.templateManager.uploadDirectoryFiles.forEach((file) => {
            const relativePath = String(file.webkitRelativePath || file.name || "").trim();
            formData.append("package_files", file, file.name);
            formData.append("package_paths", relativePath);
          });
        }
        const response = await this.request("/admin/templates/upload", {
          method: "POST",
          body: formData,
        });
        const template = this.normalizeTemplateRecord((response.data || {}).template || {});
        const version = this.normalizeTemplateVersionRecord((response.data || {}).version || {});
        await this.loadTemplates({ silent: true });
        this.clearTemplateUploadFile();
        this.templateManager = {
          ...this.templateManager,
          showUploadDialog: false,
        };
        if (template.id) {
          this.templateManager = {
            ...this.templateManager,
            currentTemplate: template,
            versions: version.id ? [version] : [],
          };
          this.navigateToTemplateVersion(template.id, version.id || 0);
        }
        this.setTemplateUploadFeedback("模板包已上传，当前版本处于草稿状态。", "success");
        this.pushToast("模板包已上传，当前版本处于草稿状态", "success");
      } catch (error) {
        console.error("模板上传失败:", error);
        this.setTemplateUploadFeedback(`模板上传失败：${error.message}`, "error");
        this.pushToast(`模板上传失败: ${error.message}`, "error");
      } finally {
        this.templateManager = {
          ...this.templateManager,
          isUploading: false,
        };
      }
    },
    async saveTemplateMeta() {
      const current = this.currentTemplateRecord;
      if (!current.id) {
        return;
      }
      this.templateManager = {
        ...this.templateManager,
        isSaving: true,
      };
      try {
        await this.request(`/admin/templates/${current.id}`, {
          method: "PUT",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            name: current.name,
            description: current.description,
            status: current.status,
          }),
        });
        await Promise.all([
          this.loadTemplates({ silent: true }),
          this.loadTemplateDetail(current.id),
        ]);
        this.pushToast("模板信息已保存", "success");
      } catch (error) {
        console.error("模板信息保存失败:", error);
        this.pushToast(`模板信息保存失败: ${error.message}`, "error");
      } finally {
        this.templateManager = {
          ...this.templateManager,
          isSaving: false,
        };
      }
    },
    async publishTemplateFromList(template = {}) {
      const draftVersion = this.resolveTemplateLatestDraftVersion(template);
      if (!draftVersion.id) {
        this.pushToast("当前模板没有可发布的草稿版本", "error");
        return;
      }
      await this.publishTemplateVersion(draftVersion);
    },
    async archiveTemplateFromList(template = {}) {
      const publishedVersion = this.resolveTemplatePublishedVersion(template);
      if (!publishedVersion.id) {
        this.pushToast("当前模板没有可归档的已发布版本", "error");
        return;
      }
      await this.archiveTemplateVersion(publishedVersion);
    },
    async deleteTemplateRecord(template = {}) {
      const target = this.normalizeTemplateRecord(template);
      if (!target.id) {
        this.pushToast("当前模板记录无效", "error");
        return;
      }
      if (!target.can_delete) {
        this.pushToast(target.delete_block_reason || "当前模板暂不支持删除", "error");
        return;
      }
      const confirmed = window.confirm(`确认删除模板“${target.name || target.template_key || "未命名模板"}”？删除后将移除全部版本记录，且无法恢复。`);
      if (!confirmed) {
        return;
      }
      try {
        await this.request(`/admin/templates/${target.id}`, {
          method: "DELETE",
        });
        if (Number(this.templateManager.selectedTemplateId) === Number(target.id)) {
          this.navigateToTemplateList();
        }
        await this.loadTemplates({ silent: true });
        this.pushToast("模板已删除", "success");
      } catch (error) {
        console.error("模板删除失败:", error);
        this.pushToast(`模板删除失败: ${error.message}`, "error");
      }
    },
    async publishTemplateVersion(version) {
      if (!version || !version.id || !version.template_id) {
        return;
      }
      try {
        await this.request(`/admin/templates/${version.template_id}/versions/${version.id}/publish`, {
          method: "POST",
        });
        await Promise.all([
          this.loadTemplates({ silent: true }),
          this.loadTemplateDetail(version.template_id),
        ]);
        this.pushToast("模板版本已发布", "success");
      } catch (error) {
        console.error("模板发布失败:", error);
        this.pushToast(`模板发布失败: ${error.message}`, "error");
      }
    },
    async archiveTemplateVersion(version) {
      if (!version || !version.id || !version.template_id) {
        return;
      }
      try {
        await this.request(`/admin/templates/${version.template_id}/versions/${version.id}/archive`, {
          method: "POST",
        });
        await Promise.all([
          this.loadTemplates({ silent: true }),
          this.loadTemplateDetail(version.template_id),
        ]);
        this.pushToast("模板版本已归档", "success");
      } catch (error) {
        console.error("模板归档失败:", error);
        this.pushToast(`模板归档失败: ${error.message}`, "error");
      }
    },
    openTemplatePreview(version, mode = "mock") {
      const target = this.normalizeTemplateVersionRecord(version);
      if (!target.id) {
        return;
      }
      let previewURL = String(mode === "runtime" ? target.runtime_preview_url : target.preview_url).trim();
      if (!previewURL) {
        this.pushToast("当前模板版本没有可用的预览地址", "error");
        return;
      }
      if (mode === "runtime") {
        const linkHash = String(this.templateManager.runtimePreviewLinkHash || "").trim();
        if (!linkHash) {
          this.pushToast("请输入用于真实运行时预览的链接 hash", "error");
          return;
        }
        previewURL = `${previewURL}${previewURL.includes("?") ? "&" : "?"}link_hash=${encodeURIComponent(linkHash)}`;
      }
      this.openExternalLink(previewURL);
    },
    async downloadTemplateVersion(version) {
      const target = this.normalizeTemplateVersionRecord(version);
      if (!target.id || !target.download_url) {
        this.pushToast("当前版本没有可下载的模板包", "error");
        return;
      }
      try {
        await this.download(target.download_url, `${target.template_key || "template"}-v${target.version_no || 1}.zip`);
      } catch (error) {
        console.error("模板下载失败:", error);
        this.pushToast(`模板下载失败: ${error.message}`, "error");
      }
    },
};
