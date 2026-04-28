(function () {
  const bootstrap = window.__SCA_TEMPLATE_BOOTSTRAP__ || {};
  const templateType = String(bootstrap.templateType || "").trim().toLowerCase() || "manual";
  const isPreviewMode = Boolean(bootstrap.previewMode) || Boolean(bootstrap.runtimeData && bootstrap.runtimeData.status && bootstrap.runtimeData.status.preview_mode);

  const benefitsCatalog = [
    {
      key: "nature",
      label: "自然风光",
      items: [
        { id: "yuntaishan-pass", title: "云台山风景名胜区年卡", description: "适合亲友同游的自然景区体验。" },
        { id: "laojunshan-pass", title: "老君山景区四季卡", description: "适合节假日或周末出行使用。" },
      ],
    },
    {
      key: "history",
      label: "文化历史",
      items: [
        { id: "longmen-grottoes-pass", title: "龙门石窟成人票 2 张卡", description: "适合历史文化体验场景。" },
        { id: "shaolin-songshan-pass", title: "嵩山少林寺景区成人票 2 张卡", description: "适合人文历史与传统文化体验。" },
      ],
    },
    {
      key: "theme",
      label: "主题娱乐",
      items: [
        { id: "wansuishan-pass", title: "万岁山武侠城成人票 2 张卡", description: "适合结伴游玩的主题娱乐福利。" },
        { id: "huayi-movie-town-night", title: "华谊兄弟电影小镇成人票 2 张卡", description: "适合夜游与主题街区漫游。" },
      ],
    },
  ];

  const weakCheckList = [
    "我已完成个人账号口令自查，确认未继续使用明显弱口令。",
    "我已知悉密码不得外泄，不得通过聊天工具、邮件、便签等方式传播。",
    "如发现账号异常或疑似钓鱼通知，我会及时上报相关负责人。",
  ];

  function apiUrl(path) {
    return window.appRuntime ? window.appRuntime.apiUrl(path) : path;
  }

  function querySlot(name) {
    return document.querySelector(`[data-sca-slot="${name}"]`);
  }

  function textNodes(name) {
    return Array.from(document.querySelectorAll(`[data-sca-text="${name}"]`));
  }

  function clearNode(node) {
    if (!node) {
      return;
    }
    while (node.firstChild) {
      node.removeChild(node.firstChild);
    }
  }

  function createNode(tag, className, text) {
    const node = document.createElement(tag);
    if (className) {
      node.className = className;
    }
    if (text !== undefined && text !== null) {
      node.textContent = String(text);
    }
    return node;
  }

  function formatDate(value) {
    const text = String(value || "").trim();
    return text || "";
  }

  function templateTitle(runtime) {
    return runtime.activity && runtime.activity.title
      ? String(runtime.activity.title)
      : (runtime.template && runtime.template.template_name) || "安全演练页面";
  }

  function templateSubtitle(runtime) {
    const description = runtime.activity && runtime.activity.description
      ? String(runtime.activity.description).trim()
      : "";
    if (description) {
      return description;
    }
    if (templateType === "lottery") {
      return "请先完成抽奖，再填写领奖信息。";
    }
    if (templateType === "benefits") {
      return "请先选择福利项目，再填写确认信息。";
    }
    if (templateType === "weak-password-check") {
      return "请完成安全确认后提交当前演练结果。";
    }
    return "请按页面提示完成当前安全演练表单。";
  }

  function footerNote(runtime) {
    const expiry = runtime.link && runtime.link.expires;
    if (expiry) {
      return `链接有效期至 ${formatDate(expiry)}。`;
    }
    return "页面交互与数据提交由系统统一运行时接管。";
  }

  function fillTextBindings(runtime) {
    const textMap = {
      "page-title": templateTitle(runtime),
      "page-subtitle": templateSubtitle(runtime),
      "activity-description": templateSubtitle(runtime),
      "footer-note": footerNote(runtime),
    };
    Object.entries(textMap).forEach(([key, value]) => {
      textNodes(key).forEach((node) => {
        node.textContent = value;
      });
    });
  }

  function renderBanner(root, text, type) {
    if (!root) {
      return;
    }
    clearNode(root);
    if (!text) {
      return;
    }
    const palette = type === "error"
      ? ["#fef2f2", "#fecaca", "#991b1b"]
      : type === "success"
        ? ["#ecfdf5", "#a7f3d0", "#065f46"]
        : ["#eff6ff", "#bfdbfe", "#1d4ed8"];
    const box = createNode("div", "");
    box.style.border = `1px solid ${palette[1]}`;
    box.style.background = palette[0];
    box.style.color = palette[2];
    box.style.borderRadius = "14px";
    box.style.padding = "12px 14px";
    box.style.marginBottom = "16px";
    box.style.fontSize = "14px";
    box.style.lineHeight = "1.65";
    box.textContent = text;
    root.appendChild(box);
  }

  function normalizeFieldValue(field, value) {
    if (!window.dynamicFormRuntime) {
      return value;
    }
    const fieldType = String(field && field.field_type || "").trim().toLowerCase();
    if (fieldType === "multi_select") {
      return Array.isArray(value) ? value.slice() : [];
    }
    if (fieldType === "agreement") {
      return Boolean(value);
    }
    return value == null ? "" : String(value);
  }

  function buildInitialValues(runtime) {
    const fields = Array.isArray(runtime.form && runtime.form.fields) ? runtime.form.fields : [];
    if (window.dynamicFormRuntime) {
      return window.dynamicFormRuntime.buildInitialValues(fields, {});
    }
    const result = {};
    fields.forEach((field) => {
      result[field.field_key] = normalizeFieldValue(field, field.default_value);
    });
    return result;
  }

  function currentFormValues(state) {
    const values = Object.assign({}, state.values);
    if (templateType === "lottery" && state.selectedPrize) {
      values.model = state.selectedPrize.title;
    }
    if (templateType === "benefits" && state.selectedBenefit) {
      values.model = state.selectedBenefit.title;
    }
    if (templateType === "weak-password-check" && !values.model) {
      values.model = "弱口令自查确认";
    }
    return values;
  }

  function visibleFields(runtime, state) {
    const fields = Array.isArray(runtime.form && runtime.form.fields) ? runtime.form.fields : [];
    const values = currentFormValues(state);
    if (window.dynamicFormRuntime && typeof window.dynamicFormRuntime.visibleFields === "function") {
      return window.dynamicFormRuntime.visibleFields(fields, values);
    }
    return fields;
  }

  function fieldError(runtime, state, field) {
    if (!window.dynamicFormRuntime || typeof window.dynamicFormRuntime.validateField !== "function") {
      return "";
    }
    return window.dynamicFormRuntime.validateField(field, state.values[field.field_key], currentFormValues(state));
  }

  function buildAnswers(runtime, state) {
    if (!window.dynamicFormRuntime || typeof window.dynamicFormRuntime.buildAnswers !== "function") {
      return [];
    }
    return window.dynamicFormRuntime.buildAnswers(runtime.form && runtime.form.fields, currentFormValues(state));
  }

  function createFieldRenderer(runtime, state, rerender) {
    function updateField(field, nextValue) {
      state.values[field.field_key] = nextValue;
      if (window.clientAnalytics && typeof window.clientAnalytics.reportFormStartEvent === "function") {
        window.clientAnalytics.reportFormStartEvent();
      }
      rerender();
    }

    function createField(field) {
      const wrapper = createNode("div", "");
      wrapper.style.display = "grid";
      wrapper.style.gap = "8px";

      if (field.field_type === "static_text") {
        const panel = createNode("div", "", field.label || "");
        panel.style.padding = "12px 14px";
        panel.style.borderRadius = "14px";
        panel.style.background = "#f8fafc";
        panel.style.border = "1px solid #e5e7eb";
        panel.style.fontSize = "14px";
        panel.style.lineHeight = "1.7";
        wrapper.appendChild(panel);
        if (field.help_text) {
          const help = createNode("div", "", field.help_text);
          help.style.fontSize = "12px";
          help.style.color = "#6b7280";
          wrapper.appendChild(help);
        }
        return wrapper;
      }

      const label = createNode("label", "", field.label || field.field_key || "字段");
      label.style.fontSize = "14px";
      label.style.fontWeight = "600";
      label.style.color = "#1f2937";
      if (field.required) {
        label.appendChild(createNode("span", "", " *"));
        label.lastChild.style.color = "#dc2626";
      }
      wrapper.appendChild(label);

      const value = state.values[field.field_key];
      let control = null;

      if (field.field_type === "textarea") {
        control = document.createElement("textarea");
        control.value = value || "";
        control.rows = 4;
        control.addEventListener("input", function () {
          updateField(field, control.value);
        });
      } else if (field.field_type === "select") {
        control = document.createElement("select");
        const placeholderOption = document.createElement("option");
        placeholderOption.value = "";
        placeholderOption.textContent = field.placeholder || "请选择";
        control.appendChild(placeholderOption);
        (field.options || []).forEach((option) => {
          const node = document.createElement("option");
          node.value = option.value;
          node.textContent = option.label;
          if (option.value === value) {
            node.selected = true;
          }
          control.appendChild(node);
        });
        control.addEventListener("change", function () {
          updateField(field, control.value);
        });
      } else if (field.field_type === "single_select") {
        control = createNode("div", "");
        control.style.display = "grid";
        control.style.gap = "8px";
        (field.options || []).forEach((option) => {
          const optionLabel = createNode("label", "");
          optionLabel.style.display = "flex";
          optionLabel.style.alignItems = "center";
          optionLabel.style.gap = "8px";
          optionLabel.style.fontSize = "14px";
          const input = document.createElement("input");
          input.type = "radio";
          input.name = field.field_key;
          input.value = option.value;
          input.checked = value === option.value;
          input.addEventListener("change", function () {
            if (input.checked) {
              updateField(field, option.value);
            }
          });
          optionLabel.appendChild(input);
          optionLabel.appendChild(createNode("span", "", option.label));
          control.appendChild(optionLabel);
        });
      } else if (field.field_type === "multi_select") {
        control = createNode("div", "");
        control.style.display = "grid";
        control.style.gap = "8px";
        const currentValues = Array.isArray(value) ? value : [];
        (field.options || []).forEach((option) => {
          const optionLabel = createNode("label", "");
          optionLabel.style.display = "flex";
          optionLabel.style.alignItems = "center";
          optionLabel.style.gap = "8px";
          optionLabel.style.fontSize = "14px";
          const input = document.createElement("input");
          input.type = "checkbox";
          input.value = option.value;
          input.checked = currentValues.includes(option.value);
          input.addEventListener("change", function () {
            const next = Array.isArray(state.values[field.field_key]) ? state.values[field.field_key].slice() : [];
            if (input.checked) {
              if (!next.includes(option.value)) {
                next.push(option.value);
              }
            } else {
              const index = next.indexOf(option.value);
              if (index >= 0) {
                next.splice(index, 1);
              }
            }
            updateField(field, next);
          });
          optionLabel.appendChild(input);
          optionLabel.appendChild(createNode("span", "", option.label));
          control.appendChild(optionLabel);
        });
      } else if (field.field_type === "agreement") {
        control = createNode("label", "");
        control.style.display = "flex";
        control.style.alignItems = "flex-start";
        control.style.gap = "8px";
        const input = document.createElement("input");
        input.type = "checkbox";
        input.checked = Boolean(value);
        input.style.marginTop = "2px";
        input.addEventListener("change", function () {
          updateField(field, input.checked);
        });
        control.appendChild(input);
        control.appendChild(createNode("span", "", field.placeholder || field.help_text || field.label));
      } else {
        control = document.createElement("input");
        control.type = field.field_type === "date" ? "date" : (field.field_type === "mobile" ? "tel" : "text");
        control.value = value || "";
        control.placeholder = field.placeholder || "";
        control.addEventListener("input", function () {
          updateField(field, control.value);
        });
      }

      if (control.tagName === "INPUT" || control.tagName === "TEXTAREA" || control.tagName === "SELECT") {
        control.style.width = "100%";
        control.style.padding = "12px 14px";
        control.style.border = "1px solid #d1d5db";
        control.style.borderRadius = "12px";
        control.style.font = "inherit";
      }
      wrapper.appendChild(control);

      if (field.help_text && field.field_type !== "agreement") {
        const help = createNode("div", "", field.help_text);
        help.style.fontSize = "12px";
        help.style.color = "#6b7280";
        wrapper.appendChild(help);
      }

      const message = fieldError(runtime, state, field);
      if (message) {
        const error = createNode("div", "", message);
        error.style.fontSize = "12px";
        error.style.color = "#dc2626";
        wrapper.appendChild(error);
      }

      return wrapper;
    }

    return createField;
  }

  function createPrimaryButton(label) {
    const button = createNode("button", "", label);
    button.type = "button";
    button.style.border = "none";
    button.style.borderRadius = "999px";
    button.style.padding = "12px 20px";
    button.style.font = "inherit";
    button.style.fontWeight = "700";
    button.style.cursor = "pointer";
    button.style.background = "linear-gradient(135deg, #2563eb, #1d4ed8)";
    button.style.color = "#ffffff";
    return button;
  }

  function createSecondaryButton(label) {
    const button = createNode("button", "", label);
    button.type = "button";
    button.style.border = "1px solid #cbd5e1";
    button.style.borderRadius = "999px";
    button.style.padding = "11px 18px";
    button.style.font = "inherit";
    button.style.cursor = "pointer";
    button.style.background = "#ffffff";
    button.style.color = "#334155";
    return button;
  }

  async function fetchRuntimeData() {
    if (bootstrap.runtimeData) {
      return bootstrap.runtimeData;
    }
    const runtimeUrl = String(bootstrap.runtimeUrl || "").trim();
    if (!runtimeUrl) {
      throw new Error("模板运行时地址缺失");
    }
    const response = await fetch(apiUrl(runtimeUrl), { credentials: "same-origin" });
    const payload = await response.json().catch(function () { return {}; });
    if (!response.ok) {
      throw new Error((payload && payload.error) || "模板运行时加载失败");
    }
    return payload.data || {};
  }

  async function refreshToken(state) {
    if (isPreviewMode) {
      state.token = "preview-token";
      return;
    }
    const response = await fetch(apiUrl("/api/token"), { credentials: "same-origin" });
    const payload = await response.json().catch(function () { return {}; });
    if (!response.ok) {
      throw new Error((payload && payload.error) || "提交凭证获取失败");
    }
    state.token = payload.token || "";
  }

  async function submitPayload(runtime, state) {
    if (isPreviewMode) {
      state.banner("预览模式下不会真实提交，模板结构已通过运行时挂载。", "success");
      return;
    }
    if (!window.secureSubmit || typeof window.secureSubmit.encryptRequestBody !== "function") {
      throw new Error("系统提交流程未就绪");
    }
    if (!state.token) {
      await refreshToken(state);
    }
    const values = currentFormValues(state);
    const requestBody = {
      token: state.token,
      link_hash: state.linkHash,
      client_context: window.clientAnalytics ? window.clientAnalytics.getClientContext() : {},
      answers: buildAnswers(runtime, state),
      formData: {
        model: values.model || "",
        name: values.name || "",
        employee_id: values.employee_id || values.id_card || "",
        phone: values.phone || "",
        address: values.address || "",
        id_card: values.id_card || "",
        draw_token: state.drawToken || "",
        prize_id: state.selectedPrize ? state.selectedPrize.id : (state.selectedBenefit ? state.selectedBenefit.id : ""),
        prize_name: state.selectedPrize ? state.selectedPrize.title : (state.selectedBenefit ? state.selectedBenefit.title : ""),
      },
    };
    const encryptedBody = await window.secureSubmit.encryptRequestBody(requestBody);
    const response = await fetch(apiUrl("/api/submit"), {
      method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(encryptedBody),
    });
    const payload = await response.json().catch(function () { return {}; });
    if (!response.ok) {
      throw new Error((payload && payload.error) || "提交失败");
    }
    state.token = (payload && payload.token) || "";
    const remaining = payload && payload.link ? Number(payload.link.remaining_submissions || 0) : null;
    state.banner(
      typeof remaining === "number" && remaining > 0
        ? `提交成功，当前链接还可继续提交 ${remaining} 次。`
        : "提交成功，当前演练结果已记录。",
      "success",
    );
  }

  function validateBeforeSubmit(runtime, state) {
    const fields = visibleFields(runtime, state).filter(function (field) {
      return field.field_type !== "static_text";
    });
    for (let index = 0; index < fields.length; index += 1) {
      const field = fields[index];
      const message = fieldError(runtime, state, field);
      if (message) {
        state.banner(message, "error");
        return false;
      }
    }
    if (templateType === "lottery" && !state.drawToken) {
      state.banner("请先完成抽奖后再提交。", "error");
      return false;
    }
    if (templateType === "benefits" && !state.selectedBenefit) {
      state.banner("请先选择福利项目后再提交。", "error");
      return false;
    }
    if (templateType === "weak-password-check") {
      const allChecked = state.weakChecks.every(function (checked) { return checked; });
      if (!allChecked) {
        state.banner("请完成全部安全确认项后再提交。", "error");
        return false;
      }
    }
    return true;
  }

  function renderFormBlock(runtime, state, container, titleText, noteText) {
    const card = createNode("section", "");
    card.style.display = "grid";
    card.style.gap = "16px";
    card.style.padding = "22px";
    card.style.borderRadius = "18px";
    card.style.border = "1px solid rgba(148,163,184,0.18)";
    card.style.background = "#ffffff";
    card.style.boxShadow = "0 14px 36px rgba(15,23,42,0.06)";

    if (titleText) {
      const heading = createNode("h2", "", titleText);
      heading.style.margin = "0";
      heading.style.fontSize = "1.15rem";
      heading.style.color = "#111827";
      card.appendChild(heading);
    }
    if (noteText) {
      const note = createNode("p", "", noteText);
      note.style.margin = "0";
      note.style.fontSize = "14px";
      note.style.color = "#6b7280";
      note.style.lineHeight = "1.7";
      card.appendChild(note);
    }

    const grid = createNode("div", "");
    grid.style.display = "grid";
    grid.style.gap = "14px";
    grid.style.gridTemplateColumns = "repeat(auto-fit, minmax(220px, 1fr))";

    const rerender = function () {
      renderAll(runtime, state);
    };
    const renderField = createFieldRenderer(runtime, state, rerender);
    visibleFields(runtime, state).forEach(function (field) {
      if ((templateType === "lottery" || templateType === "benefits") && field.field_key === "model") {
        return;
      }
      grid.appendChild(renderField(field));
    });
    card.appendChild(grid);

    const actions = createNode("div", "");
    actions.style.display = "flex";
    actions.style.gap = "12px";
    actions.style.flexWrap = "wrap";

    const submitButton = createPrimaryButton("提交");
    submitButton.disabled = state.isSubmitting;
    submitButton.addEventListener("click", async function () {
      if (state.isSubmitting) {
        return;
      }
      if (!validateBeforeSubmit(runtime, state)) {
        renderAll(runtime, state);
        return;
      }
      state.isSubmitting = true;
      renderAll(runtime, state);
      try {
        await submitPayload(runtime, state);
      } catch (error) {
        state.banner(error.message || "提交失败", "error");
      } finally {
        state.isSubmitting = false;
        renderAll(runtime, state);
      }
    });

    const resetButton = createSecondaryButton("重置");
    resetButton.addEventListener("click", function () {
      state.values = buildInitialValues(runtime);
      state.selectedPrize = null;
      state.selectedBenefit = null;
      state.drawToken = "";
      state.weakChecks = [false, false, false];
      state.banner("", "info");
      renderAll(runtime, state);
    });

    actions.appendChild(submitButton);
    actions.appendChild(resetButton);
    card.appendChild(actions);
    container.appendChild(card);
  }

  function renderLotteryBlock(runtime, state, container) {
    const card = createNode("section", "");
    card.style.display = "grid";
    card.style.gap = "14px";
    card.style.padding = "22px";
    card.style.borderRadius = "18px";
    card.style.border = "1px solid rgba(245, 158, 11, 0.22)";
    card.style.background = "linear-gradient(180deg, #fff7ed, #ffffff)";

    const title = createNode("h2", "", "抽奖环节");
    title.style.margin = "0";
    card.appendChild(title);
    card.appendChild(createNode("p", "", "请先完成抽奖，再继续填写领奖信息。"));

    const drawButton = createPrimaryButton(state.selectedPrize ? "重新查看抽奖结果" : "立即抽奖");
    drawButton.disabled = state.isDrawing || Boolean(state.drawToken);
    drawButton.addEventListener("click", async function () {
      if (state.isDrawing || state.drawToken) {
        return;
      }
      if (isPreviewMode) {
        state.selectedPrize = { id: "preview-prize", title: "预览奖项" };
        state.drawToken = "preview-draw-token";
        renderAll(runtime, state);
        state.banner("预览模式下已模拟抽奖完成。", "success");
        return;
      }
      state.isDrawing = true;
      renderAll(runtime, state);
      try {
        const response = await fetch(apiUrl("/api/lottery/draw"), {
          method: "POST",
          credentials: "same-origin",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ link_hash: state.linkHash }),
        });
        const payload = await response.json().catch(function () { return {}; });
        if (!response.ok) {
          throw new Error((payload && payload.error) || "抽奖失败");
        }
        const prize = payload && payload.data && payload.data.prize;
        if (!prize || !prize.draw_token || !prize.prize) {
          throw new Error("抽奖结果无效");
        }
        state.selectedPrize = { id: prize.prize.id || prize.prize.prize_key || "", title: prize.prize.title || "抽中奖项" };
        state.drawToken = prize.draw_token;
        state.banner(`抽奖完成：${state.selectedPrize.title}`, "success");
      } catch (error) {
        state.banner(error.message || "抽奖失败", "error");
      } finally {
        state.isDrawing = false;
        renderAll(runtime, state);
      }
    });
    card.appendChild(drawButton);

    if (state.selectedPrize) {
      const result = createNode("div", "", `当前奖项：${state.selectedPrize.title}`);
      result.style.padding = "12px 14px";
      result.style.borderRadius = "14px";
      result.style.background = "#fff";
      result.style.border = "1px solid #fed7aa";
      card.appendChild(result);
    }

    container.appendChild(card);
  }

  function renderBenefitsBlock(runtime, state, container) {
    const card = createNode("section", "");
    card.style.display = "grid";
    card.style.gap = "14px";
    card.style.padding = "22px";
    card.style.borderRadius = "18px";
    card.style.border = "1px solid rgba(37, 99, 235, 0.16)";
    card.style.background = "#ffffff";

    card.appendChild(createNode("h2", "", "福利选择"));
    card.appendChild(createNode("p", "", "请选择本次演练中对应的福利项目。"));

    benefitsCatalog.forEach(function (group) {
      const groupWrap = createNode("div", "");
      groupWrap.style.display = "grid";
      groupWrap.style.gap = "10px";
      const groupTitle = createNode("strong", "", group.label);
      groupTitle.style.fontSize = "14px";
      groupWrap.appendChild(groupTitle);
      const grid = createNode("div", "");
      grid.style.display = "grid";
      grid.style.gridTemplateColumns = "repeat(auto-fit, minmax(220px, 1fr))";
      grid.style.gap = "12px";
      group.items.forEach(function (item) {
        const cardNode = createNode("button", "");
        cardNode.type = "button";
        cardNode.style.textAlign = "left";
        cardNode.style.borderRadius = "14px";
        cardNode.style.border = state.selectedBenefit && state.selectedBenefit.id === item.id
          ? "1px solid #2563eb"
          : "1px solid #dbe4f0";
        cardNode.style.background = state.selectedBenefit && state.selectedBenefit.id === item.id ? "#eff6ff" : "#f8fafc";
        cardNode.style.padding = "14px";
        cardNode.style.cursor = "pointer";
        cardNode.appendChild(createNode("div", "", item.title));
        cardNode.firstChild.style.fontWeight = "700";
        const desc = createNode("div", "", item.description);
        desc.style.marginTop = "6px";
        desc.style.fontSize = "13px";
        desc.style.color = "#64748b";
        cardNode.appendChild(desc);
        cardNode.addEventListener("click", function () {
          state.selectedBenefit = item;
          if (window.clientAnalytics && typeof window.clientAnalytics.reportFormStartEvent === "function") {
            window.clientAnalytics.reportFormStartEvent();
          }
          renderAll(runtime, state);
        });
        grid.appendChild(cardNode);
      });
      groupWrap.appendChild(grid);
      card.appendChild(groupWrap);
    });

    container.appendChild(card);
  }

  function renderWeakCheckBlock(runtime, state, container) {
    const card = createNode("section", "");
    card.style.display = "grid";
    card.style.gap = "14px";
    card.style.padding = "22px";
    card.style.borderRadius = "18px";
    card.style.border = "1px solid rgba(245, 158, 11, 0.18)";
    card.style.background = "#ffffff";
    card.appendChild(createNode("h2", "", "安全确认"));
    card.appendChild(createNode("p", "", "请确认以下安全事项，并提交当前演练反馈。"));
    weakCheckList.forEach(function (item, index) {
      const label = createNode("label", "");
      label.style.display = "flex";
      label.style.alignItems = "flex-start";
      label.style.gap = "10px";
      label.style.padding = "12px 14px";
      label.style.border = "1px solid #e5e7eb";
      label.style.borderRadius = "14px";
      label.style.background = "#f8fafc";
      const input = document.createElement("input");
      input.type = "checkbox";
      input.checked = Boolean(state.weakChecks[index]);
      input.style.marginTop = "3px";
      input.addEventListener("change", function () {
        state.weakChecks[index] = input.checked;
        if (window.clientAnalytics && typeof window.clientAnalytics.reportFormStartEvent === "function") {
          window.clientAnalytics.reportFormStartEvent();
        }
        renderAll(runtime, state);
      });
      label.appendChild(input);
      label.appendChild(createNode("span", "", item));
      card.appendChild(label);
    });
    container.appendChild(card);
  }

  function renderAll(runtime, state) {
    const interactiveRoot = querySlot("interactive-root");
    const statusRoot = querySlot("status-root");
    if (!interactiveRoot) {
      return;
    }
    clearNode(interactiveRoot);
    state.banner = function (text, type) {
      state.bannerText = text;
      state.bannerType = type;
      renderBanner(statusRoot, text, type);
    };
    renderBanner(statusRoot, state.bannerText, state.bannerType);

    const layout = createNode("div", "");
    layout.style.display = "grid";
    layout.style.gap = "18px";
    interactiveRoot.appendChild(layout);

    if (templateType === "lottery") {
      renderLotteryBlock(runtime, state, layout);
      renderFormBlock(runtime, state, layout, "领奖信息", "完成抽奖后填写领奖信息并提交。");
      return;
    }
    if (templateType === "benefits") {
      renderBenefitsBlock(runtime, state, layout);
      renderFormBlock(runtime, state, layout, "确认信息", "选择福利项目后，填写确认信息并提交。");
      return;
    }
    if (templateType === "weak-password-check") {
      renderWeakCheckBlock(runtime, state, layout);
      renderFormBlock(runtime, state, layout, "本人确认", "完成安全确认项后填写个人信息并提交。");
      return;
    }
    renderFormBlock(runtime, state, layout, "信息填写", "请按活动配置填写所需信息。");
  }

  async function boot() {
    const runtime = await fetchRuntimeData();
    fillTextBindings(runtime);

    const state = {
      linkHash: String((runtime.link && runtime.link.hash) || bootstrap.linkHash || "").trim(),
      token: "",
      values: buildInitialValues(runtime),
      selectedPrize: null,
      selectedBenefit: null,
      drawToken: "",
      weakChecks: [false, false, false],
      isSubmitting: false,
      isDrawing: false,
      bannerText: "",
      bannerType: "info",
      banner: function () {},
    };

    if (runtime.lottery && runtime.lottery.pending_draw) {
      const draw = runtime.lottery.pending_draw;
      state.selectedPrize = { id: (draw.prize && (draw.prize.id || draw.prize.prize_key)) || "", title: draw.prize && draw.prize.title || "已抽中奖项" };
      state.drawToken = draw.draw_token || "";
    }

    try {
      await refreshToken(state);
    } catch (error) {
      state.bannerText = error.message || "提交凭证获取失败";
      state.bannerType = "error";
    }

    renderAll(runtime, state);
  }

  document.addEventListener("DOMContentLoaded", function () {
    boot().catch(function (error) {
      renderBanner(querySlot("status-root"), error.message || "模板运行时加载失败", "error");
    });
  });
})();
