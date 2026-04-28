// Activity, form and delivery workspace methods.
window.adminDashboardActivityMethods = {
    syncActivitySelections() {
      const selectedGeneratorId = Number.parseInt(this.linkGenerator.activityId, 10);
      if (!Number.isInteger(selectedGeneratorId) || !this.activities.some((activity) => activity.id === selectedGeneratorId)) {
        const fallback = this.assignableActivities[0] || emptyActivitySummary();
        this.linkGenerator.activityId = fallback.id ? String(fallback.id) : "";
        if (fallback.id) {
          this.applyActivityDefaults(fallback.id);
        }
      }

      const selectedLinkFilterId = Number.parseInt(this.linkListFilters.activity_id, 10);
      if (selectedLinkFilterId > 0 && !this.activities.some((activity) => activity.id === selectedLinkFilterId)) {
        this.linkListFilters.activity_id = "";
      }

      const selectedSubmissionActivityId = Number.parseInt(this.submissionFilters.activity_id, 10);
      if (selectedSubmissionActivityId > 0 && !this.activities.some((activity) => activity.id === selectedSubmissionActivityId)) {
        this.submissionFilters.activity_id = "";
      }

      const selectedAnalyticsActivityId = Number.parseInt(this.accessAnalyticsFilters.activity_id, 10);
      if (selectedAnalyticsActivityId > 0 && !this.activities.some((activity) => activity.id === selectedAnalyticsActivityId)) {
        this.accessAnalyticsFilters.activity_id = "";
      }
    },
    async loadActivities(options = {}) {
      const { silent = false } = options;
      if (!silent) {
        this.isLoadingActivities = true;
      }
      try {
        const response = await this.request("/admin/activities");
        const data = response.data || {};
        this.activities = data.list || [];
        this.activityStats = {
          ...defaultActivityStats(),
          ...(data.stats || {}),
        };
        this.syncActivitySelections();
      } catch (error) {
        console.error("活动列表加载失败:", error);
        if (!silent) {
          this.pushToast(`活动列表加载失败: ${error.message}`, "error");
        }
      } finally {
        if (!silent) {
          this.isLoadingActivities = false;
        }
      }
    },
    async loadActivityDetail(activityId) {
      const normalizedId = Number.parseInt(activityId, 10);
      if (!Number.isInteger(normalizedId) || normalizedId < 1) {
        return null;
      }
      try {
        const response = await this.request(`/admin/activities/${normalizedId}`);
        const activity = {
          ...emptyActivitySummary(),
          ...((response.data || {}) || {}),
        };
        this.mergeActivityRecord(activity);
        this.activityWorkbench = {
          ...this.activityWorkbench,
          open: true,
          activity,
        };
        return activity;
      } catch (error) {
        console.error("活动详情加载失败:", error);
        this.pushToast(`活动详情加载失败: ${error.message}`, "error");
        return null;
      }
    },
    async openActivityCreate() {
      await this.ensureTemplatesLoaded(true);
      this.activityDialogMode = "create";
      const fallbackOption = this.publishedTemplateOptions[0] || null;
      this.activityForm = {
        ...emptyActivityForm(),
        default_template_version_id: fallbackOption ? Number(fallbackOption.template_version_id || 0) : 0,
        page_template: fallbackOption ? fallbackOption.template_type : "lottery",
      };
      this.showActivityDialog = true;
    },
    async openActivityEdit(activity) {
      await this.ensureTemplatesLoaded(true);
      const selectedOption = this.findPublishedTemplateOption(
        activity.default_template_version_id || activity.template_version_id,
        activity.page_template,
      );
      this.activityDialogMode = "edit";
      this.activityForm = {
        id: activity.id,
        title: activity.title || "",
        description: activity.description || "",
        status: activity.status || "draft",
        page_template: (selectedOption && selectedOption.template_type) || activity.page_template || "lottery",
        default_template_version_id: (selectedOption && Number(selectedOption.template_version_id || 0)) || 0,
        default_expire_days: activity.default_expire_days || 7,
        default_max_submissions: activity.default_max_submissions || 1,
        start_at: this.formatDateTimeLocalInput(activity.start_at_raw || activity.start_at),
        end_at: this.formatDateTimeLocalInput(activity.end_at_raw || activity.end_at),
      };
      this.showActivityDialog = true;
    },
    async openActivityWorkbench(activity, tab = "basic") {
      this.navigateToActivitySection(activity, tab);
    },
    closeActivityWorkbench() {
      this.resetLinkDetailState();
      this.resetActivityWorkbenchState();
      this.replaceHashRoute(this.buildHashRoute("activities"));
    },
    async loadActivityModules(activityId) {
      if (!activityId) {
        return;
      }
      this.activityWorkbench.isLoadingModules = true;
      try {
        const response = await this.request(`/admin/activities/${activityId}/modules`);
        this.activityWorkbench.modules = ((response.data || {}).modules || []);
      } catch (error) {
        console.error("活动模块加载失败:", error);
        this.pushToast(`活动模块加载失败: ${error.message}`, "error");
      } finally {
        this.activityWorkbench.isLoadingModules = false;
      }
    },
    async loadActivityInsights(activityId) {
      if (!activityId) {
        return;
      }
      this.activityWorkbench.isLoadingInsights = true;
      try {
        const response = await this.request(`/admin/activities/${activityId}/insights`);
        this.activityWorkbench.insights = {
          ...emptyActivityWorkbench().insights,
          ...((response.data || {}).insights || {}),
        };
      } catch (error) {
        console.error("活动洞察加载失败:", error);
        this.pushToast(`活动洞察加载失败: ${error.message}`, "error");
      } finally {
        this.activityWorkbench.isLoadingInsights = false;
      }
    },
    async ensureActivityFormConfig(activityId, fallbackActivity = null) {
      const normalizedId = Number.parseInt(activityId, 10);
      if (!Number.isInteger(normalizedId) || normalizedId < 1) {
        return;
      }
      if (this.activityFormTarget.id === normalizedId && this.activityFormConfig.activity_id === normalizedId && this.activityFormConfig.fields.length) {
        return;
      }
      const targetActivity = fallbackActivity || this.findActivityByID(normalizedId) || this.activityWorkbench.activity || emptyActivitySummary();
      this.activityFormTarget = {
        ...emptyActivitySummary(),
        ...targetActivity,
        id: normalizedId,
      };
      this.activityFormConfig = emptyActivityFormConfig();
      this.isLoadingActivityForm = true;
      try {
        const response = await this.request(`/admin/activities/${normalizedId}/form`);
        const data = response.data || {};
        const form = data.form || {};
        const responseActivity = {
          ...emptyActivitySummary(),
          ...((data.activity || {}) || {}),
        };
        if (responseActivity.id) {
          this.mergeActivityRecord(responseActivity);
          this.activityWorkbench = {
            ...this.activityWorkbench,
            activity: responseActivity,
          };
        }
        this.activityFormTarget = {
          ...emptyActivitySummary(),
          ...(responseActivity.id ? responseActivity : this.activityFormTarget),
        };
        this.activityFormConfig = {
          ...emptyActivityFormConfig(),
          ...form,
          activity_id: (data.activity && data.activity.id) || normalizedId,
          fields: (Array.isArray(form.fields) ? form.fields : []).map((field, index) => this.buildActivityFormFieldEditor(field, index)),
        };
        this.syncActivityFormFieldOrder();
      } catch (error) {
        console.error("活动表单加载失败:", error);
        this.pushToast(`活动表单加载失败: ${error.message}`, "error");
      } finally {
        this.isLoadingActivityForm = false;
      }
    },
    async toggleActivityModule(module) {
      if (!this.activityWorkbench.activity.id || !module || !module.module_key) {
        return;
      }
      try {
        const response = await this.request(
          `/admin/activities/${this.activityWorkbench.activity.id}/modules/${module.module_key}`,
          {
            method: "PUT",
            headers: {
              "Content-Type": "application/json",
            },
            body: JSON.stringify({
              enabled: !Boolean(module.enabled),
              config_json: module.config_json || {},
            }),
          },
        );
        this.activityWorkbench.modules = ((response.data || {}).modules || []);
        await this.fetchLatestLinksForActivity(this.activityWorkbench.activity.id);
        this.pushToast(!module.enabled ? "模块已启用" : "模块已停用", "success");
      } catch (error) {
        console.error("活动模块更新失败:", error);
        this.pushToast(`活动模块更新失败: ${error.message}`, "error");
      }
    },
    async fetchLatestLinksForActivity(activityId) {
      if (!activityId) {
        return;
      }
      this.linkListFilters.activity_id = String(activityId);
      await this.fetchLatestLinks();
    },
    closeActivityDialog() {
      this.showActivityDialog = false;
      this.activityDialogMode = "create";
      this.activityForm = emptyActivityForm();
    },
    async saveActivity() {
      const selectedOption = this.findPublishedTemplateOption(
        this.activityForm.default_template_version_id,
        this.activityForm.page_template,
      );
      const payload = {
        title: String(this.activityForm.title || "").trim(),
        description: String(this.activityForm.description || "").trim(),
        status: String(this.activityForm.status || "draft").trim(),
        page_template: String((selectedOption && selectedOption.template_type) || this.activityForm.page_template || "lottery").trim(),
        default_template_version_id: Number.parseInt(this.activityForm.default_template_version_id, 10) || 0,
        default_expire_days: Number.parseInt(this.activityForm.default_expire_days, 10),
        default_max_submissions: Number.parseInt(this.activityForm.default_max_submissions, 10),
        start_at: String(this.activityForm.start_at || "").trim(),
        end_at: String(this.activityForm.end_at || "").trim(),
      };

      if (!payload.title) {
        this.pushToast("请填写活动名称", "error");
        return;
      }
      if (Number.isNaN(payload.default_expire_days) || payload.default_expire_days < 1) {
        this.pushToast("默认有效期必须大于等于 1 天", "error");
        return;
      }
      if (Number.isNaN(payload.default_max_submissions) || payload.default_max_submissions < 1) {
        this.pushToast("默认提交上限必须大于等于 1", "error");
        return;
      }

      try {
        const isEdit = this.activityDialogMode === "edit" && this.activityForm.id;
        const response = await this.request(isEdit ? `/admin/activities/${this.activityForm.id}` : "/admin/activities", {
          method: isEdit ? "PUT" : "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify(payload),
        });
        this.closeActivityDialog();
        await this.loadActivities();
        const savedActivity = {
          ...emptyActivitySummary(),
          ...((response.data || {}) || {}),
        };
        if (savedActivity.id) {
          this.mergeActivityRecord(savedActivity);
          const nextTab = this.activityWorkbench.open && this.activityWorkbench.activity.id === savedActivity.id
            ? this.activityWorkbench.tab
            : "basic";
          this.navigateToActivitySection(savedActivity.id, nextTab);
        }
        this.pushToast(isEdit ? "活动已更新" : "活动已创建", "success");
      } catch (error) {
        console.error("活动保存失败:", error);
        this.pushToast(`活动保存失败: ${error.message}`, "error");
      }
    },
    fieldOptionsText(options = []) {
      if (!Array.isArray(options) || !options.length) {
        return "";
      }
      return options
        .map((option) => {
          const label = String((option && option.label) || "").trim();
          const value = String((option && option.value) || "").trim();
          if (!label && !value) {
            return "";
          }
          return `${label || value}|${value || label}`;
        })
        .filter(Boolean)
        .join("\n");
    },
    parseFieldOptionsText(text) {
      return String(text || "")
        .split(/\n+/)
        .map((line) => line.trim())
        .filter(Boolean)
        .map((line) => {
          const [labelRaw, valueRaw] = line.split("|");
          const label = String(labelRaw || "").trim();
          const value = String(valueRaw || "").trim();
          return {
            label: label || value,
            value: value || label,
          };
        })
        .filter((option) => option.label || option.value);
    },
    buildActivityFormFieldEditor(field = {}, index = 0) {
      const validationRules = field.validation_rules && typeof field.validation_rules === "object"
        ? field.validation_rules
        : {};
      const conditions = Array.isArray(field.conditions) ? field.conditions : [];
      const firstCondition = conditions[0] || {};
      return {
        ...createActivityFormField(),
        ...field,
        enabled: Object.prototype.hasOwnProperty.call(field, "is_enabled") ? Boolean(field.is_enabled) : true,
        options_text: this.fieldOptionsText(field.options),
        validation_rules: {
          ...createActivityFormField().validation_rules,
          ...validationRules,
        },
        condition_field_key: String(firstCondition.field_key || "").trim(),
        condition_operator: String(firstCondition.operator || "eq").trim() || "eq",
        condition_value: String(firstCondition.value || "").trim(),
        condition_values_text: Array.isArray(firstCondition.values) ? firstCondition.values.join("\n") : "",
        sort_order: Number.parseInt(field.sort_order, 10) || index + 1,
      };
    },
    syncActivityFormFieldOrder() {
      this.activityFormConfig.fields = this.activityFormConfig.fields.map((field, index) => ({
        ...field,
        sort_order: index + 1,
      }));
    },
    normalizeActivityFieldKey(value, fallback = "field") {
      const normalized = String(value || "")
        .trim()
        .toLowerCase()
        .replace(/[^a-z0-9]+/g, "_")
        .replace(/^_+|_+$/g, "");
      return normalized || fallback;
    },
    createUniqueActivityFieldKey(baseKey, ignoreIndex = -1) {
      const normalizedBase = this.normalizeActivityFieldKey(baseKey);
      const existingKeys = new Set(
        this.activityFormConfig.fields
          .filter((_, index) => index !== ignoreIndex)
          .map((field) => this.normalizeActivityFieldKey(field.field_key, ""))
          .filter(Boolean),
      );
      if (!existingKeys.has(normalizedBase)) {
        return normalizedBase;
      }
      let suffix = 2;
      while (existingKeys.has(`${normalizedBase}_${suffix}`)) {
        suffix += 1;
      }
      return `${normalizedBase}_${suffix}`;
    },
    getActivityFormFieldTypeLabel(fieldType) {
      return this.activityFormFieldTypeOptions.find((option) => option.value === fieldType)?.label || "单行文本";
    },
    buildActivityFormFieldFromConfig(field = {}, index = 0) {
      const baseField = createActivityFormField();
      return this.buildActivityFormFieldEditor({
        ...baseField,
        ...field,
        validation_rules: {
          ...baseField.validation_rules,
          ...((field && field.validation_rules) || {}),
        },
        sort_order: index + 1,
      }, index);
    },
    appendActivityFormField(field) {
      this.activityFormConfig.fields = [
        ...this.activityFormConfig.fields,
        this.buildActivityFormFieldFromConfig(field, this.activityFormConfig.fields.length),
      ];
      this.syncActivityFormFieldOrder();
    },
    addActivityPresetField(presetKey) {
      const preset = this.activityFormFieldPresetOptions.find((option) => option.key === presetKey);
      if (!preset) {
        return;
      }
      const presetField = {
        ...preset.field,
        field_key: this.createUniqueActivityFieldKey(preset.field.field_key || preset.key || "field"),
      };
      this.appendActivityFormField(presetField);
    },
    async openActivityFormConfig(activity) {
      const activityId = Number.parseInt(activity && activity.id ? activity.id : this.activityWorkbench.activity.id, 10);
      if (!Number.isInteger(activityId) || activityId < 1) {
        return;
      }
      this.navigateToActivitySection(activityId, "form");
    },
    closeActivityFormConfig() {
      const currentActivityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (currentActivityId > 0) {
        this.navigateToActivitySection(currentActivityId, "basic");
        return;
      }
      this.resetActivityWorkbenchState();
    },
    addActivityFormField(fieldType = "text") {
      this.appendActivityFormField({
        ...createActivityFormField(),
        field_key: this.createUniqueActivityFieldKey("field"),
        field_type: fieldType,
        enabled: true,
      });
    },
    moveActivityFormField(index, direction) {
      const nextIndex = index + direction;
      if (nextIndex < 0 || nextIndex >= this.activityFormConfig.fields.length) {
        return;
      }
      const fields = [...this.activityFormConfig.fields];
      const current = fields[index];
      fields[index] = fields[nextIndex];
      fields[nextIndex] = current;
      this.activityFormConfig.fields = fields;
      this.syncActivityFormFieldOrder();
    },
    removeActivityFormField(index) {
      this.activityFormConfig.fields = this.activityFormConfig.fields.filter((_, currentIndex) => currentIndex !== index);
      this.syncActivityFormFieldOrder();
    },
    duplicateActivityFormField(index) {
      const source = this.activityFormConfig.fields[index];
      if (!source) {
        return;
      }
      const duplicatedField = this.buildActivityFormFieldFromConfig({
        ...source,
        id: null,
        field_key: this.createUniqueActivityFieldKey(source.field_key || "field", index),
        label: source.label ? `${source.label} 副本` : "",
        validation_rules: {
          ...createActivityFormField().validation_rules,
          ...((source && source.validation_rules) || {}),
        },
      }, index + 1);
      const fields = [...this.activityFormConfig.fields];
      fields.splice(index + 1, 0, duplicatedField);
      this.activityFormConfig.fields = fields;
      this.syncActivityFormFieldOrder();
    },
    hasActivityFormValidation(field = {}) {
      const rules = (field && field.validation_rules) || {};
      return Boolean(
        Number.parseInt(rules.min_length, 10) > 0 ||
        Number.parseInt(rules.max_length, 10) > 0 ||
        String(rules.pattern || "").trim() ||
        Number.parseInt(rules.min_selections, 10) > 0 ||
        Number.parseInt(rules.max_selections, 10) > 0,
      );
    },
    activityFormFieldBadges(field = {}) {
      const badges = [];
      if (field.field_type !== "static_text" && field.required) {
        badges.push({ label: "必填", className: "bg-rose-50 text-rose-600" });
      }
      if (!field.enabled) {
        badges.push({ label: "已停用", className: "bg-gray-100 text-gray-500" });
      }
      if (String(field.condition_field_key || "").trim()) {
        badges.push({ label: `条件：${field.condition_field_key}`, className: "bg-amber-50 text-amber-700" });
      }
      if (this.hasActivityFormValidation(field)) {
        badges.push({ label: "含校验", className: "bg-emerald-50 text-emerald-700" });
      }
      return badges;
    },
    activityFormPreviewOptions(field = {}) {
      return this.parseFieldOptionsText(field.options_text).slice(0, 4);
    },
    activityFormPreviewPlaceholder(field = {}) {
      switch (field.field_type) {
        case "textarea":
          return field.placeholder || "此处为多行输入内容";
        case "mobile":
          return field.placeholder || "请输入手机号码";
        case "date":
          return field.placeholder || "请选择日期";
        case "region":
          return field.placeholder || "请选择地区";
        case "agreement":
          return field.label || "我已阅读并确认";
        case "static_text":
          return field.help_text || field.label || "这里会展示说明文案";
        default:
          return field.placeholder || "此处为输入框预览";
      }
    },
    buildActivityFormPayload() {
      return {
        title: String(this.activityFormConfig.title || "").trim(),
        description: String(this.activityFormConfig.description || "").trim(),
        fields: this.activityFormConfig.fields.map((field, index) => {
          const conditionValues = String(field.condition_values_text || "")
            .split(/\n+/)
            .map((item) => String(item || "").trim())
            .filter(Boolean);
          const conditions = [];
          if (String(field.condition_field_key || "").trim()) {
            conditions.push({
              field_key: String(field.condition_field_key || "").trim(),
              operator: String(field.condition_operator || "eq").trim() || "eq",
              value: String(field.condition_value || "").trim(),
              values: conditionValues,
            });
          }

          return {
            field_key: String(field.field_key || "").trim(),
            field_type: String(field.field_type || "text").trim(),
            label: String(field.label || "").trim(),
            help_text: String(field.help_text || "").trim(),
            placeholder: String(field.placeholder || "").trim(),
            default_value: String(field.default_value || "").trim(),
            required: Boolean(field.required),
            enabled: Boolean(field.enabled),
            options: this.parseFieldOptionsText(field.options_text),
            validation_rules: {
              min_length: Number.parseInt(field.validation_rules && field.validation_rules.min_length, 10) || 0,
              max_length: Number.parseInt(field.validation_rules && field.validation_rules.max_length, 10) || 0,
              pattern: String(field.validation_rules && field.validation_rules.pattern || "").trim(),
              min_selections: Number.parseInt(field.validation_rules && field.validation_rules.min_selections, 10) || 0,
              max_selections: Number.parseInt(field.validation_rules && field.validation_rules.max_selections, 10) || 0,
            },
            conditions,
            sort_order: index + 1,
          };
        }),
      };
    },
    validateActivityFormConfig() {
      // 验证表单标题
      if (!String(this.activityFormConfig.title || "").trim()) {
        this.pushToast("请填写表单标题", "error");
        return false;
      }

      // 验证字段
      const fieldKeys = new Set();
      const enabledFields = this.activityFormConfig.fields.filter(field => field.enabled && field.field_type !== 'static_text');

      if (enabledFields.length === 0) {
        this.pushToast("至少需要一个启用的字段", "error");
        return false;
      }

      for (let i = 0; i < this.activityFormConfig.fields.length; i++) {
        const field = this.activityFormConfig.fields[i];
        
        // 跳过禁用的字段和静态文本
        if (!field.enabled || field.field_type === 'static_text') {
          continue;
        }

        // 验证字段标识
        const fieldKey = String(field.field_key || "").trim();
        if (!fieldKey) {
          this.pushToast(`字段 ${i + 1} 缺少字段标识`, "error");
          return false;
        }

        // 验证字段标识唯一性
        if (fieldKeys.has(fieldKey)) {
          this.pushToast(`字段标识 "${fieldKey}" 重复`, "error");
          return false;
        }
        fieldKeys.add(fieldKey);

        // 验证字段标签
        const fieldLabel = String(field.label || "").trim();
        if (!fieldLabel) {
          this.pushToast(`字段 ${i + 1} 缺少字段标签`, "error");
          return false;
        }

        // 验证必填字段
        if (field.required && field.field_type !== 'static_text') {
          // 这里可以添加更多的验证逻辑
        }

        // 验证选项配置
        if (['single_select', 'multi_select', 'select'].includes(field.field_type)) {
          const options = this.parseFieldOptionsText(field.options_text);
          if (options.length === 0) {
            this.pushToast(`字段 ${i + 1} 缺少选项配置`, "error");
            return false;
          }
        }
      }

      return true;
    },
    async saveActivityFormConfig() {
      if (!this.activityFormTarget.id) {
        return;
      }

      // 验证表单
      if (!this.validateActivityFormConfig()) {
        return;
      }

      const payload = this.buildActivityFormPayload();
      this.isSavingActivityForm = true;
      try {
        const response = await this.request(`/admin/activities/${this.activityFormTarget.id}/form`, {
          method: "PUT",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify(payload),
        });
        const form = (response.data || {}).form || {};
        this.activityFormConfig = {
          ...emptyActivityFormConfig(),
          ...form,
          fields: (Array.isArray(form.fields) ? form.fields : []).map((field, index) => this.buildActivityFormFieldEditor(field, index)),
        };
        this.syncActivityFormFieldOrder();
        this.pushToast("活动表单已保存", "success");
      } catch (error) {
        console.error("活动表单保存失败:", error);
        this.pushToast(`活动表单保存失败: ${error.message}`, "error");
      } finally {
        this.isSavingActivityForm = false;
      }
    },
    async loadActivityDelivery(activityId) {
      if (!activityId) {
        return;
      }
      this.isLoadingActivityDelivery = true;
      try {
        const response = await this.request(`/admin/activities/${activityId}/delivery`);
        const data = response.data || {};
        this.activityDeliveryConfig = {
          ...emptyActivityDeliveryConfig(),
          ...(data.settings || {}),
        };
        this.activityDeliverySummary = {
          ...defaultActivityDeliverySummary(),
          ...(data.summary || {}),
        };
        this.activityDeliveryRecipientSummary = {
          ...defaultActivityDeliveryRecipientSummary(),
          ...(data.recipient_summary || {}),
        };
        this.activityDeliveryTemplateVariables = Array.isArray(data.template_variables) ? data.template_variables : [];
        await Promise.all([
          this.loadActivityDeliveryRecipients(activityId),
          this.loadActivityDeliveryBatches(activityId),
          this.loadActivityDeliveryItems(activityId),
        ]);
        if (!this.activityDeliveryUserResults.length) {
          await this.searchActivityDeliveryUsers();
        }
      } catch (error) {
        console.error("活动投放配置加载失败:", error);
        this.pushToast(`活动投放配置加载失败: ${error.message}`, "error");
      } finally {
        this.isLoadingActivityDelivery = false;
      }
    },
    normalizeActivityDeliveryRecipientSummary(summary) {
      return {
        ...defaultActivityDeliveryRecipientSummary(),
        ...(summary || {}),
      };
    },
    async loadActivityDeliveryRecipients(activityId) {
      this.isLoadingActivityDeliveryRecipients = true;
      try {
        const response = await this.request(`/admin/activities/${activityId}/delivery/recipients`);
        const data = response.data || {};
        this.activityDeliveryRecipients = Array.isArray(data.list) ? data.list : [];
        this.activityDeliveryRecipientSummary = this.normalizeActivityDeliveryRecipientSummary(data.summary);
      } catch (error) {
        console.error("投放对象加载失败:", error);
        this.pushToast(`投放对象加载失败: ${error.message}`, "error");
        this.activityDeliveryRecipients = [];
        this.activityDeliveryRecipientSummary = defaultActivityDeliveryRecipientSummary();
      } finally {
        this.isLoadingActivityDeliveryRecipients = false;
      }
    },
    isActivityDeliveryRecipientBusy(recipientId, action = "") {
      const normalizedId = Number.parseInt(recipientId, 10);
      if (!normalizedId || this.busyActivityDeliveryRecipientId !== normalizedId) {
        return false;
      }
      if (!action) {
        return true;
      }
      return this.busyActivityDeliveryRecipientAction === action;
    },
    setActivityDeliveryRecipientBusy(recipientId, action = "") {
      this.busyActivityDeliveryRecipientId = Number.parseInt(recipientId, 10) || 0;
      this.busyActivityDeliveryRecipientAction = String(action || "").trim();
    },
    clearActivityDeliveryRecipientBusy() {
      this.busyActivityDeliveryRecipientId = 0;
      this.busyActivityDeliveryRecipientAction = "";
    },
    async saveActivityDeliveryManualRecipient() {
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (!activityId) {
        return;
      }
      const payload = {
        email: String(this.activityDeliveryManualRecipient.email || "").trim(),
        name: String(this.activityDeliveryManualRecipient.name || "").trim(),
        department: String(this.activityDeliveryManualRecipient.department || "").trim(),
      };
      if (!payload.email || !payload.name || !payload.department) {
        this.pushToast("请完整填写邮箱、姓名和部门", "error");
        return;
      }

      this.isSavingActivityDeliveryManualRecipient = true;
      try {
        const response = await this.request(`/admin/activities/${activityId}/delivery/recipients/manual`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify(payload),
        });
        const created = Boolean(response.created);
        this.activityDeliveryManualRecipient = emptyActivityDeliveryManualRecipient();
        await this.loadActivityDeliveryRecipients(activityId);
        this.pushToast(created ? "投放对象已新增并生成唯一链接" : "邮箱已存在，已复用原投放对象和链接", "success");
      } catch (error) {
        console.error("手动新增投放对象失败:", error);
        this.pushToast(`手动新增失败: ${error.message}`, "error");
      } finally {
        this.isSavingActivityDeliveryManualRecipient = false;
      }
    },
    async importActivityDeliveryBulkRecipients() {
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (!activityId) {
        return;
      }
      const content = String(this.activityDeliveryBulkContent || "").trim();
      if (!content) {
        this.pushToast("请先粘贴要导入的投放对象", "error");
        return;
      }
      this.isSavingActivityDeliveryBulkRecipients = true;
      try {
        const response = await this.request(`/admin/activities/${activityId}/delivery/recipients/bulk`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ content }),
        });
        this.activityDeliveryBulkResult = response.data || null;
        this.activityDeliveryBulkContent = "";
        await this.loadActivityDeliveryRecipients(activityId);
        this.pushToast("批量投放对象已处理", "success");
      } catch (error) {
        console.error("批量导入投放对象失败:", error);
        const failureResult = error && error.payload && error.payload.data ? error.payload.data : null;
        if (failureResult) {
          this.activityDeliveryBulkResult = failureResult;
        }
        this.pushToast(`批量导入失败: ${error.message}`, "error");
      } finally {
        this.isSavingActivityDeliveryBulkRecipients = false;
      }
    },
    async searchActivityDeliveryUsers() {
      const keyword = String(this.activityDeliveryUserSearchKeyword || "").trim();
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (!activityId) {
        return;
      }
      this.isSearchingActivityDeliveryUsers = true;
      try {
        const query = new URLSearchParams({
          page: "1",
          pageSize: "12",
        });
        if (keyword) {
          query.set("keyword", keyword);
        }
        const response = await this.request(`/admin/users?${query.toString()}`);
        this.activityDeliveryUserResults = Array.isArray(response.list) ? response.list : [];
        this.rememberUsers(this.activityDeliveryUserResults);
      } catch (error) {
        console.error("全局用户搜索失败:", error);
        this.pushToast(`全局用户搜索失败: ${error.message}`, "error");
        this.activityDeliveryUserResults = [];
      } finally {
        this.isSearchingActivityDeliveryUsers = false;
      }
    },
    isActivityDeliveryImportedUserSelected(userId) {
      return this.activityDeliverySelectedImportedUserIds.includes(userId);
    },
    toggleActivityDeliveryImportedUser(user) {
      if (!user || !user.id) {
        return;
      }
      this.rememberUsers([user]);
      if (this.isActivityDeliveryImportedUserSelected(user.id)) {
        this.activityDeliverySelectedImportedUserIds = this.activityDeliverySelectedImportedUserIds.filter((id) => id !== user.id);
      } else {
        this.activityDeliverySelectedImportedUserIds = [...this.activityDeliverySelectedImportedUserIds, user.id];
      }
    },
    async addSelectedImportedUsersToActivityDelivery() {
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (!activityId) {
        return;
      }
      const userIds = Array.from(new Set(this.activityDeliverySelectedImportedUserIds)).filter((id) => Number(id) > 0);
      if (!userIds.length) {
        this.pushToast("请至少勾选一位全局用户", "error");
        return;
      }
      this.isAddingActivityDeliveryImportedUsers = true;
      try {
        const response = await this.request(`/admin/activities/${activityId}/delivery/recipients/imported-users`, {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ user_ids: userIds }),
        });
        const result = response.data || {};
        this.activityDeliverySelectedImportedUserIds = [];
        await this.loadActivityDeliveryRecipients(activityId);
        this.pushToast(`已处理全局用户：新增 ${result.created_count || 0}，复用 ${result.reused_count || 0}`, "success");
      } catch (error) {
        console.error("加入活动投放名单失败:", error);
        this.pushToast(`加入失败: ${error.message}`, "error");
      } finally {
        this.isAddingActivityDeliveryImportedUsers = false;
      }
    },
    async regenerateActivityDeliveryRecipientLink(recipient) {
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      const recipientId = Number.parseInt(recipient && recipient.id, 10);
      if (!activityId || !recipientId) {
        return;
      }
      if (!window.confirm(`确定为 ${recipient.name || recipient.email || "该投放对象"} 重新生成唯一链接吗？旧链接会失效。`)) {
        return;
      }
      this.setActivityDeliveryRecipientBusy(recipientId, "regenerate");
      try {
        await this.request(`/admin/activities/${activityId}/delivery/recipients/${recipientId}/regenerate-link`, {
          method: "POST",
        });
        await this.loadActivityDeliveryRecipients(activityId);
        await this.loadActivityDeliveryItems(activityId);
        this.pushToast("唯一链接已重新生成", "success");
      } catch (error) {
        console.error("重新生成链接失败:", error);
        this.pushToast(`重新生成失败: ${error.message}`, "error");
      } finally {
        this.clearActivityDeliveryRecipientBusy();
      }
    },
    async removeActivityDeliveryRecipient(recipient) {
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      const recipientId = Number.parseInt(recipient && recipient.id, 10);
      if (!activityId || !recipientId) {
        return;
      }
      if (!window.confirm(`确定移除 ${recipient.name || recipient.email || "该投放对象"} 吗？其当前唯一链接会同时失效。`)) {
        return;
      }
      this.setActivityDeliveryRecipientBusy(recipientId, "remove");
      try {
        await this.request(`/admin/activities/${activityId}/delivery/recipients/${recipientId}`, {
          method: "DELETE",
        });
        await this.loadActivityDeliveryRecipients(activityId);
        await this.loadActivityDeliveryItems(activityId);
        this.pushToast("投放对象已移除", "success");
      } catch (error) {
        console.error("移除投放对象失败:", error);
        this.pushToast(`移除失败: ${error.message}`, "error");
      } finally {
        this.clearActivityDeliveryRecipientBusy();
      }
    },
    openExternalLink(url) {
      const normalized = String(url || "").trim();
      if (!normalized) {
        this.pushToast("没有可打开的链接", "error");
        return;
      }
      window.open(normalized, "_blank", "noopener,noreferrer");
    },
    async saveActivityDelivery() {
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (!activityId) {
        return;
      }
      this.isSavingActivityDelivery = true;
      try {
        const response = await this.request(`/admin/activities/${activityId}/delivery`, {
          method: "PUT",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            enabled: Boolean(this.activityDeliveryConfig.enabled),
            subject_template: String(this.activityDeliveryConfig.subject_template || "").trim(),
            html_template: String(this.activityDeliveryConfig.html_template || "").trim(),
            notify_on_first_click: Boolean(this.activityDeliveryConfig.notify_on_first_click),
            notify_on_submit: Boolean(this.activityDeliveryConfig.notify_on_submit),
          }),
        });
        const data = response.data || {};
        this.activityDeliveryConfig = {
          ...emptyActivityDeliveryConfig(),
          ...(data.settings || {}),
        };
        this.activityDeliverySummary = {
          ...defaultActivityDeliverySummary(),
          ...(data.summary || {}),
        };
        this.activityDeliveryTemplateVariables = Array.isArray(data.template_variables) ? data.template_variables : [];
        this.pushToast("活动投放配置已保存", "success");
      } catch (error) {
        console.error("活动投放配置保存失败:", error);
        this.pushToast(`活动投放配置保存失败: ${error.message}`, "error");
      } finally {
        this.isSavingActivityDelivery = false;
      }
    },
    async testActivityDeliveryEmail() {
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (!activityId) {
        return;
      }
      const recipient = String(this.activityDeliveryTestRecipient || "").trim();
      if (!recipient) {
        this.pushToast("请先填写测试收件邮箱", "error");
        return;
      }
      this.isTestingActivityDelivery = true;
      try {
        await this.request(`/admin/activities/${activityId}/delivery/test-send`, {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            recipient_email: recipient,
          }),
        });
        this.pushToast("测试邮件已发送", "success");
      } catch (error) {
        console.error("测试邮件发送失败:", error);
        this.pushToast(`测试邮件发送失败: ${error.message}`, "error");
      } finally {
        this.isTestingActivityDelivery = false;
      }
    },
    async sendActivityDeliveryBatch() {
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (!activityId) {
        return;
      }
      if (!window.confirm("确定立即向当前活动下的有效对象批量发送演练邮件吗？")) {
        return;
      }
      this.isSendingActivityDelivery = true;
      try {
        await this.request(`/admin/activities/${activityId}/delivery/send`, {
          method: "POST",
        });
        await this.loadActivityDelivery(activityId);
        this.pushToast("投放批次已创建，后台会自动开始发送", "success");
      } catch (error) {
        console.error("创建投放批次失败:", error);
        this.pushToast(`创建投放批次失败: ${error.message}`, "error");
      } finally {
        this.isSendingActivityDelivery = false;
      }
    },
    async loadActivityDeliveryBatches(activityId) {
      try {
        const response = await this.request(`/admin/activities/${activityId}/delivery/batches`);
        this.activityDeliveryBatches = ((response.data || {}).list || []);
        if (!this.selectedActivityDeliveryBatchId && this.activityDeliveryBatches.length) {
          this.selectedActivityDeliveryBatchId = String(this.activityDeliveryBatches[0].id || "");
        }
      } catch (error) {
        console.error("发送批次加载失败:", error);
        this.pushToast(`发送批次加载失败: ${error.message}`, "error");
        this.activityDeliveryBatches = [];
      }
    },
    async loadActivityDeliveryItems(activityId, batchId = this.selectedActivityDeliveryBatchId) {
      try {
        const query = new URLSearchParams();
        if (batchId) {
          query.set("batch_id", String(batchId));
        }
        const suffix = query.toString() ? `?${query.toString()}` : "";
        const response = await this.request(`/admin/activities/${activityId}/delivery/items${suffix}`);
        this.activityDeliveryItems = ((response.data || {}).list || []);
      } catch (error) {
        console.error("发送明细加载失败:", error);
        this.pushToast(`发送明细加载失败: ${error.message}`, "error");
        this.activityDeliveryItems = [];
      }
    },
    async selectActivityDeliveryBatch(batchId) {
      this.selectedActivityDeliveryBatchId = String(batchId || "");
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (!activityId) {
        return;
      }
      await this.loadActivityDeliveryItems(activityId, this.selectedActivityDeliveryBatchId);
    },
    deliveryBatchStatusClass(status) {
      const normalized = String(status || "").trim();
      if (normalized === "completed") {
        return "bg-emerald-100 text-emerald-700";
      }
      if (normalized === "sending") {
        return "bg-blue-100 text-blue-700";
      }
      if (normalized === "partial_failed") {
        return "bg-amber-100 text-amber-700";
      }
      if (normalized === "failed") {
        return "bg-red-100 text-red-700";
      }
      return "bg-slate-100 text-slate-700";
    },
    deliveryItemStatusClass(status) {
      const normalized = String(status || "").trim();
      if (normalized === "sent") {
        return "bg-emerald-100 text-emerald-700";
      }
      if (normalized === "queued") {
        return "bg-blue-100 text-blue-700";
      }
      if (normalized === "skipped") {
        return "bg-slate-100 text-slate-700";
      }
      return "bg-red-100 text-red-700";
    },
    formatPercent(value) {
      return `${Number(value || 0).toFixed(1)}%`;
    },
};
