// Submission and analytics workspace methods.
window.adminDashboardSubmissionAnalyticsMethods = {
    resetSubmissionFilters() {
      this.submissionFilters = defaultSubmissionFilters();
      this.submissionPageJump = "1";
      this.loadSubmissions(true);
    },
    setSubmissionPageSize(value) {
      const pageSize = Number.parseInt(value, 10);
      if (!Number.isInteger(pageSize) || pageSize < 1 || pageSize === this.submissionPagination.pageSize) {
        return;
      }
      this.submissionPagination.pageSize = pageSize;
      this.submissionPageJump = "1";
      this.loadSubmissions(true);
    },
    goToSubmissionPage(page) {
      const normalized = Number.parseInt(page, 10);
      if (!Number.isInteger(normalized)) {
        return;
      }
      const target = Math.min(this.submissionTotalPages, Math.max(1, normalized));
      if (target === this.submissionPagination.current) {
        this.submissionPageJump = String(target);
        return;
      }
      this.submissionPagination.current = target;
      this.submissionPageJump = String(target);
      this.loadSubmissions();
    },
    jumpToSubmissionPage() {
      const raw = String(this.submissionPageJump || "").trim();
      const target = Number.parseInt(raw, 10);
      if (!Number.isInteger(target)) {
        this.pushToast("请输入有效页码", "error");
        this.submissionPageJump = String(this.submissionPagination.current);
        return;
      }
      this.goToSubmissionPage(target);
    },
    prevSubmissionPage() {
      this.goToSubmissionPage(this.submissionPagination.current - 1);
    },
    nextSubmissionPage() {
      this.goToSubmissionPage(this.submissionPagination.current + 1);
    },
    toggleAllSubmissions(event) {
      if (event.target.checked) {
        const ids = this.submissionList.map((item) => item.id);
        this.selectedSubmissionIds = Array.from(new Set([...this.selectedSubmissionIds, ...ids]));
        return;
      }

      const currentIds = new Set(this.submissionList.map((item) => item.id));
      this.selectedSubmissionIds = this.selectedSubmissionIds.filter((id) => !currentIds.has(id));
    },
    async openSubmissionDetail(id) {
      try {
        const response = await this.request(`/admin/submissions/${id}`);
        this.currentSubmission = {
          ...emptySubmissionRecord(),
          ...(response.data || {}),
        };
        this.submissionForm = {
          model: this.currentSubmission.model,
          name: this.currentSubmission.name,
          employee_id: this.currentSubmission.employee_id,
          phone: this.currentSubmission.phone,
          address: this.currentSubmission.address,
          workflow_status: this.currentSubmission.workflow_status || "new",
          assignee_name: this.currentSubmission.assignee_name || "",
          follow_up_at: this.formatDateTimeLocalInput(this.currentSubmission.follow_up_at),
        };
        this.submissionTagsText = this.formatSubmissionTags(this.currentSubmission.tags);
        this.submissionNoteText = "";
        this.submissionDialogMode = "view";
        this.showSubmissionDialog = true;
      } catch (error) {
        console.error("提交详情加载失败:", error);
        this.pushToast(`提交详情加载失败: ${error.message}`, "error");
      }
    },
    async editSubmission(id) {
      await this.openSubmissionDetail(id);
      if (this.showSubmissionDialog) {
        this.submissionDialogMode = "edit";
      }
    },
    closeSubmissionDialog() {
      this.showSubmissionDialog = false;
      this.submissionDialogMode = "view";
      this.currentSubmission = emptySubmissionRecord();
      this.submissionForm = emptySubmissionForm();
      this.submissionBatchForm = defaultSubmissionBatchForm();
      this.submissionNoteText = "";
      this.submissionTagsText = "";
    },
    async saveSubmission() {
      if (!this.currentSubmission.id) {
        return;
      }

      try {
        const response = await this.request(`/admin/submissions/${this.currentSubmission.id}`, {
          method: "PUT",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify(this.submissionForm),
        });

        this.currentSubmission = {
          ...emptySubmissionRecord(),
          ...(response.data || {}),
        };
        this.submissionForm = {
          model: this.currentSubmission.model,
          name: this.currentSubmission.name,
          employee_id: this.currentSubmission.employee_id,
          phone: this.currentSubmission.phone,
          address: this.currentSubmission.address,
          workflow_status: this.currentSubmission.workflow_status || "new",
          assignee_name: this.currentSubmission.assignee_name || "",
          follow_up_at: this.formatDateTimeLocalInput(this.currentSubmission.follow_up_at),
        };
        this.submissionTagsText = this.formatSubmissionTags(this.currentSubmission.tags);
        this.submissionDialogMode = "view";
        await Promise.all([this.loadSubmissions(), this.loadSubmissionStats()]);
        this.pushToast("提交记录已更新", "success");
      } catch (error) {
        console.error("提交记录更新失败:", error);
        this.pushToast(`提交记录更新失败: ${error.message}`, "error");
      }
    },
    async deleteSubmission(id) {
      if (!window.confirm(`确定删除提交记录 #${id} 吗？`)) {
        return;
      }

      try {
        await this.request(`/admin/submissions/${id}`, { method: "DELETE" });
        this.selectedSubmissionIds = this.selectedSubmissionIds.filter((item) => item !== id);
        if (this.currentSubmission.id === id) {
          this.closeSubmissionDialog();
        }
        if (this.submissionList.length === 1 && this.submissionPagination.current > 1) {
          this.submissionPagination.current -= 1;
        }
        await Promise.all([this.loadSubmissions(), this.loadSubmissionStats()]);
        this.pushToast("提交记录已删除", "success");
      } catch (error) {
        console.error("提交记录删除失败:", error);
        this.pushToast(`提交记录删除失败: ${error.message}`, "error");
      }
    },
    async deleteSelectedSubmissions() {
      if (!this.selectedSubmissionIds.length) {
        return;
      }
      if (!window.confirm(`确定删除已选择的 ${this.selectedSubmissionIds.length} 条提交记录吗？`)) {
        return;
      }

      try {
        const response = await this.request("/admin/submissions/batch-delete", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            ids: this.selectedSubmissionIds,
          }),
        });
        this.selectedSubmissionIds = [];
        if (this.submissionList.length <= (response.deleted || 0) && this.submissionPagination.current > 1) {
          this.submissionPagination.current -= 1;
        }
        await Promise.all([this.loadSubmissions(), this.loadSubmissionStats()]);
        this.pushToast(`已删除 ${response.deleted || 0} 条提交记录`, "success");
      } catch (error) {
        console.error("批量删除失败:", error);
        this.pushToast(`批量删除失败: ${error.message}`, "error");
      }
    },
    async applySubmissionBatchUpdate() {
      if (!this.selectedSubmissionIds.length) {
        this.pushToast("请先选择需要流转的记录", "error");
        return;
      }
      try {
        const response = await this.request("/admin/submissions/batch-update", {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            ids: this.selectedSubmissionIds,
            workflow_status: this.submissionBatchForm.workflow_status,
            assignee_name: this.submissionBatchForm.assignee_name,
            follow_up_at: this.submissionBatchForm.follow_up_at,
          }),
        });
        await Promise.all([this.loadSubmissions(), this.loadSubmissionStats()]);
        this.pushToast(`已更新 ${response.updated || 0} 条记录`, "success");
      } catch (error) {
        console.error("批量流程更新失败:", error);
        this.pushToast(`批量流程更新失败: ${error.message}`, "error");
      }
    },
    async saveSubmissionTags() {
      if (!this.currentSubmission.id) {
        return;
      }
      try {
        const response = await this.request(`/admin/submissions/${this.currentSubmission.id}/tags`, {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            tags: this.parseSubmissionTagsText(this.submissionTagsText),
          }),
        });
        this.currentSubmission = {
          ...emptySubmissionRecord(),
          ...(response.data || {}),
        };
        this.submissionTagsText = this.formatSubmissionTags(this.currentSubmission.tags);
        await Promise.all([this.loadSubmissions(), this.loadSubmissionStats()]);
        this.pushToast("标签已更新", "success");
      } catch (error) {
        console.error("标签更新失败:", error);
        this.pushToast(`标签更新失败: ${error.message}`, "error");
      }
    },
    async addSubmissionNote() {
      if (!this.currentSubmission.id) {
        return;
      }
      if (!String(this.submissionNoteText || "").trim()) {
        this.pushToast("请先填写备注内容", "error");
        return;
      }
      try {
        const response = await this.request(`/admin/submissions/${this.currentSubmission.id}/notes`, {
          method: "POST",
          headers: {
            "Content-Type": "application/json",
          },
          body: JSON.stringify({
            note_text: this.submissionNoteText,
          }),
        });
        this.currentSubmission = {
          ...emptySubmissionRecord(),
          ...(response.data || {}),
        };
        this.submissionNoteText = "";
        await Promise.all([this.loadSubmissions(), this.loadSubmissionStats()]);
        this.pushToast("备注已保存", "success");
      } catch (error) {
        console.error("备注保存失败:", error);
        this.pushToast(`备注保存失败: ${error.message}`, "error");
      }
    },
    async exportSubmissions() {
      const query = this.buildSubmissionQuery({ includePaging: false });
      const url = query ? `/admin/submissions/export?${query}` : "/admin/submissions/export";
      try {
        await this.download(url, "souvenir-submissions.csv");
      } catch (error) {
        console.error("提交记录导出失败:", error);
        this.pushToast(`提交记录导出失败: ${error.message}`, "error");
      }
    },
    sortAccessAnalyticsLinks(field) {
      this.accessAnalyticsSortField = field;
      this.accessAnalyticsLinks.sort((a, b) => {
        if (field === 'last_accessed_at') {
          const dateA = a.last_accessed_at ? new Date(a.last_accessed_at) : new Date(0);
          const dateB = b.last_accessed_at ? new Date(b.last_accessed_at) : new Date(0);
          return dateB - dateA;
        } else {
          return (b[field] || 0) - (a[field] || 0);
        }
      });
    },
    async loadAccessAnalyticsLinks(reset = false) {
      if (reset) {
        this.accessAnalyticsPagination.current = 1;
      }

      this.isLoadingAccessAnalyticsLinks = true;
      try {
        const query = this.buildAccessAnalyticsQuery({ page: this.accessAnalyticsPagination.current });
        const response = await this.request(`/admin/access-analytics/links?${query}`);
        const data = response.data || {};
        this.accessAnalyticsOverview = this.normalizeAccessAnalyticsOverview(data.overview);
        this.accessAnalyticsLinks = (data.list || []).map((item) => ({
          ...item,
          activity: {
            ...emptyActivitySummary(),
            ...(item.activity || {}),
          },
        }));

        const pagination = data.pagination || {};
        this.accessAnalyticsPagination.current = pagination.page || this.accessAnalyticsPagination.current;
        this.accessAnalyticsPagination.pageSize = pagination.page_size || this.accessAnalyticsPagination.pageSize;
        this.accessAnalyticsPagination.total = pagination.total || 0;

        // 应用排序
        this.sortAccessAnalyticsLinks(this.accessAnalyticsSortField);

        if (!this.accessAnalyticsLinks.length) {
          this.resetAccessAnalyticsDetail();
          return;
        }

        const selectedHash = this.selectedAccessAnalyticsHash;
        const matched = selectedHash
          ? this.accessAnalyticsLinks.find((item) => item.hash === selectedHash)
          : null;
        const nextHash = matched ? matched.hash : this.accessAnalyticsLinks[0].hash;
        await this.selectAccessAnalyticsLink(nextHash);

        // 初始化图表
        this.initAnalyticsCharts();
      } catch (error) {
        console.error("访问分析链接列表加载失败:", error);
        this.pushToast(`访问分析链接列表加载失败: ${error.message}`, "error");
      } finally {
        this.isLoadingAccessAnalyticsLinks = false;
      }
    },
    initAnalyticsCharts() {
      // 初始化漏斗图
      const funnelCtx = this.$refs.funnelChart;
      if (funnelCtx) {
        const funnelData = {
          labels: ['访问设备', '开始填写', '提交成功'],
          datasets: [{
            data: [
              this.accessAnalyticsOverview.funnel.page_view_devices || 0,
              this.accessAnalyticsOverview.funnel.form_start_devices || 0,
              this.accessAnalyticsOverview.funnel.submit_success_devices || 0
            ],
            backgroundColor: [
              'rgba(14, 165, 233, 0.7)',
              'rgba(245, 158, 11, 0.7)',
              'rgba(59, 130, 246, 0.7)'
            ],
            borderColor: [
              'rgba(14, 165, 233, 1)',
              'rgba(245, 158, 11, 1)',
              'rgba(59, 130, 246, 1)'
            ],
            borderWidth: 1
          }]
        };

        new Chart(funnelCtx, {
          type: 'bar',
          data: funnelData,
          options: {
            responsive: true,
            maintainAspectRatio: false,
            indexAxis: 'y',
            plugins: {
              legend: {
                display: false
              },
              title: {
                display: false
              }
            },
            scales: {
              x: {
                beginAtZero: true
              }
            }
          }
        });
      }

      // 初始化趋势图
      const trendCtx = this.$refs.trendChart;
      if (trendCtx) {
        const dailyTrend = this.accessAnalyticsOverview.daily_trend || [];
        const labels = dailyTrend.map(item => item.date || '');
        const pageViewData = dailyTrend.map(item => item.page_view_count || 0);
        const formStartData = dailyTrend.map(item => item.form_start_count || 0);
        const submitSuccessData = dailyTrend.map(item => item.submit_success_count || 0);

        const trendData = {
          labels: labels,
          datasets: [
            {
              label: '访问',
              data: pageViewData,
              borderColor: 'rgba(14, 165, 233, 1)',
              backgroundColor: 'rgba(14, 165, 233, 0.1)',
              tension: 0.4
            },
            {
              label: '填写',
              data: formStartData,
              borderColor: 'rgba(245, 158, 11, 1)',
              backgroundColor: 'rgba(245, 158, 11, 0.1)',
              tension: 0.4
            },
            {
              label: '提交',
              data: submitSuccessData,
              borderColor: 'rgba(59, 130, 246, 1)',
              backgroundColor: 'rgba(59, 130, 246, 0.1)',
              tension: 0.4
            }
          ]
        };

        new Chart(trendCtx, {
          type: 'line',
          data: trendData,
          options: {
            responsive: true,
            maintainAspectRatio: false,
            plugins: {
              legend: {
                position: 'top',
              },
              title: {
                display: false
              }
            },
            scales: {
              x: {
                ticks: {
                  maxRotation: 45,
                  minRotation: 45
                }
              },
              y: {
                beginAtZero: true
              }
            }
          }
        });
      }

      // 初始化模板分布图
      const templateCtx = this.$refs.templateChart;
      if (templateCtx) {
        const templateBreakdown = this.accessAnalyticsOverview.template_breakdown || [];
        const labels = templateBreakdown.map(item => item.page_template_label || '');
        const data = templateBreakdown.map(item => item.page_view_devices || 0);

        const templateData = {
          labels: labels,
          datasets: [{
            data: data,
            backgroundColor: [
              'rgba(14, 165, 233, 0.7)',
              'rgba(245, 158, 11, 0.7)',
              'rgba(59, 130, 246, 0.7)',
              'rgba(16, 185, 129, 0.7)',
              'rgba(139, 92, 246, 0.7)'
            ],
            borderColor: [
              'rgba(14, 165, 233, 1)',
              'rgba(245, 158, 11, 1)',
              'rgba(59, 130, 246, 1)',
              'rgba(16, 185, 129, 1)',
              'rgba(139, 92, 246, 1)'
            ],
            borderWidth: 1
          }]
        };

        new Chart(templateCtx, {
          type: 'doughnut',
          data: templateData,
          options: {
            responsive: true,
            maintainAspectRatio: false,
            plugins: {
              legend: {
                position: 'right',
              }
            }
          }
        });
      }
    },
    resetAccessAnalyticsFilters() {
      this.accessAnalyticsFilters = defaultAccessAnalyticsFilters();
      this.loadAccessAnalyticsLinks(true);
    },
    prevAccessAnalyticsPage() {
      if (this.accessAnalyticsPagination.current > 1) {
        this.accessAnalyticsPagination.current -= 1;
        this.loadAccessAnalyticsLinks();
      }
    },
    nextAccessAnalyticsPage() {
      if (
        this.accessAnalyticsPagination.current * this.accessAnalyticsPagination.pageSize
        < this.accessAnalyticsPagination.total
      ) {
        this.accessAnalyticsPagination.current += 1;
        this.loadAccessAnalyticsLinks();
      }
    },
    async selectAccessAnalyticsLink(hash) {
      const normalizedHash = String(hash || "").trim();
      if (!normalizedHash) {
        this.resetAccessAnalyticsDetail();
        return;
      }

      this.selectedAccessAnalyticsHash = normalizedHash;
      await Promise.all([
        this.loadAccessAnalyticsLinkDetail(normalizedHash),
        this.loadAccessAnalyticsIPList(normalizedHash),
        this.loadAccessAnalyticsDeviceList(normalizedHash),
      ]);
    },
    async loadAccessAnalyticsLinkDetail(hash) {
      this.isLoadingAccessAnalyticsDetail = true;
      try {
        const query = this.buildAccessAnalyticsQuery({ includePaging: false });
        const suffix = query ? `?${query}` : "";
        const response = await this.request(`/admin/access-analytics/links/${encodeURIComponent(hash)}${suffix}`);
        const link = (response.data || {}).link || {};
        this.accessAnalyticsCurrentLink = {
          ...emptyAccessAnalyticsLink(),
          ...link,
          activity: {
            ...emptyActivitySummary(),
            ...(link.activity || {}),
          },
          user: {
            ...emptyAccessAnalyticsLink().user,
            ...(link.user || {}),
          },
        };
      } catch (error) {
        console.error("访问分析详情加载失败:", error);
        this.pushToast(`访问分析详情加载失败: ${error.message}`, "error");
        this.accessAnalyticsCurrentLink = emptyAccessAnalyticsLink();
      } finally {
        this.isLoadingAccessAnalyticsDetail = false;
      }
    },
    async loadAccessAnalyticsIPList(hash) {
      this.isLoadingAccessAnalyticsIPList = true;
      try {
        const query = this.buildAccessAnalyticsQuery({ includePaging: false });
        const suffix = query ? `?${query}` : "";
        const response = await this.request(`/admin/access-analytics/links/${encodeURIComponent(hash)}/by-ip${suffix}`);
        this.accessAnalyticsIPList = ((response.data || {}).list || []);
      } catch (error) {
        console.error("IP 访问明细加载失败:", error);
        this.pushToast(`IP 访问明细加载失败: ${error.message}`, "error");
        this.accessAnalyticsIPList = [];
      } finally {
        this.isLoadingAccessAnalyticsIPList = false;
      }
    },
    async loadAccessAnalyticsDeviceList(hash) {
      this.isLoadingAccessAnalyticsDeviceList = true;
      try {
        const query = this.buildAccessAnalyticsQuery({ includePaging: false });
        const suffix = query ? `?${query}` : "";
        const response = await this.request(
          `/admin/access-analytics/links/${encodeURIComponent(hash)}/by-device${suffix}`
        );
        this.accessAnalyticsDeviceList = ((response.data || {}).list || []);
      } catch (error) {
        console.error("设备访问明细加载失败:", error);
        this.pushToast(`设备访问明细加载失败: ${error.message}`, "error");
        this.accessAnalyticsDeviceList = [];
      } finally {
        this.isLoadingAccessAnalyticsDeviceList = false;
      }
    },
    async loadUsers(reset = false) {
      if (reset) {
        this.pagination.current = 1;
      }

      this.isLoadingUsers = true;
      try {
        const query = new URLSearchParams({
          page: String(this.pagination.current),
          pageSize: String(this.pagination.pageSize),
        });
        if (this.searchKeyword) {
          query.set("keyword", this.searchKeyword);
        }
        const response = await this.request(`/admin/users?${query.toString()}`);
        this.userList = response.list || [];
        this.pagination.total = response.total || 0;
        this.rememberUsers(this.userList);
      } catch (error) {
        console.error("用户列表加载失败:", error);
        this.pushToast(`用户列表加载失败: ${error.message}`, "error");
      } finally {
        this.isLoadingUsers = false;
      }
    },
};
