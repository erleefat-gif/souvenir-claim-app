// User, link, lottery and settings methods.
window.adminDashboardUserLinkConfigMethods = {
    resetUserFilters() {
      this.searchKeyword = "";
      this.loadUsers(true);
    },
    prevPage() {
      if (this.pagination.current > 1) {
        this.pagination.current -= 1;
        this.loadUsers();
      }
    },
    nextPage() {
      if (this.pagination.current * this.pagination.pageSize < this.pagination.total) {
        this.pagination.current += 1;
        this.loadUsers();
      }
    },
    toggleAllUsers(event) {
      if (event.target.checked) {
        const ids = this.userList.map((user) => user.id);
        this.selectedUserIds = Array.from(new Set([...this.selectedUserIds, ...ids]));
        return;
      }

      const currentIds = new Set(this.userList.map((user) => user.id));
      this.selectedUserIds = this.selectedUserIds.filter((id) => !currentIds.has(id));
    },
    showAddUser() {
      this.currentUser = emptyUser();
      this.showAddUserDialog = true;
    },
    editUser(user) {
      this.currentUser = { ...user };
      this.showAddUserDialog = true;
    },
    async saveUser() {
      try {
        const isEdit = Boolean(this.currentUser.id);
        const method = isEdit ? "PUT" : "POST";
        const payload = {
          username: this.currentUser.username,
          email: this.currentUser.email,
          department: this.currentUser.department,
        };
        if (isEdit) {
          payload.id = this.currentUser.id;
        }

        await this.request("/admin/users", {
          method,
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify(payload),
        });
        this.showAddUserDialog = false;
        this.currentUser = emptyUser();
        await this.loadUsers();
        this.pushToast("用户信息已保存", "success");
      } catch (error) {
        console.error("用户保存失败:", error);
        this.pushToast(`用户保存失败: ${error.message}`, "error");
      }
    },
    async deleteUser(userId) {
      if (!window.confirm(`确定删除用户 #${userId} 吗？`)) {
        return;
      }

      try {
        await this.request(`/admin/users/${userId}`, {
          method: "DELETE",
        });
        this.selectedUserIds = this.selectedUserIds.filter((id) => id !== userId);
        this.linkGenerator.selectedUserIds = this.linkGenerator.selectedUserIds.filter((id) => id !== userId);
        delete this.knownUsers[userId];
        if (this.userList.length === 1 && this.pagination.current > 1) {
          this.pagination.current -= 1;
        }
        await this.loadUsers();
        this.pushToast("用户已删除", "success");
      } catch (error) {
        console.error("删除用户失败:", error);
        this.pushToast(`删除用户失败: ${error.message}`, "error");
      }
    },
    showImportDialog() {
      this.showImport = true;
    },
    handleFileSelect(event) {
      this.importFile = event.target.files[0] || null;
    },
    async handleImport() {
      if (!this.importFile) {
        this.pushToast("请选择要导入的文件", "error");
        return;
      }

      this.isImporting = true;
      const formData = new FormData();
      formData.append("file", this.importFile);

      try {
        const response = await this.request("/admin/import", {
          method: "POST",
          body: formData,
        });
        this.showImport = false;
        this.importFile = null;
        const input = document.getElementById("userFile");
        if (input) {
          input.value = "";
        }
        await this.loadUsers(true);
        this.pushToast(`成功导入 ${response.count || 0} 条用户`, "success");
      } catch (error) {
        console.error("导入失败:", error);
        this.pushToast(`导入失败: ${error.message}`, "error");
      } finally {
        this.isImporting = false;
      }
    },
    async openLinkGenerator(options = {}) {
      const source = options.source || "links";
      const userIds = Array.isArray(options.userIds) ? options.userIds : [];
      await this.ensureTemplatesLoaded(true);
      if (!this.activities.length) {
        await this.loadActivities({ silent: true });
      }
      const defaultActivity = this.assignableActivities[0] || emptyActivitySummary();
      const nextActivityId = String(this.linkGenerator.activityId || options.activityId || (defaultActivity.id || ""));

      this.linkGenerator = {
        ...defaultLinkGenerator(),
        ...this.linkGenerator,
        open: true,
        source,
        activityId: nextActivityId,
        selectedUserIds: Array.from(new Set([...this.linkGenerator.selectedUserIds, ...userIds])),
      };

      if (nextActivityId) {
        this.applyActivityDefaults(nextActivityId);
      }
      this.rememberUsers(userIds.map((id) => this.knownUsers[id]).filter(Boolean));
      this.searchLinkUsers();
    },
    openLinkGeneratorForSelectedUsers() {
      if (!this.selectedUserIds.length) {
        this.pushToast("请先勾选至少一位用户", "error");
        return;
      }
      this.openLinkGenerator({
        source: "user",
        userIds: this.selectedUserIds,
      });
    },
    closeLinkGenerator() {
      this.linkGenerator = {
        ...defaultLinkGenerator(),
        activityId: this.linkGenerator.activityId,
        expireDays: this.linkGenerator.expireDays,
        maxSubmissions: this.linkGenerator.maxSubmissions,
        pageTemplate: this.linkGenerator.pageTemplate,
        templateVersionID: this.linkGenerator.templateVersionID,
      };
    },
    async searchLinkUsers() {
      this.linkGenerator.isSearching = true;
      try {
        const query = new URLSearchParams({
          page: "1",
          pageSize: "20",
        });
        if (this.linkGenerator.searchKeyword.trim()) {
          query.set("keyword", this.linkGenerator.searchKeyword.trim());
        }
        const response = await this.request(`/admin/users?${query.toString()}`);
        this.linkGenerator.searchResults = response.list || [];
        this.rememberUsers(this.linkGenerator.searchResults);
      } catch (error) {
        console.error("链接生成用户搜索失败:", error);
        this.pushToast(`用户搜索失败: ${error.message}`, "error");
      } finally {
        this.linkGenerator.isSearching = false;
      }
    },
    isLinkGeneratorUserSelected(userId) {
      return this.linkGenerator.selectedUserIds.includes(userId);
    },
    toggleLinkGeneratorUser(user) {
      this.rememberUsers([user]);
      if (this.isLinkGeneratorUserSelected(user.id)) {
        this.linkGenerator.selectedUserIds = this.linkGenerator.selectedUserIds.filter((id) => id !== user.id);
      } else {
        this.linkGenerator.selectedUserIds = [...this.linkGenerator.selectedUserIds, user.id];
      }
    },
    removeLinkGeneratorUser(userId) {
      this.linkGenerator.selectedUserIds = this.linkGenerator.selectedUserIds.filter((id) => id !== userId);
    },
    async submitGeneratedLinks() {
      const activityId = Number.parseInt(this.linkGenerator.activityId, 10);
      const userIds = Array.from(new Set(this.linkGenerator.selectedUserIds)).filter((id) => Number(id) > 0);
      const expireDays = Number.parseInt(this.linkGenerator.expireDays, 10);
      const maxSubmissions = Number.parseInt(this.linkGenerator.maxSubmissions, 10);
      const selectedOption = this.findPublishedTemplateOption(this.linkGenerator.templateVersionID, this.linkGenerator.pageTemplate);
      const pageTemplate = String((selectedOption && selectedOption.template_type) || this.linkGenerator.pageTemplate || "lottery").trim().toLowerCase();
      const templateVersionID = Number.parseInt(this.linkGenerator.templateVersionID, 10) || 0;

      if (!Number.isInteger(activityId) || activityId < 1) {
        this.pushToast("请先选择归属活动", "error");
        return;
      }
      if (!userIds.length) {
        this.pushToast("请先选择至少一位用户", "error");
        return;
      }
      if (Number.isNaN(expireDays) || expireDays < 1) {
        this.pushToast("有效期必须大于等于 1 天", "error");
        return;
      }
      if (Number.isNaN(maxSubmissions) || maxSubmissions < 1) {
        this.pushToast("提交次数上限必须大于等于 1", "error");
        return;
      }
      if (!validLinkTemplateValues.has(pageTemplate)) {
        this.pushToast("请选择有效的页面模板", "error");
        return;
      }

      this.linkGenerator.isSubmitting = true;
      try {
        const response = await this.request("/admin/links", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            activity_id: activityId,
            user_ids: userIds,
            expires_in: expireDays,
            max_submissions: maxSubmissions,
            page_template: pageTemplate,
            template_version_id: templateVersionID,
          }),
        });

        if (this.linkGenerator.source === "user") {
          this.selectedUserIds = [];
        }
        const createdActivity = this.activities.find((item) => item.id === activityId) || emptyActivitySummary();
        this.closeLinkGenerator();
        await this.fetchLatestLinks();
        this.pushToast(`成功生成 ${response.count || 0} 条专属链接`, "success");
        if (createdActivity.id) {
          this.navigateToActivitySection(createdActivity.id, "links");
        } else {
          this.navigateToTab("activities");
        }
      } catch (error) {
        console.error("链接生成失败:", error);
        this.pushToast(`链接生成失败: ${error.message}`, "error");
      } finally {
        this.linkGenerator.isSubmitting = false;
      }
    },
    async fetchLatestLinks() {
      this.isLoadingLinks = true;
      try {
        const query = this.buildLinkListQuery();
        const url = query ? `/admin/links?${query}` : "/admin/links";
        const response = await this.request(url);
        this.generatedLinks = (response.data || []).map((item) => ({
          ...item,
          is_active: Boolean(item.is_active),
          is_paused: Boolean(item.is_paused),
          is_deleted: Boolean(item.is_deleted),
          can_delete: Boolean(item.can_delete),
          page_template: item.page_template || "manual",
          page_template_label: item.page_template_label || "手动选择页",
          dingtalk_notify_enabled: Boolean(item.dingtalk_notify_enabled),
          dingtalk_notify_on_first_click: item.dingtalk_notify_on_first_click !== false,
          dingtalk_notify_on_submit: item.dingtalk_notify_on_submit !== false,
          activity: {
            ...emptyActivitySummary(),
            ...(item.activity || {}),
          },
        }));
      } catch (error) {
        console.error("链接列表加载失败:", error);
        this.pushToast(`链接列表加载失败: ${error.message}`, "error");
      } finally {
        this.isLoadingLinks = false;
      }
    },
    openLinkDetail(hash) {
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (activityId > 0 && this.activeTab === "activities" && this.activityWorkbench.tab === "links") {
        this.navigateToActivitySection(activityId, "links", { hash });
        return;
      }
      this.loadLinkDetail(hash);
    },
    async loadLinkDetail(hash) {
      this.isLoadingLinkDetail = true;
      try {
        await this.ensureTemplatesLoaded(true);
        const response = await this.request(`/admin/links/${encodeURIComponent(hash)}`);
        this.linkDetail = this.normalizeLinkDetailPayload(response.data || {});
        this.linkEditForm = this.buildLinkEditForm(this.linkDetail);
        return this.linkDetail;
      } catch (error) {
        console.error("链接详情加载失败:", error);
        this.pushToast(`链接详情加载失败: ${error.message}`, "error");
        this.resetLinkDetailState();
        return null;
      } finally {
        this.isLoadingLinkDetail = false;
      }
    },
    showLinkListView() {
      this.resetLinkDetailState();
      const activityId = Number.parseInt(this.activityWorkbench.activity && this.activityWorkbench.activity.id, 10);
      if (activityId > 0 && this.activeTab === "activities" && this.activityWorkbench.tab === "links") {
        this.navigateToActivitySection(activityId, "links");
        return;
      }
    },
    async toggleLinkPause(link) {
      if (!this.canManageLink(link)) {
        return;
      }

      const nextPaused = !Boolean(link.is_paused);
      try {
        const response = await this.request(`/admin/links/${encodeURIComponent(link.hash)}`, {
          method: "PUT",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            activity_id: link.activity && link.activity.id ? link.activity.id : "",
            is_paused: nextPaused,
            max_submissions: Number.parseInt(link.max_submissions, 10) || 1,
            page_template: link.page_template || "manual",
            template_version_id: Number.parseInt(link.template_version_id, 10) || 0,
            expires_at: link.expires_raw || link.expires,
            dingtalk_notify_enabled: Boolean(link.dingtalk_notify_enabled),
            dingtalk_notify_on_first_click: link.dingtalk_notify_on_first_click !== false,
            dingtalk_notify_on_submit: link.dingtalk_notify_on_submit !== false,
          }),
        });

        if (this.linkDetail.hash === link.hash) {
          this.linkDetail = this.normalizeLinkDetailPayload(response.data || {});
          this.linkEditForm = this.buildLinkEditForm(this.linkDetail);
        }
        await this.fetchLatestLinks();
        this.pushToast(nextPaused ? "链接已暂停提交" : "链接已恢复提交", "success");
      } catch (error) {
        console.error("链接暂停状态更新失败:", error);
        this.pushToast(`操作失败: ${error.message}`, "error");
      }
    },
    async saveLinkSettings() {
      if (!this.linkDetail.hash) {
        return;
      }

      const maxSubmissions = Number.parseInt(this.linkEditForm.max_submissions, 10);
      const activityId = Number.parseInt(this.linkEditForm.activity_id, 10);
      const selectedOption = this.findPublishedTemplateOption(this.linkEditForm.template_version_id, this.linkEditForm.page_template);
      const pageTemplate = String((selectedOption && selectedOption.template_type) || this.linkEditForm.page_template || "").trim().toLowerCase();
      const templateVersionID = Number.parseInt(this.linkEditForm.template_version_id, 10) || 0;
      const expiresAt = String(this.linkEditForm.expires_at || "").trim();

      if (!Number.isInteger(activityId) || activityId < 1) {
        this.pushToast("请选择归属活动", "error");
        return;
      }
      if (Number.isNaN(maxSubmissions) || maxSubmissions < 1) {
        this.pushToast("提交次数上限必须大于等于 1", "error");
        return;
      }
      if (!validLinkTemplateValues.has(pageTemplate)) {
        this.pushToast("请选择有效的页面模板", "error");
        return;
      }
      if (!expiresAt) {
        this.pushToast("请填写截止时间", "error");
        return;
      }

      this.isSavingLinkEdit = true;
      try {
        const response = await this.request(`/admin/links/${encodeURIComponent(this.linkDetail.hash)}`, {
          method: "PUT",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            activity_id: activityId,
            is_paused: Boolean(this.linkEditForm.is_paused),
            max_submissions: maxSubmissions,
            page_template: pageTemplate,
            template_version_id: templateVersionID,
            expires_at: expiresAt,
            dingtalk_notify_enabled: Boolean(this.linkEditForm.dingtalk_notify_enabled),
            dingtalk_notify_on_first_click: Boolean(this.linkEditForm.dingtalk_notify_on_first_click),
            dingtalk_notify_on_submit: Boolean(this.linkEditForm.dingtalk_notify_on_submit),
          }),
        });

        this.linkDetail = this.normalizeLinkDetailPayload(response.data || {});
        this.linkEditForm = this.buildLinkEditForm(this.linkDetail);
        await this.fetchLatestLinks();
        this.pushToast("链接设置已更新", "success");
      } catch (error) {
        console.error("链接设置更新失败:", error);
        this.pushToast(`链接设置更新失败: ${error.message}`, "error");
      } finally {
        this.isSavingLinkEdit = false;
      }
    },
    async deleteLink(hash) {
      if (!window.confirm("确定删除这条链接吗？删除后链接将立即失效，默认不会再出现在列表中。")) {
        return;
      }

      try {
        await this.request(`/admin/links/${hash}`, {
          method: "DELETE",
        });
        if (this.linkDetail.hash === hash) {
          this.showLinkListView();
        }
        await this.fetchLatestLinks();
        this.pushToast("链接已删除并停用", "success");
      } catch (error) {
        console.error("链接删除失败:", error);
        this.pushToast(`链接删除失败: ${error.message}`, "error");
      }
    },
    async loadLotteryPrizes() {
      this.isLoadingLotteryPrizes = true;
      try {
        const response = await this.request("/admin/lottery/prizes");
        const data = response.data || {};
        this.lotteryStats = {
          ...defaultLotteryStats(),
          ...(data.stats || {}),
        };
        this.lotteryPrizes = data.prizes || [];

        if (this.showLotteryPrizeDetailDialog && this.lotteryPrizeDetail.prize.id) {
          const current = this.lotteryPrizes.find((item) => item.id === this.lotteryPrizeDetail.prize.id);
          if (current) {
            await this.loadLotteryPrizeDetail(current.id);
          } else {
            this.closeLotteryPrizeDetail();
          }
        }
      } catch (error) {
        console.error("抽奖奖项加载失败:", error);
        this.pushToast(`抽奖奖项加载失败: ${error.message}`, "error");
      } finally {
        this.isLoadingLotteryPrizes = false;
      }
    },
    async loadLotteryPrizeDetail(id) {
      this.showLotteryPrizeDetailDialog = true;
      this.isLoadingLotteryPrizeDetail = true;
      try {
        const response = await this.request(`/admin/lottery/prizes/${id}`);
        this.lotteryPrizeDetail = {
          ...emptyLotteryPrizeDetail(),
          ...(response.data || {}),
          prize: {
            ...emptyLotteryPrize(),
            ...((response.data || {}).prize || {}),
          },
          records: (response.data || {}).records || [],
        };
      } catch (error) {
        console.error("奖项详情加载失败:", error);
        this.pushToast(`奖项详情加载失败: ${error.message}`, "error");
        this.showLotteryPrizeDetailDialog = false;
        this.lotteryPrizeDetail = emptyLotteryPrizeDetail();
      } finally {
        this.isLoadingLotteryPrizeDetail = false;
      }
    },
    closeLotteryPrizeDetail() {
      this.showLotteryPrizeDetailDialog = false;
      this.lotteryPrizeDetail = emptyLotteryPrizeDetail();
      this.isLoadingLotteryPrizeDetail = false;
    },
    handleGlobalKeydown(event) {
      if (event.key === "Escape" && this.showLotteryPrizeDetailDialog) {
        this.closeLotteryPrizeDetail();
      }
    },
    openLotteryPrizeCreate() {
      this.lotteryPrizeDialogMode = "create";
      this.lotteryPrizeForm = {
        ...emptyLotteryPrizeForm(),
        display_order: this.lotteryPrizes.length + 1,
        is_active: true,
      };
      this.showLotteryPrizeDialog = true;
    },
    openLotteryPrizeEdit(prize) {
      this.lotteryPrizeDialogMode = "edit";
      this.lotteryPrizeForm = {
        id: prize.id,
        prize_key: prize.prize_key || "",
        title: prize.title || "",
        category: prize.category || "",
        value_label: prize.value_label || "",
        total_stock: prize.total_stock || 0,
        display_order: prize.display_order || 1,
        is_active: Boolean(prize.is_active),
      };
      this.showLotteryPrizeDialog = true;
    },
    closeLotteryPrizeDialog() {
      this.showLotteryPrizeDialog = false;
      this.lotteryPrizeDialogMode = "create";
      this.lotteryPrizeForm = emptyLotteryPrizeForm();
    },
    async saveLotteryPrize() {
      const payload = {
        prize_key: String(this.lotteryPrizeForm.prize_key || "").trim(),
        title: String(this.lotteryPrizeForm.title || "").trim(),
        category: String(this.lotteryPrizeForm.category || "").trim(),
        value_label: String(this.lotteryPrizeForm.value_label || "").trim(),
        total_stock: Number.parseInt(this.lotteryPrizeForm.total_stock, 10),
        display_order: Number.parseInt(this.lotteryPrizeForm.display_order, 10),
        is_active: Boolean(this.lotteryPrizeForm.is_active),
      };

      if (!payload.title || !payload.category || !payload.value_label) {
        this.pushToast("请完整填写奖项标题、分类和面值", "error");
        return;
      }
      if (Number.isNaN(payload.total_stock) || payload.total_stock < 0) {
        this.pushToast("库存总量必须是大于等于 0 的数字", "error");
        return;
      }
      if (Number.isNaN(payload.display_order) || payload.display_order < 1) {
        this.pushToast("排序值必须大于等于 1", "error");
        return;
      }
      if (this.lotteryPrizeDialogMode === "create" && !payload.prize_key) {
        this.pushToast("新增奖项时请填写唯一标识", "error");
        return;
      }

      try {
        const isEdit = this.lotteryPrizeDialogMode === "edit" && this.lotteryPrizeForm.id;
        const response = await this.request(
          isEdit ? `/admin/lottery/prizes/${this.lotteryPrizeForm.id}` : "/admin/lottery/prizes",
          {
            method: isEdit ? "PUT" : "POST",
            headers: {
              "Content-Type": "application/json",
            },
            body: JSON.stringify(payload),
          },
        );

        this.closeLotteryPrizeDialog();
        await this.loadLotteryPrizes();
        if (response.data && response.data.id) {
          await this.loadLotteryPrizeDetail(response.data.id);
        }
        this.pushToast(isEdit ? "奖项已更新" : "奖项已创建", "success");
      } catch (error) {
        console.error("奖项保存失败:", error);
        this.pushToast(`奖项保存失败: ${error.message}`, "error");
      }
    },
    async loadConfig() {
      try {
        const response = await this.request("/admin/config");
        const data = response.data || {};
        this.loggingConfig = { ...this.loggingConfig, ...(data.logging || {}) };
        this.emailConfig = this.buildEmailConfigState(data.email || {});
        this.dingtalkConfig = { ...this.dingtalkConfig, ...(data.dingtalk || {}) };
      } catch (error) {
        console.error("配置加载失败:", error);
        this.pushToast(`配置加载失败: ${error.message}`, "error");
      }
    },
    async saveConfig() {
      try {
        await this.request("/admin/config", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            logging: { ...this.loggingConfig },
            email: {
              ...this.emailConfig,
              provider_key: this.normalizeEmailProviderKey(this.emailConfig.provider_key),
            },
            dingtalk: { ...this.dingtalkConfig },
          }),
        });
        await this.loadConfig();
        this.pushToast("配置保存成功", "success");
      } catch (error) {
        console.error("配置保存失败:", error);
        this.pushToast(`配置保存失败: ${error.message}`, "error");
      }
    },
    async testEmailConfig() {
      const recipient = String(this.emailTestRecipient || "").trim();
      if (!recipient) {
        this.pushToast("请填写测试收件邮箱", "error");
        return;
      }
      try {
        await this.request("/admin/config/delivery/test", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            recipient_email: recipient,
            email: {
              ...this.emailConfig,
              provider_key: this.normalizeEmailProviderKey(this.emailConfig.provider_key),
            },
          }),
        });
        this.pushToast("测试邮件已发送", "success");
      } catch (error) {
        console.error("测试邮件发送失败:", error);
        this.pushToast(`测试邮件发送失败: ${this.friendlyEmailConfigErrorMessage(error)}`, "error");
      }
    },
    async testDingTalkConfig() {
      try {
        await this.request("/admin/config/notifications/test", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            message: String(this.dingtalkTestMessage || "").trim(),
          }),
        });
        this.pushToast("测试通知已发送", "success");
      } catch (error) {
        console.error("测试通知发送失败:", error);
        this.pushToast(`测试通知发送失败: ${error.message}`, "error");
      }
    },
};
