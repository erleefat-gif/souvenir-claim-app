// Shared constants, presets, empty-state factories and pure helpers for the admin console.
window.defaultSubmissionFilters = () => ({
  keyword: "",
  model: "",
  activity_id: "",
  workflow_status: "",
  assignee_name: "",
  tag: "",
  dateFrom: "",
  dateTo: "",
});

window.defaultAccessAnalyticsFilters = () => ({
  linkHash: "",
  pageTemplate: "",
  activity_id: "",
  delivery_scope: "",
  dateFrom: "",
  dateTo: "",
});

window.defaultSubmissionStats = () => ({
  total: 0,
  today: 0,
  last_7_days: 0,
  unique_employee_ids: 0,
  legacy_encrypted: 0,
  latest_submission_at: "",
  new_count: 0,
  processing_count: 0,
  completed_count: 0,
  rejected_count: 0,
  archived_count: 0,
  avg_process_hours: 0,
  model_breakdown: [],
});

window.submissionPageSizeOptions = [10, 20, 50, 100];
window.sidebarStorageKey = "souvenir_admin_sidebar_collapsed";
window.defaultEmailProviderKey = "custom";
window.emailProviderPresetMap = Object.freeze({
  custom: {
    key: "custom",
    label: "自定义 SMTP",
    host: "",
    port: 0,
    security_mode: "",
    auth_label: "通用 SMTP 配置",
    auth_hint: "按服务商文档填写 SMTP 用户名与授权码 / 安全码 / 独立密码。",
    setup_path: "请在对应邮箱后台开启 SMTP / IMAP / POP3 与第三方客户端登录。",
    help_links: [],
  },
  gmail: {
    key: "gmail",
    label: "Gmail / Google Workspace",
    host: "smtp.gmail.com",
    port: 587,
    security_mode: "starttls",
    auth_label: "Google App Password",
    auth_hint: "必须先开启 Google 2-Step Verification，再创建 App Password；不能使用邮箱登录密码。",
    setup_path: "Google Account -> Security -> 2-Step Verification -> App passwords",
    help_links: [
      { label: "Google App Password 官方帮助", url: "https://support.google.com/mail/answer/185833?hl=en" },
    ],
  },
  outlook: {
    key: "outlook",
    label: "Outlook / Hotmail / Live",
    host: "smtp-mail.outlook.com",
    port: 587,
    security_mode: "starttls",
    auth_label: "Microsoft App Password",
    auth_hint: "个人账号优先使用 App Password；工作/学校账号可能由管理员禁用应用密码。",
    setup_path: "Microsoft Account 或 Entra / Microsoft 365 安全设置中创建 App Password",
    help_links: [
      { label: "Microsoft 个人账号 App Password", url: "https://support.microsoft.com/en-us/account-billing/how-to-get-and-use-app-passwords-5896ed9b-4263-e681-128a-a6f2979a7944" },
      { label: "Microsoft 工作/学校账号 App Password", url: "https://support.microsoft.com/en-us/account-billing/create-app-passwords-for-your-work-or-school-account-d8bc744a-ce3f-4d4d-89c9-eb38ab9d4137" },
    ],
  },
  qq: {
    key: "qq",
    label: "QQ 邮箱",
    host: "smtp.qq.com",
    port: 465,
    security_mode: "ssl",
    auth_label: "QQ 邮箱授权码",
    auth_hint: "必须使用 QQ 邮箱授权码，不能直接填写 QQ 登录密码。",
    setup_path: "QQ 邮箱 -> 设置 -> 账户 -> POP3/IMAP/SMTP/Exchange/CardDAV/CalDAV 服务 -> 开启 SMTP -> 获取授权码",
    help_links: [],
  },
  foxmail: {
    key: "foxmail",
    label: "Foxmail / 腾讯个人邮箱",
    host: "smtp.qq.com",
    port: 465,
    security_mode: "ssl",
    auth_label: "Foxmail 独立密码或 QQ 授权码",
    auth_hint: "优先填写第三方客户端独立密码；若账号归属腾讯个人邮箱，也可使用授权码。",
    setup_path: "Foxmail / 腾讯邮箱安全设置中开启客户端独立密码或 SMTP 授权",
    help_links: [],
  },
  "163": {
    key: "163",
    label: "163 邮箱",
    host: "smtp.163.com",
    port: 465,
    security_mode: "ssl",
    auth_label: "163 客户端授权码",
    auth_hint: "需要在网易邮箱安全设置中开启客户端授权，并使用授权码而非网页登录密码。",
    setup_path: "网易邮箱 -> 设置 -> POP3/SMTP/IMAP -> 开启 SMTP -> 获取客户端授权码",
    help_links: [],
  },
  "126": {
    key: "126",
    label: "126 邮箱",
    host: "smtp.126.com",
    port: 465,
    security_mode: "ssl",
    auth_label: "126 客户端授权码",
    auth_hint: "使用客户端授权码，不要填写网易邮箱网页登录密码。",
    setup_path: "126 邮箱 -> 设置 -> POP3/SMTP/IMAP -> 开启 SMTP -> 获取客户端授权码",
    help_links: [
      { label: "126 邮箱授权码官方帮助", url: "https://help.mail.126.com/faqDetail.do?code=d7a5dc8471cd0c0e8b4b8f4f8e49998b374173cfe9171305fa1ce630d7f67ac286624f309a1a7089" },
    ],
  },
  tencent_exmail: {
    key: "tencent_exmail",
    label: "腾讯企业邮",
    host: "smtp.exmail.qq.com",
    port: 465,
    security_mode: "ssl",
    auth_label: "企业邮客户端专用密码",
    auth_hint: "需要管理员开启 SMTP / 第三方客户端登录后，再使用客户端专用密码或授权码。",
    setup_path: "腾讯企业邮管理后台 -> 邮箱安全 / 客户端设置 -> 开启 SMTP -> 生成客户端专用密码",
    help_links: [],
  },
  aliyun_exmail: {
    key: "aliyun_exmail",
    label: "阿里企业邮",
    host: "smtp.qiye.aliyun.com",
    port: 465,
    security_mode: "ssl",
    auth_label: "第三方客户端安全密码",
    auth_hint: "优先使用第三方客户端安全密码或独立密码，管理员可能默认关闭第三方客户端登录。",
    setup_path: "阿里企业邮管理后台 -> 安全设置 / 客户端设置 -> 开启 SMTP -> 生成安全密码",
    help_links: [
      { label: "阿里企业邮 SMTP 与安全密码文档", url: "https://www.alibabacloud.com/help/zh/doc-detail/36576.html" },
    ],
  },
});
window.emailProviderOptions = Object.freeze([
  { value: "custom", label: "自定义 SMTP" },
  { value: "gmail", label: "Gmail / Google Workspace" },
  { value: "outlook", label: "Outlook / Hotmail / Live" },
  { value: "qq", label: "QQ 邮箱" },
  { value: "foxmail", label: "Foxmail / 腾讯个人邮箱" },
  { value: "163", label: "163 邮箱" },
  { value: "126", label: "126 邮箱" },
  { value: "tencent_exmail", label: "腾讯企业邮" },
  { value: "aliyun_exmail", label: "阿里企业邮" },
]);

window.pageTemplateLabel = (value) => {
  const normalized = String(value || "").trim().toLowerCase();
  if (normalized === "lottery") {
    return "抽奖页";
  }
  if (normalized === "benefits") {
    return "福利选择页";
  }
  if (normalized === "weak-password-check") {
    return "弱口令自查页";
  }
  return "手动选择页";
};

window.emptySubmissionRecord = () => ({
  id: "",
  model: "",
  name: "",
  employee_id: "",
  phone: "",
  address: "",
  ip_address: "",
  client_device_id: "",
  client_device_type: "",
  client_browser: "",
  client_os: "",
  client_user_agent: "",
  same_device_submission_count: 0,
  same_ip_access_count: 0,
  same_device_access_count: 0,
  source_page_template: "",
  source_page_template_label: "未关联链接",
  activity_id: 0,
  activity_title: "",
  activity_status: "",
  activity_status_label: "",
  linked_user_id: 0,
  linked_username: "",
  created_at: "",
  is_legacy_encrypted: false,
  workflow_status: "new",
  workflow_status_label: "待处理",
  assignee_admin_id: 0,
  assignee_name: "",
  follow_up_at: "",
  processed_at: "",
  tags: [],
  notes: [],
  timeline: [],
});

window.emptyActivitySummary = () => ({
  id: 0,
  activity_key: "",
  title: "",
  description: "",
  status: "",
  status_label: "",
  page_template: "",
  page_template_label: "",
  default_template_version_id: 0,
  template_id: 0,
  template_version_id: 0,
  template_key: "",
  template_name: "",
  template_type: "",
  template_source_type: "",
  default_expire_days: 0,
  default_max_submissions: 0,
  link_count: 0,
  available_link_count: 0,
  submission_count: 0,
  access_count: 0,
  is_accessible: true,
  availability_code: "",
  availability_label: "",
  created_at: "",
  updated_at: "",
  start_at: "",
  start_at_raw: "",
  end_at: "",
  end_at_raw: "",
});

window.emptyAccessAnalyticsLink = () => ({
  id: null,
  hash: "",
  page_template: "manual",
  page_template_label: "手动选择页",
  activity: window.emptyActivitySummary(),
  user: {
    id: "",
    username: "",
    email: "",
    department: "",
  },
  access_count: 0,
  submission_count: 0,
  unique_ip_count: 0,
  unique_device_count: 0,
  last_accessed_at: "",
});

window.defaultAccessAnalyticsOverview = () => ({
  funnel: {
    page_view_devices: 0,
    form_start_devices: 0,
    submit_success_devices: 0,
    page_view_events: 0,
    form_start_events: 0,
    submit_success_events: 0,
  },
  daily_trend: [],
  template_breakdown: [],
  link_breakdown: [],
});

window.emptyActivityDeliveryConfig = () => ({
  id: null,
  activity_id: 0,
  enabled: false,
  subject_template: "",
  html_template: "",
  notify_on_first_click: true,
  notify_on_submit: true,
  updated_at: "",
});

window.defaultActivityDeliverySummary = () => ({
  planned_total: 0,
  success_total: 0,
  failed_total: 0,
  skipped_total: 0,
  clicked_recipients: 0,
  click_total: 0,
  submitted_recipients: 0,
  submit_total: 0,
  click_rate: 0,
  submit_rate: 0,
});

window.defaultActivityDeliveryRecipientSummary = () => ({
  total: 0,
  manual_total: 0,
  imported_total: 0,
  legacy_total: 0,
});

window.emptyActivityDeliveryManualRecipient = () => ({
  email: "",
  name: "",
  department: "",
});

window.emptySubmissionForm = () => ({
  model: "",
  name: "",
  employee_id: "",
  phone: "",
  address: "",
  workflow_status: "new",
  assignee_name: "",
  follow_up_at: "",
});

window.defaultSubmissionBatchForm = () => ({
  workflow_status: "",
  assignee_name: "",
  follow_up_at: "",
});

window.emptyUser = () => ({
  id: "",
  username: "",
  email: "",
  department: "",
});

window.defaultLinkGenerator = () => ({
  open: false,
  source: "links",
  activityId: "",
  expireDays: 7,
  maxSubmissions: 1,
  pageTemplate: "lottery",
  templateVersionID: 0,
  searchKeyword: "",
  searchResults: [],
  selectedUserIds: [],
  isSearching: false,
  isSubmitting: false,
});

window.defaultLinkListFilters = () => ({
  include_deleted: false,
  activity_id: "",
});

window.defaultLinkEditForm = () => ({
  activity_id: "",
  is_paused: false,
  max_submissions: 1,
  page_template: "manual",
  template_version_id: 0,
  expires_at: "",
  dingtalk_notify_enabled: false,
  dingtalk_notify_on_first_click: true,
  dingtalk_notify_on_submit: true,
});

window.emptyLinkDetail = () => ({
  id: null,
  hash: "",
  link: "",
  admin_link: "",
  expires: "",
  expires_raw: "",
  last_submitted_at: "",
  status: "",
  status_code: "",
  is_paused: false,
  is_deleted: false,
  max_submissions: 1,
  submission_count: 0,
  remaining_submissions: 0,
  can_delete: false,
  deleted_at: "",
  deleted_at_raw: "",
  page_template: "manual",
  page_template_label: "手动选择页",
  template_id: 0,
  template_version_id: 0,
  template_key: "",
  template_name: "",
  template_type: "manual",
  template_source_type: "builtin",
  dingtalk_notify_enabled: false,
  dingtalk_notify_on_first_click: true,
  dingtalk_notify_on_submit: true,
  dingtalk_first_click_notified_at: "",
  dingtalk_last_submit_notified_at: "",
  activity: window.emptyActivitySummary(),
  user: {
    id: "",
    username: "",
    email: "",
    department: "",
  },
  submissions: [],
  submission_total: 0,
});

window.defaultLotteryStats = () => ({
  total_prizes: 0,
  active_prizes: 0,
  available_prizes: 0,
  total_stock: 0,
  remaining_stock: 0,
  consumed_stock: 0,
  pending_draws: 0,
  submitted_draws: 0,
});

window.emptyLotteryPrize = () => ({
  id: null,
  prize_key: "",
  title: "",
  category: "",
  value_label: "",
  total_stock: 0,
  remaining_stock: 0,
  consumed_stock: 0,
  display_order: 1,
  is_active: true,
  pending_draws: 0,
  submitted_draws: 0,
  updated_at: "",
});

window.emptyLotteryPrizeDetail = () => ({
  prize: window.emptyLotteryPrize(),
  records: [],
});

window.emptyLotteryPrizeForm = () => ({
  id: null,
  prize_key: "",
  title: "",
  category: "",
  value_label: "",
  total_stock: 0,
  display_order: 1,
  is_active: true,
});

window.defaultActivityStats = () => ({
  total: 0,
  draft: 0,
  published: 0,
  offline: 0,
  archived: 0,
  links: 0,
  submissions: 0,
  accesses: 0,
});

window.emptyActivityForm = () => ({
  id: null,
  title: "",
  description: "",
  status: "draft",
  page_template: "lottery",
  default_template_version_id: 0,
  default_expire_days: 7,
  default_max_submissions: 1,
  start_at: "",
  end_at: "",
});

window.createActivityFormField = () => ({
  id: null,
  field_key: "",
  field_type: "text",
  label: "",
  help_text: "",
  placeholder: "",
  default_value: "",
  required: false,
  enabled: true,
  options_text: "",
  validation_rules: {
    min_length: 0,
    max_length: 0,
    pattern: "",
    min_selections: 0,
    max_selections: 0,
  },
  condition_field_key: "",
  condition_operator: "eq",
  condition_value: "",
  condition_values_text: "",
  sort_order: 1,
});

window.emptyActivityFormConfig = () => ({
  id: null,
  activity_id: 0,
  title: "",
  description: "",
  field_count: 0,
  fields: [],
});

window.emptyActivityWorkbench = () => ({
  open: false,
  tab: "basic",
  activity: window.emptyActivitySummary(),
  modules: [],
  insights: {
    workflow: {
      total: 0,
      new_count: 0,
      processing_count: 0,
      completed_count: 0,
      rejected_count: 0,
      archived_count: 0,
      avg_process_hours: 0,
      follow_up_due_count: 0,
      completion_rate: 0,
    },
    field_completion: [],
  },
  isLoadingModules: false,
  isLoadingInsights: false,
});

window.activityFormFieldTypeOptions = [
  { value: "text", label: "单行文本" },
  { value: "textarea", label: "多行文本" },
  { value: "mobile", label: "手机号" },
  { value: "single_select", label: "单选" },
  { value: "multi_select", label: "多选" },
  { value: "select", label: "下拉选择" },
  { value: "date", label: "日期" },
  { value: "region", label: "地区" },
  { value: "agreement", label: "确认勾选" },
  { value: "static_text", label: "说明文案" },
];

window.activityFormFieldPresetOptions = [
  {
    key: "name",
    label: "姓名",
    description: "常用身份字段",
    field: {
      field_key: "name",
      field_type: "text",
      label: "姓名",
      placeholder: "请输入姓名",
      help_text: "用于核验领取人身份",
      required: true,
      validation_rules: {
        max_length: 32,
      },
    },
  },
  {
    key: "employee_id",
    label: "工号",
    description: "内部识别字段",
    field: {
      field_key: "employee_id",
      field_type: "text",
      label: "工号",
      placeholder: "请输入工号",
      help_text: "用于内部身份匹配",
      validation_rules: {
        max_length: 64,
      },
    },
  },
  {
    key: "phone",
    label: "手机号",
    description: "联系与通知",
    field: {
      field_key: "phone",
      field_type: "mobile",
      label: "手机号",
      placeholder: "请输入手机号码",
      help_text: "用于联系与结果通知",
      required: true,
    },
  },
  {
    key: "address",
    label: "收货地址",
    description: "实物邮寄场景",
    field: {
      field_key: "address",
      field_type: "textarea",
      label: "收货地址",
      placeholder: "请输入详细收货地址",
      help_text: "请填写可正常收件的详细地址",
      required: true,
      validation_rules: {
        max_length: 200,
      },
    },
  },
  {
    key: "model",
    label: "型号规格",
    description: "便于统计偏好",
    field: {
      field_key: "model",
      field_type: "text",
      label: "型号规格",
      placeholder: "请输入型号或规格",
      help_text: "用于登记设备型号或礼品规格",
      validation_rules: {
        max_length: 80,
      },
    },
  },
  {
    key: "agreement",
    label: "确认勾选",
    description: "规则确认场景",
    field: {
      field_key: "agreement_confirm",
      field_type: "agreement",
      label: "我已阅读并确认上述说明",
      help_text: "提交前需完成确认",
      required: true,
    },
  },
];

window.knownTabs = ["activities", "templates", "submissions", "analytics", "users", "config"];
window.activityWorkbenchTabOptions = [
  { value: "basic", label: "基础信息" },
  { value: "form", label: "表单" },
  { value: "delivery", label: "投放" },
  { value: "links", label: "链接" },
  { value: "plugins", label: "插件" },
  { value: "data", label: "数据" },
];
window.validActivityWorkbenchTabs = new Set(window.activityWorkbenchTabOptions.map((option) => option.value));
window.configSectionOptions = [
  { value: "business", label: "业务设置" },
  { value: "delivery", label: "邮件配置" },
  { value: "notifications", label: "通知配置" },
  { value: "prizes", label: "奖池资产" },
  { value: "system", label: "系统信息" },
  { value: "logging", label: "日志设置" },
];
window.validConfigSections = new Set(window.configSectionOptions.map((option) => option.value));

window.submissionWorkflowOptions = [
  { value: "new", label: "待处理" },
  { value: "processing", label: "处理中" },
  { value: "completed", label: "已完成" },
  { value: "rejected", label: "已驳回" },
  { value: "archived", label: "已归档" },
];

window.linkTemplateOptions = [
  {
    value: "lottery",
    label: "抽奖页",
    description: "先转盘抽奖，再填写提交信息",
  },
  {
    value: "manual",
    label: "手动选择页",
    description: "沿用当前手动选择礼品的填写流程",
  },
  {
    value: "benefits",
    label: "福利选择页",
    description: "先从福利清单中选择项目，再填写领奖信息",
  },
  {
    value: "weak-password-check",
    label: "弱口令自查页",
    description: "安全教育确认页，仅提交姓名、手机号和身份证号",
  },
];
window.validLinkTemplateValues = new Set(window.linkTemplateOptions.map((option) => option.value));
window.fallbackPublishedTemplateOptions = () => window.linkTemplateOptions.map((option, index) => ({
  template_id: 0,
  template_version_id: -(index + 1),
  template_key: `builtin-${option.value}`,
  template_name: option.label,
  template_description: option.description,
  template_type: option.value,
  template_type_label: option.label,
  template_source_type: "builtin",
  template_source_label: "系统内置",
  version_no: index + 1,
  preview_image_path: "",
  preview_url: "",
  runtime_preview_url: "",
}));

window.emptyTemplateRecord = () => ({
  id: 0,
  template_key: "",
  name: "",
  description: "",
  template_type: "",
  template_type_label: "",
  source_type: "uploaded",
  source_type_label: "上传模板",
  status: "active",
  status_label: "可用",
  published_version_id: 0,
  version_count: 0,
  created_at: "",
  updated_at: "",
  published_version: null,
  latest_version: null,
  latest_draft_version: null,
  usage_summary: {
    activity_ref_count: 0,
    link_ref_count: 0,
  },
  can_delete: false,
  delete_block_reason: "",
});

window.emptyTemplateVersion = () => ({
  id: 0,
  template_id: 0,
  template_key: "",
  template_name: "",
  template_description: "",
  template_type: "",
  template_type_label: "",
  template_source_type: "uploaded",
  template_source_label: "上传模板",
  version_no: 0,
  entry_html: "index.html",
  preview_image_path: "",
  status: "draft",
  status_label: "草稿",
  checksum: "",
  created_at: "",
  updated_at: "",
  validation_report: {},
  preview_url: "",
  runtime_preview_url: "",
  download_url: "",
});

window.defaultTemplateManager = () => ({
  list: [],
  options: [],
  isLoading: false,
  isUploading: false,
  isSaving: false,
  isApplying: false,
  uploadFile: null,
  uploadDirectoryFiles: [],
  uploadDirectoryRoot: "",
  uploadFeedbackType: "",
  uploadFeedbackText: "",
  selectedTemplateId: 0,
  selectedVersionId: 0,
  runtimePreviewLinkHash: "",
  showUploadDialog: false,
  showEditDialog: false,
  showVersionsDialog: false,
  showApplyDialog: false,
  applySearchKeyword: "",
  applyTemplateId: 0,
  applyVersionId: 0,
  applySelectedActivityId: 0,
  lastAppliedActivityId: 0,
  lastAppliedActivityTitle: "",
  currentTemplate: window.emptyTemplateRecord(),
  versions: [],
});
