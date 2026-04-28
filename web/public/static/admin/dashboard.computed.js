// Derived UI state for the admin console.
window.adminDashboardComputed = {
    userPageStart() {
      if (!this.pagination.total) {
        return 0;
      }
      return (this.pagination.current - 1) * this.pagination.pageSize + 1;
    },
    userPageEnd() {
      if (!this.pagination.total) {
        return 0;
      }
      return Math.min(this.pagination.current * this.pagination.pageSize, this.pagination.total);
    },
    submissionPageStart() {
      if (!this.submissionPagination.total) {
        return 0;
      }
      return (this.submissionPagination.current - 1) * this.submissionPagination.pageSize + 1;
    },
    submissionPageEnd() {
      if (!this.submissionPagination.total) {
        return 0;
      }
      return Math.min(
        this.submissionPagination.current * this.submissionPagination.pageSize,
        this.submissionPagination.total,
      );
    },
    submissionTotalPages() {
      const total = Number(this.submissionPagination.total || 0);
      const pageSize = Number(this.submissionPagination.pageSize || 10);
      if (total < 1) {
        return 1;
      }
      return Math.max(1, Math.ceil(total / Math.max(1, pageSize)));
    },
    accessAnalyticsPageStart() {
      if (!this.accessAnalyticsPagination.total) {
        return 0;
      }
      return (this.accessAnalyticsPagination.current - 1) * this.accessAnalyticsPagination.pageSize + 1;
    },
    accessAnalyticsPageEnd() {
      if (!this.accessAnalyticsPagination.total) {
        return 0;
      }
      return Math.min(
        this.accessAnalyticsPagination.current * this.accessAnalyticsPagination.pageSize,
        this.accessAnalyticsPagination.total,
      );
    },
    selectedSubmissionCount() {
      return this.selectedSubmissionIds.length;
    },
    allSelectedSubmissionsOnPage() {
      return (
        this.submissionList.length > 0 &&
        this.submissionList.every((item) => this.selectedSubmissionIds.includes(item.id))
      );
    },
    submissionHasActiveFilters() {
      return Object.values(this.submissionFilters).some((value) => Boolean(value));
    },
    accessAnalyticsHasActiveFilters() {
      const filters = this.accessAnalyticsFilters || {};
      return ["linkHash", "pageTemplate", "activity_id", "delivery_scope", "dateFrom", "dateTo"]
        .some((key) => Boolean(filters[key]));
    },
    selectedUserCount() {
      return this.selectedUserIds.length;
    },
    allSelectedUsersOnPage() {
      return this.userList.length > 0 && this.userList.every((user) => this.selectedUserIds.includes(user.id));
    },
    selectedUsersForGeneration() {
      return this.linkGenerator.selectedUserIds
        .map((id) => this.knownUsers[id] || { id, username: `用户 #${id}`, email: "", department: "" })
        .filter(Boolean);
    },
    assignableActivities() {
      return this.activities.filter((activity) => activity && activity.id && activity.status !== "archived");
    },
    selectedActivityForGeneration() {
      const selectedId = Number.parseInt(this.linkGenerator.activityId, 10);
      if (!Number.isInteger(selectedId) || selectedId < 1) {
        return emptyActivitySummary();
      }
      return this.activities.find((activity) => activity.id === selectedId) || emptyActivitySummary();
    },
    liveGeneratedLinks() {
      return this.generatedLinks.filter((link) => !Boolean(link.is_deleted));
    },
    isViewingLinkDetail() {
      return Boolean(this.linkDetail.hash);
    },
    hasSelectedAccessAnalyticsLink() {
      return Boolean(this.accessAnalyticsCurrentLink.hash);
    },
    activityWorkbenchLinks() {
      const activityId = Number(this.activityWorkbench.activity && this.activityWorkbench.activity.id);
      if (!activityId) {
        return [];
      }
      return this.generatedLinks.filter((link) => Number((link.activity || {}).id) === activityId);
    },
    activityWorkbenchLinkTotal() {
      return this.activityWorkbenchLinks.length;
    },
    activityWorkbenchActiveLinkCount() {
      return this.activityWorkbenchLinks.filter((link) => !link.is_paused && !link.is_deleted).length;
    },
    activityWorkbenchPausedLinkCount() {
      return this.activityWorkbenchLinks.filter((link) => Boolean(link.is_paused)).length;
    },
    activityWorkbenchSubmittedLinkCount() {
      return this.activityWorkbenchLinks.filter((link) => Number(link.submission_count || 0) > 0).length;
    },
    activityWorkbenchLinkHintTitle() {
      const total = this.activityWorkbenchLinkTotal;
      const paused = this.activityWorkbenchPausedLinkCount;
      const submitted = this.activityWorkbenchSubmittedLinkCount;
      if (!total) {
        return "先生成第一批专属链接";
      }
      if (paused > 0) {
        return `有 ${paused} 条链接处于暂停状态`;
      }
      if (submitted > 0) {
        return `已有 ${submitted} 条链接产生提交`;
      }
      return "链接池已准备就绪";
    },
    activityWorkbenchLinkHintText() {
      const total = this.activityWorkbenchLinkTotal;
      const paused = this.activityWorkbenchPausedLinkCount;
      const submitted = this.activityWorkbenchSubmittedLinkCount;
      if (!total) {
        return "建议先按当前活动默认模板生成一批链接，再根据投放对象和模板表现继续细调。";
      }
      if (paused > 0) {
        return "可以先检查暂停原因，确认是否需要恢复这些链接，或直接进入详情调整模板、时效和提交限制。";
      }
      if (submitted > 0) {
        return "当前已经有真实反馈，下一步适合去看投放结果或访问分析，确认点击与提交转化是否匹配。";
      }
      return "当前链接状态比较稳定，可以继续扩充投放对象，或者在生成下一批前先预览模板。";
    },
    isActivityDetailRoute() {
      return this.activeTab === "activities" && Boolean(this.activityWorkbench.open && this.activityWorkbench.activity && this.activityWorkbench.activity.id);
    },
    currentActivityWorkbenchTabLabel() {
      return this.activityWorkbenchTabOptions.find((option) => option.value === this.activityWorkbench.tab)?.label || "基础信息";
    },
    currentConfigSectionLabel() {
      return this.configSectionOptions.find((option) => option.value === this.configSection)?.label || "业务设置";
    },
    activePrimaryTabLabel() {
      if (this.activeTab === "config") {
        return `设置 / ${this.currentConfigSectionLabel}`;
      }
      if (this.activeTab === "activities" && this.isActivityDetailRoute) {
        return `活动 / ${this.currentActivityWorkbenchTabLabel}`;
      }
      const labelMap = {
        activities: "活动中心",
        templates: "模板资产",
        submissions: "提交工作台",
        analytics: "分析中心",
        users: "用户导入",
        config: "设置",
      };
      return labelMap[this.activeTab] || "控制台";
    },
    shellContextLabel() {
      if (this.isActivityDetailRoute) {
        return this.activityWorkbench.activity.title || "当前活动";
      }
      if (this.activeTab === "templates" && this.currentTemplateRecord.id) {
        return this.currentTemplateRecord.name || "模板详情";
      }
      if (this.activeTab === "submissions" && this.submissionFilters.activity_id) {
        const activity = this.findActivityByID(this.submissionFilters.activity_id);
        return activity && activity.title ? activity.title : "按活动筛选";
      }
      if (this.activeTab === "analytics" && this.accessAnalyticsFilters.activity_id) {
        const activity = this.findActivityByID(this.accessAnalyticsFilters.activity_id);
        return activity && activity.title ? activity.title : "按活动筛选";
      }
      if (this.activeTab === "config") {
        return this.currentConfigSectionLabel;
      }
      return "";
    },
    shellTopbarHint() {
      if (this.isActivityDetailRoute) {
        return "围绕活动统一处理模板、表单、投放、链接和数据";
      }
      const hintMap = {
        activities: "统一掌控活动、链接归属与投放入口",
        templates: "模板上传、预览、发布与一键套用",
        submissions: "待处理记录、流程状态与批量流转",
        analytics: "访问漏斗、趋势洞察与活动表现",
        users: "导入对象、筛选用户与批量生成链接",
        config: "业务配置、通知、投放与系统状态",
      };
      return hintMap[this.activeTab] || "统一管理安全演练流程";
    },
    submissionAdvancedFilterCount() {
      const filters = this.submissionFilters || {};
      return ["model", "assignee_name", "tag", "dateFrom", "dateTo"]
        .filter((key) => Boolean(filters[key])).length;
    },
    accessAnalyticsAdvancedFilterCount() {
      const filters = this.accessAnalyticsFilters || {};
      return ["pageTemplate", "delivery_scope", "dateFrom", "dateTo"]
        .filter((key) => Boolean(filters[key])).length;
    },
    submissionCompletionRate() {
      const total = Number(this.submissionStats.total || 0);
      const completed = Number(this.submissionStats.completed_count || 0);
      if (total <= 0) {
        return 0;
      }
      return (completed / total) * 100;
    },
    submissionWorkbenchHintTitle() {
      const waiting = Number(this.submissionStats.new_count || 0);
      const processing = Number(this.submissionStats.processing_count || 0);
      if (waiting > 0) {
        return `先清理 ${waiting} 条待处理`;
      }
      if (processing > 0) {
        return `推进 ${processing} 条处理中记录`;
      }
      return "当前队列比较干净";
    },
    submissionWorkbenchHintText() {
      const waiting = Number(this.submissionStats.new_count || 0);
      const processing = Number(this.submissionStats.processing_count || 0);
      if (waiting > 0) {
        return "建议先按活动或负责人筛一轮，再用批量流转把明显同类的记录集中处理。";
      }
      if (processing > 0) {
        return "当前没有明显积压，优先检查负责人、跟进时间和备注是否完整。";
      }
      return "可以把注意力切到活动投放和访问分析，确认新的演练数据是否正在进入。";
    },
    activityDeliveryComputedClickRate() {
      const planned = Number(this.activityDeliverySummary.planned_total || 0);
      const clicked = Number(this.activityDeliverySummary.clicked_recipients || 0);
      if (planned <= 0) {
        return 0;
      }
      return (clicked / planned) * 100;
    },
    activityDeliveryComputedSubmitRate() {
      const planned = Number(this.activityDeliverySummary.planned_total || 0);
      const submitted = Number(this.activityDeliverySummary.submitted_recipients || 0);
      if (planned <= 0) {
        return 0;
      }
      return (submitted / planned) * 100;
    },
    activityDeliveryFlowHint() {
      const planned = Number(this.activityDeliverySummary.planned_total || 0);
      const clicked = Number(this.activityDeliverySummary.clicked_recipients || 0);
      const submitted = Number(this.activityDeliverySummary.submitted_recipients || 0);
      if (planned <= 0) {
        return "当前还没有可发对象，建议先整理投放名单或从全局用户加入。";
      }
      if (clicked <= 0) {
        return "名单已准备好，下一步重点关注首轮点击是否出现。";
      }
      if (submitted <= 0) {
        return "已经开始产生点击，建议继续观察提交转化和表单完成情况。";
      }
      return "点击和提交链路都已形成，可以开始对比模板表现和投放效果。";
    },
    activityDeliveryExecutionHint() {
      if (!this.activityDeliveryConfig.enabled) {
        return "当前活动未启用邮件投放，但仍然可以维护投放对象、唯一链接和后续结果统计。";
      }
      if (!Number(this.activityDeliverySummary.planned_total || 0)) {
        return "邮件配置已启用，但当前还没有应发送对象，建议先整理投放名单再发测试邮件。";
      }
      if (!this.activityDeliveryTestRecipient) {
        return "建议先填写测试收件邮箱发送一封样例邮件，确认模板和 SMTP 配置后再创建正式批次。";
      }
      return "当前已经具备发信条件，可以先发测试邮件，再创建正式批次并观察点击率与提交率。";
    },
    emailProviderPreset() {
      return emailProviderPresetMap[this.normalizeEmailProviderKey(this.emailConfig.provider_key)] || emailProviderPresetMap[defaultEmailProviderKey];
    },
    emailProviderList() {
      return emailProviderOptions;
    },
    publishedTemplateOptions() {
      const options = Array.isArray(this.templateManager.options) && this.templateManager.options.length
        ? this.templateManager.options
        : fallbackPublishedTemplateOptions();
      return options.map((option) => this.normalizePublishedTemplateOption(option));
    },
    currentTemplateRecord() {
      const templateId = Number.parseInt(this.templateManager.selectedTemplateId, 10);
      if (templateId > 0) {
        if (Number(this.templateManager.currentTemplate && this.templateManager.currentTemplate.id) === templateId) {
          return this.templateManager.currentTemplate;
        }
        return this.templateManager.list.find((item) => Number(item.id) === templateId)
          || this.templateManager.currentTemplate
          || emptyTemplateRecord();
      }
      return this.templateManager.currentTemplate || emptyTemplateRecord();
    },
    currentTemplateLatestVersionRecord() {
      const latestVersion = this.currentTemplateRecord && this.currentTemplateRecord.latest_version;
      if (latestVersion && latestVersion.id) {
        return this.normalizeTemplateVersionRecord(latestVersion);
      }
      return emptyTemplateVersion();
    },
    currentTemplateLatestDraftVersionRecord() {
      const latestDraftVersion = this.currentTemplateRecord && this.currentTemplateRecord.latest_draft_version;
      if (latestDraftVersion && latestDraftVersion.id) {
        return this.normalizeTemplateVersionRecord(latestDraftVersion);
      }
      return emptyTemplateVersion();
    },
    currentTemplateVersionRecord() {
      const versionId = Number.parseInt(this.templateManager.selectedVersionId, 10);
      if (versionId > 0) {
        return this.templateManager.versions.find((item) => Number(item.id) === versionId)
          || emptyTemplateVersion();
      }
      const publishedVersion = this.currentTemplateRecord && this.currentTemplateRecord.published_version;
      if (publishedVersion && publishedVersion.id) {
        return publishedVersion;
      }
      if (this.currentTemplateLatestDraftVersionRecord.id) {
        return this.currentTemplateLatestDraftVersionRecord;
      }
      if (this.currentTemplateLatestVersionRecord.id) {
        return this.currentTemplateLatestVersionRecord;
      }
      return this.templateManager.versions[0] || emptyTemplateVersion();
    },
    currentTemplatePublishedVersionRecord() {
      const publishedVersion = this.currentTemplateRecord && this.currentTemplateRecord.published_version;
      if (publishedVersion && publishedVersion.id) {
        return this.normalizeTemplateVersionRecord(publishedVersion);
      }
      return emptyTemplateVersion();
    },
    templateApplyTargetVersion() {
      const versionId = Number.parseInt(this.templateManager.applyVersionId, 10) || 0;
      if (versionId > 0) {
        const fromVersions = this.templateManager.versions.find((item) => Number(item.id) === versionId);
        if (fromVersions) {
          return this.normalizeTemplateVersionRecord(fromVersions);
        }
      }
      if (this.currentTemplatePublishedVersionRecord.id) {
        return this.currentTemplatePublishedVersionRecord;
      }
      return emptyTemplateVersion();
    },
    templateApplyActivities() {
      const keyword = String(this.templateManager.applySearchKeyword || "").trim().toLowerCase();
      const candidates = this.assignableActivities.slice();
      if (!keyword) {
        return candidates;
      }
      return candidates.filter((activity) => {
        const haystack = [
          activity.title,
          activity.activity_key,
          activity.description,
          activity.template_name,
        ]
          .map((item) => String(item || "").trim().toLowerCase())
          .join(" ");
        return haystack.includes(keyword);
      });
    },
    templateApplySelectedActivity() {
      return this.findActivityByID(this.templateManager.applySelectedActivityId) || emptyActivitySummary();
    },
    templatePublishedCount() {
      return this.templateManager.list.filter((item) => item && item.published_version && item.published_version.id).length;
    },
    templateUploadedCount() {
      return this.templateManager.list.filter((item) => String(item.source_type || "").trim().toLowerCase() === "uploaded").length;
    },
    templateBuiltinCount() {
      return this.templateManager.list.filter((item) => String(item.source_type || "").trim().toLowerCase() !== "uploaded").length;
    },
    templateUploadSelectionSummary() {
      if (this.templateManager.uploadFile) {
        return `当前 ZIP：${this.templateManager.uploadFile.name}`;
      }
      if (Array.isArray(this.templateManager.uploadDirectoryFiles) && this.templateManager.uploadDirectoryFiles.length) {
        const rootLabel = String(this.templateManager.uploadDirectoryRoot || "").trim() || "模板目录";
        return `当前目录：${rootLabel} · ${this.templateManager.uploadDirectoryFiles.length} 个文件`;
      }
      return "还未选择 ZIP 或模板目录";
    },
    templateWorkspaceHintTitle() {
      if (!this.templateManager.list.length) {
        return "先上传第一个模板包";
      }
      if (this.currentTemplateRecord.id && this.currentTemplatePublishedVersionRecord.id) {
        return `模板“${this.currentTemplateRecord.name || "当前模板"}”已可直接套用`;
      }
      if (this.currentTemplateRecord.id) {
        return `先发布“${this.currentTemplateRecord.name || "当前模板"}”的可用版本`;
      }
      if (this.templatePublishedCount > 0) {
        return `已有 ${this.templatePublishedCount} 个模板可直接投入活动`;
      }
      return "模板库已有内容，下一步先完成首个版本发布";
    },
    templateWorkspaceHintText() {
      if (!this.templateManager.list.length) {
        return "上传 ZIP 模板包后，先用 Mock 预览确认结构，再发布为活动可用版本。";
      }
      if (this.currentTemplateRecord.id && this.currentTemplatePublishedVersionRecord.id) {
        return "可以直接 Mock 预览、设为活动默认模板，或者进入最近套用的活动继续生成链接。";
      }
      if (this.currentTemplateRecord.id) {
        return "当前模板还没有可直接使用的发布版本，建议先看校验结果，再决定是否发布。";
      }
      if (this.templatePublishedCount > 0) {
        return "模板库已经具备可用资产，下一步更适合直接挑一个已发布版本套用到活动，再继续投放。";
      }
      return "先把模板从上传、预览、发布这条链路跑通，后续才能作为活动默认模板去使用。";
    },
};
