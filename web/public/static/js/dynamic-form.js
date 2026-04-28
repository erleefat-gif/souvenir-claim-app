(function () {
  const coreFieldKeys = new Set(["name", "employee_id", "phone", "address", "id_card", "model"]);

  const fieldTypes = {
    text: true,
    textarea: true,
    mobile: true,
    single_select: true,
    multi_select: true,
    select: true,
    date: true,
    region: true,
    agreement: true,
    static_text: true,
  };

  const conditionOperators = {
    eq: true,
    neq: true,
    in: true,
    not_in: true,
    contains: true,
  };

  function apiUrl(path) {
    return window.appRuntime ? window.appRuntime.apiUrl(path) : path;
  }

  function normalizeText(value) {
    return String(value || "").trim();
  }

  function normalizeFieldType(value) {
    const fieldType = normalizeText(value).toLowerCase();
    return fieldTypes[fieldType] ? fieldType : "text";
  }

  function normalizeOptions(options) {
    if (!Array.isArray(options)) {
      return [];
    }
    return options
      .map((option) => ({
        label: normalizeText(option && option.label),
        value: normalizeText(option && option.value),
      }))
      .filter((option) => option.label || option.value)
      .map((option) => ({
        label: option.label || option.value,
        value: option.value || option.label,
      }));
  }

  function normalizeConditions(conditions) {
    if (!Array.isArray(conditions)) {
      return [];
    }
    return conditions
      .map((condition) => {
        const operator = normalizeText(condition && condition.operator).toLowerCase();
        return {
          field_key: normalizeText(condition && condition.field_key).toLowerCase(),
          operator: conditionOperators[operator] ? operator : "eq",
          value: normalizeText(condition && condition.value),
          values: Array.isArray(condition && condition.values)
            ? condition.values.map((item) => normalizeText(item)).filter(Boolean)
            : [],
        };
      })
      .filter((condition) => condition.field_key);
  }

  function normalizeValidationRules(rules) {
    const source = rules && typeof rules === "object" ? rules : {};
    return {
      min_length: Number.parseInt(source.min_length, 10) || 0,
      max_length: Number.parseInt(source.max_length, 10) || 0,
      pattern: normalizeText(source.pattern),
      min_selections: Number.parseInt(source.min_selections, 10) || 0,
      max_selections: Number.parseInt(source.max_selections, 10) || 0,
    };
  }

  function normalizeField(field, index) {
    const fieldType = normalizeFieldType(field && field.field_type);
    const fieldKey = normalizeText(field && field.field_key).toLowerCase();
    const defaultValue = field && field.default_value;
    return {
      id: field && field.id ? field.id : null,
      field_key: fieldKey,
      field_type: fieldType,
      label: normalizeText(field && field.label) || `字段 ${index + 1}`,
      help_text: normalizeText(field && field.help_text),
      placeholder: normalizeText(field && field.placeholder),
      default_value: Array.isArray(defaultValue) ? defaultValue.slice() : defaultValue,
      required: Boolean(field && field.required),
      options: normalizeOptions(field && field.options),
      validation_rules: normalizeValidationRules(field && field.validation_rules),
      conditions: normalizeConditions(field && field.conditions),
      sort_order: Number.parseInt(field && field.sort_order, 10) || index + 1,
      is_enabled: field && Object.prototype.hasOwnProperty.call(field, "is_enabled") ? Boolean(field.is_enabled) : true,
      is_core: Boolean(field && field.is_core) || coreFieldKeys.has(fieldKey),
    };
  }

  function sortFields(fields) {
    return [...fields].sort((left, right) => {
      if (left.sort_order === right.sort_order) {
        return String(left.field_key || "").localeCompare(String(right.field_key || ""));
      }
      return left.sort_order - right.sort_order;
    });
  }

  async function fetchRuntimeForm(linkHash) {
    const query = new URLSearchParams();
    query.set("link_hash", normalizeText(linkHash));
    const response = await fetch(`${apiUrl("/api/forms/runtime")}?${query.toString()}`, {
      credentials: "same-origin",
    });
    const payload = await response.json().catch(() => ({}));
    if (!response.ok) {
      throw new Error((payload && payload.error) || "表单配置加载失败");
    }
    const data = payload.data || {};
    const form = data.form || {};
    const fields = sortFields((Array.isArray(form.fields) ? form.fields : []).map(normalizeField));
    return {
      ...data,
      form: {
        ...form,
        fields,
      },
    };
  }

  function fieldMap(fields) {
    const result = {};
    (Array.isArray(fields) ? fields : []).forEach((field, index) => {
      const normalized = normalizeField(field, index);
      if (!normalized.field_key) {
        return;
      }
      result[normalized.field_key] = normalized;
    });
    return result;
  }

  function defaultFieldValue(field) {
    const fieldType = normalizeFieldType(field && field.field_type);
    if (fieldType === "multi_select") {
      return Array.isArray(field && field.default_value) ? field.default_value.slice() : [];
    }
    if (fieldType === "agreement") {
      return field && (field.default_value === true || normalizeText(field.default_value).toLowerCase() === "true");
    }
    return normalizeText(field && field.default_value);
  }

  function buildInitialValues(fields, currentValues = {}) {
    const nextValues = { ...currentValues };
    (Array.isArray(fields) ? fields : []).forEach((field) => {
      if (!field || !field.field_key) {
        return;
      }
      if (!Object.prototype.hasOwnProperty.call(nextValues, field.field_key)) {
        nextValues[field.field_key] = defaultFieldValue(field);
      }
    });
    return nextValues;
  }

  function normalizeValue(field, rawValue) {
    const fieldType = normalizeFieldType(field && field.field_type);
    if (fieldType === "multi_select") {
      if (!Array.isArray(rawValue)) {
        const text = normalizeText(rawValue);
        return text ? [text] : [];
      }
      return Array.from(new Set(rawValue.map((item) => normalizeText(item)).filter(Boolean)));
    }
    if (fieldType === "agreement") {
      return Boolean(rawValue);
    }
    return normalizeText(rawValue);
  }

  function compareCondition(currentValue, condition) {
    const operator = normalizeText(condition && condition.operator).toLowerCase();
    const expectedValue = normalizeText(condition && condition.value);
    const expectedValues = Array.isArray(condition && condition.values)
      ? condition.values.map((item) => normalizeText(item)).filter(Boolean)
      : [];

    if (Array.isArray(currentValue)) {
      if (operator === "contains") {
        return currentValue.includes(expectedValue);
      }
      if (operator === "in") {
        return expectedValues.some((item) => currentValue.includes(item));
      }
      if (operator === "not_in") {
        return expectedValues.every((item) => !currentValue.includes(item));
      }
      if (operator === "eq") {
        return currentValue.length === 1 && currentValue[0] === expectedValue;
      }
      if (operator === "neq") {
        return !(currentValue.length === 1 && currentValue[0] === expectedValue);
      }
      return false;
    }

    const currentText = typeof currentValue === "boolean" ? String(currentValue) : normalizeText(currentValue);
    if (operator === "eq") {
      return currentText === expectedValue;
    }
    if (operator === "neq") {
      return currentText !== expectedValue;
    }
    if (operator === "contains") {
      return currentText.includes(expectedValue);
    }
    if (operator === "in") {
      return expectedValues.includes(currentText);
    }
    if (operator === "not_in") {
      return !expectedValues.includes(currentText);
    }
    return false;
  }

  function isFieldVisible(field, values) {
    if (!field || !field.is_enabled) {
      return false;
    }
    const conditions = Array.isArray(field.conditions) ? field.conditions : [];
    if (!conditions.length) {
      return true;
    }
    return conditions.every((condition) => {
      const dependencyKey = normalizeText(condition && condition.field_key).toLowerCase();
      if (!dependencyKey) {
        return true;
      }
      return compareCondition(values ? values[dependencyKey] : undefined, condition);
    });
  }

  function visibleFields(fields, values) {
    return sortFields((Array.isArray(fields) ? fields : []).filter((field) => isFieldVisible(field, values)));
  }

  function isEmptyValue(field, value) {
    const fieldType = normalizeFieldType(field && field.field_type);
    if (fieldType === "multi_select") {
      return !Array.isArray(value) || value.length === 0;
    }
    if (fieldType === "agreement") {
      return !Boolean(value);
    }
    return normalizeText(value) === "";
  }

  function optionAllowed(field, value) {
    const options = Array.isArray(field && field.options) ? field.options : [];
    if (!options.length || value === "") {
      return true;
    }
    return options.some((option) => normalizeText(option.value) === value || normalizeText(option.label) === value);
  }

  function validateField(field, rawValue, values) {
    if (!field) {
      return "";
    }

    const normalizedValue = normalizeValue(field, rawValue);
    if (!isFieldVisible(field, values || {})) {
      return "";
    }
    if (field.field_type === "static_text") {
      return "";
    }
    if (field.required && isEmptyValue(field, normalizedValue)) {
      return `${field.label}不能为空`;
    }

    const rules = normalizeValidationRules(field.validation_rules);
    if (field.field_type === "agreement") {
      if (field.required && !normalizedValue) {
        return `${field.label}需要确认勾选`;
      }
      return "";
    }

    if (field.field_type === "multi_select") {
      if (!normalizedValue.length) {
        return "";
      }
      if (rules.min_selections > 0 && normalizedValue.length < rules.min_selections) {
        return `${field.label}至少选择 ${rules.min_selections} 项`;
      }
      if (rules.max_selections > 0 && normalizedValue.length > rules.max_selections) {
        return `${field.label}最多选择 ${rules.max_selections} 项`;
      }
      const invalidOption = normalizedValue.find((item) => !optionAllowed(field, item));
      if (invalidOption) {
        return `${field.label}选项无效`;
      }
      return "";
    }

    const textValue = normalizeText(normalizedValue);
    if ((field.field_type === "single_select" || field.field_type === "select") && textValue && !optionAllowed(field, textValue)) {
      return `${field.label}选项无效`;
    }

    if (field.field_type === "mobile" && !rules.pattern) {
      rules.pattern = "^1[3-9]\\d{9}$";
    }
    if (rules.min_length > 0 && [...textValue].length < rules.min_length) {
      return `${field.label}至少填写 ${rules.min_length} 个字符`;
    }
    if (rules.max_length > 0 && [...textValue].length > rules.max_length) {
      return `${field.label}不能超过 ${rules.max_length} 个字符`;
    }
    if (rules.pattern && textValue) {
      const matcher = new RegExp(rules.pattern);
      if (!matcher.test(textValue)) {
        return `${field.label}格式无效`;
      }
    }
    return "";
  }

  function buildAnswers(fields, values) {
    const answers = [];
    visibleFields(fields, values).forEach((field) => {
      if (field.field_type === "static_text") {
        return;
      }
      const normalizedValue = normalizeValue(field, values ? values[field.field_key] : undefined);
      if (!field.required && isEmptyValue(field, normalizedValue)) {
        return;
      }
      answers.push({
        field_key: field.field_key,
        value: normalizedValue,
      });
    });
    return answers;
  }

  window.dynamicFormRuntime = {
    coreFieldKeys,
    fetchRuntimeForm,
    fieldMap,
    buildInitialValues,
    normalizeValue,
    normalizeField,
    isFieldVisible,
    visibleFields,
    validateField,
    buildAnswers,
  };
})();
