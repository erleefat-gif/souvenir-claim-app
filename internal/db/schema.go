package db

import (
	"database/sql"
	"fmt"
)

type lotteryPrizeSeed struct {
	PrizeKey     string
	Title        string
	Category     string
	ValueLabel   string
	TotalStock   int
	DisplayOrder int
	IsActive     bool
}

type builtinClaimTemplateSeed struct {
	TemplateKey  string
	Name         string
	Description  string
	TemplateType string
}

var defaultLotteryPrizeSeeds = []lotteryPrizeSeed{
	{PrizeKey: "henan-drama-city", Title: "只有河南·戏剧幻城谷雨卡", Category: "热门甄选", ValueLabel: "¥1090", TotalStock: 5, DisplayOrder: 1, IsActive: true},
	{PrizeKey: "fantawild-gold", Title: "郑州方特欢乐世界金卡", Category: "热门甄选", ValueLabel: "¥1299", TotalStock: 5, DisplayOrder: 2, IsActive: true},
	{PrizeKey: "yinji-animal-kingdom", Title: "银基动物王国亲子年卡", Category: "热门甄选", ValueLabel: "¥498", TotalStock: 5, DisplayOrder: 3, IsActive: true},
	{PrizeKey: "yuntaishan-pass", Title: "云台山风景名胜区年卡", Category: "自然风光", ValueLabel: "¥300", TotalStock: 8, DisplayOrder: 4, IsActive: true},
	{PrizeKey: "laojunshan-pass", Title: "老君山景区四季卡", Category: "自然风光", ValueLabel: "¥360", TotalStock: 8, DisplayOrder: 5, IsActive: true},
	{PrizeKey: "longmen-grottoes-pass", Title: "龙门石窟特惠年卡", Category: "文化历史", ValueLabel: "¥180", TotalStock: 10, DisplayOrder: 6, IsActive: true},
	{PrizeKey: "shaolin-songshan-pass", Title: "嵩山少林寺景区联票年卡", Category: "文化历史", ValueLabel: "¥260", TotalStock: 10, DisplayOrder: 7, IsActive: true},
	{PrizeKey: "wansuishan-pass", Title: "万岁山武侠城年卡", Category: "主题娱乐", ValueLabel: "¥150", TotalStock: 20, DisplayOrder: 8, IsActive: true},
	{PrizeKey: "qingming-riverside-pass", Title: "清明上河园年卡", Category: "主题娱乐", ValueLabel: "¥198", TotalStock: 20, DisplayOrder: 9, IsActive: true},
	{PrizeKey: "huayi-movie-town-night", Title: "建业·华谊兄弟电影小镇夜游卡", Category: "主题娱乐", ValueLabel: "¥220", TotalStock: 15, DisplayOrder: 10, IsActive: true},
	{PrizeKey: "wansuishan-half-price", Title: "万岁山武侠城年卡五折优惠券", Category: "限量特惠", ValueLabel: "¥75", TotalStock: 50, DisplayOrder: 11, IsActive: true},
}

var builtinClaimTemplateSeeds = []builtinClaimTemplateSeed{
	{TemplateKey: "builtin-manual", Name: "内置手动选择页", Description: "系统内置的手动选择 / 表单收集模板。", TemplateType: "manual"},
	{TemplateKey: "builtin-lottery", Name: "内置抽奖页", Description: "系统内置的抽奖演练模板。", TemplateType: "lottery"},
	{TemplateKey: "builtin-benefits", Name: "内置福利选择页", Description: "系统内置的福利选择演练模板。", TemplateType: "benefits"},
	{TemplateKey: "builtin-weak-password-check", Name: "内置弱口令确认页", Description: "系统内置的弱口令自查确认模板。", TemplateType: "weak-password-check"},
}

func EnsureSchema(db *sql.DB, database string) error {
	if database == "" {
		return fmt.Errorf("database name is empty")
	}

	if err := ensureActivityTables(db, database); err != nil {
		return err
	}

	addedSubmissionCount, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"submission_count",
		"ALTER TABLE generated_links ADD COLUMN submission_count INT NOT NULL DEFAULT 0",
	)
	if err != nil {
		return fmt.Errorf("ensure generated_links.submission_count failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"is_paused",
		"ALTER TABLE generated_links ADD COLUMN is_paused TINYINT(1) NOT NULL DEFAULT 0",
	); err != nil {
		return fmt.Errorf("ensure generated_links.is_paused failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"max_submissions",
		"ALTER TABLE generated_links ADD COLUMN max_submissions INT NOT NULL DEFAULT 1",
	); err != nil {
		return fmt.Errorf("ensure generated_links.max_submissions failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"last_submitted_at",
		"ALTER TABLE generated_links ADD COLUMN last_submitted_at DATETIME NULL",
	); err != nil {
		return fmt.Errorf("ensure generated_links.last_submitted_at failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"page_template",
		"ALTER TABLE generated_links ADD COLUMN page_template VARCHAR(24) NOT NULL DEFAULT 'manual'",
	); err != nil {
		return fmt.Errorf("ensure generated_links.page_template failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"is_deleted",
		"ALTER TABLE generated_links ADD COLUMN is_deleted TINYINT(1) NOT NULL DEFAULT 0",
	); err != nil {
		return fmt.Errorf("ensure generated_links.is_deleted failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"deleted_at",
		"ALTER TABLE generated_links ADD COLUMN deleted_at DATETIME NULL",
	); err != nil {
		return fmt.Errorf("ensure generated_links.deleted_at failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"dingtalk_notify_enabled",
		"ALTER TABLE generated_links ADD COLUMN dingtalk_notify_enabled TINYINT(1) NOT NULL DEFAULT 0",
	); err != nil {
		return fmt.Errorf("ensure generated_links.dingtalk_notify_enabled failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"dingtalk_notify_on_first_click",
		"ALTER TABLE generated_links ADD COLUMN dingtalk_notify_on_first_click TINYINT(1) NOT NULL DEFAULT 1",
	); err != nil {
		return fmt.Errorf("ensure generated_links.dingtalk_notify_on_first_click failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"dingtalk_notify_on_submit",
		"ALTER TABLE generated_links ADD COLUMN dingtalk_notify_on_submit TINYINT(1) NOT NULL DEFAULT 1",
	); err != nil {
		return fmt.Errorf("ensure generated_links.dingtalk_notify_on_submit failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"dingtalk_first_click_notified_at",
		"ALTER TABLE generated_links ADD COLUMN dingtalk_first_click_notified_at DATETIME NULL",
	); err != nil {
		return fmt.Errorf("ensure generated_links.dingtalk_first_click_notified_at failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"dingtalk_last_submit_notified_at",
		"ALTER TABLE generated_links ADD COLUMN dingtalk_last_submit_notified_at DATETIME NULL",
	); err != nil {
		return fmt.Errorf("ensure generated_links.dingtalk_last_submit_notified_at failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"activity_id",
		"ALTER TABLE generated_links ADD COLUMN activity_id INT NULL",
	); err != nil {
		return fmt.Errorf("ensure generated_links.activity_id failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"generated_links",
		"idx_generated_links_activity_id",
		"CREATE INDEX idx_generated_links_activity_id ON generated_links (activity_id)",
	); err != nil {
		return fmt.Errorf("ensure generated_links activity_id index failed: %w", err)
	}

	if _, err := makeColumnNullableIfNeeded(
		db,
		database,
		"generated_links",
		"user_id",
		"ALTER TABLE generated_links MODIFY COLUMN user_id INT NULL",
	); err != nil {
		return fmt.Errorf("ensure generated_links.user_id nullable failed: %w", err)
	}

	defaultActivityID, err := ensureDefaultActivity(db)
	if err != nil {
		return err
	}

	if _, err := db.Exec(`UPDATE generated_links SET activity_id = ? WHERE activity_id IS NULL`, defaultActivityID); err != nil {
		return fmt.Errorf("backfill generated_links.activity_id failed: %w", err)
	}

	if err := ensureTemplateTables(db, database); err != nil {
		return err
	}

	if addedSubmissionCount {
		if _, err := db.Exec(`
			UPDATE generated_links
			SET submission_count = CASE WHEN is_used = 1 THEN 1 ELSE 0 END
		`); err != nil {
			return fmt.Errorf("backfill generated_links.submission_count failed: %w", err)
		}
	}

	if _, err := db.Exec(`
		UPDATE generated_links
		SET max_submissions = CASE WHEN max_submissions < 1 THEN 1 ELSE max_submissions END
	`); err != nil {
		return fmt.Errorf("normalize generated_links.max_submissions failed: %w", err)
	}

	if _, err := db.Exec(`
		UPDATE generated_links
		SET is_used = CASE WHEN submission_count >= max_submissions THEN 1 ELSE 0 END
	`); err != nil {
		return fmt.Errorf("sync generated_links.is_used failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"generated_link_id",
		"ALTER TABLE souvenirs ADD COLUMN generated_link_id INT NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.generated_link_id failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"form_id",
		"ALTER TABLE souvenirs ADD COLUMN form_id INT NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.form_id failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"answers_json",
		"ALTER TABLE souvenirs ADD COLUMN answers_json LONGTEXT NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.answers_json failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"form_snapshot_json",
		"ALTER TABLE souvenirs ADD COLUMN form_snapshot_json LONGTEXT NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.form_snapshot_json failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"prize_id",
		"ALTER TABLE souvenirs ADD COLUMN prize_id VARCHAR(128) NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.prize_id failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"prize_name",
		"ALTER TABLE souvenirs ADD COLUMN prize_name VARCHAR(255) NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.prize_name failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"lottery_draw_id",
		"ALTER TABLE souvenirs ADD COLUMN lottery_draw_id INT NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.lottery_draw_id failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"client_device_id",
		"ALTER TABLE souvenirs ADD COLUMN client_device_id VARCHAR(64) NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.client_device_id failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"client_device_type",
		"ALTER TABLE souvenirs ADD COLUMN client_device_type VARCHAR(16) NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.client_device_type failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"client_browser",
		"ALTER TABLE souvenirs ADD COLUMN client_browser VARCHAR(64) NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.client_browser failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"client_os",
		"ALTER TABLE souvenirs ADD COLUMN client_os VARCHAR(64) NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.client_os failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"client_user_agent",
		"ALTER TABLE souvenirs ADD COLUMN client_user_agent TEXT NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.client_user_agent failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"workflow_status",
		"ALTER TABLE souvenirs ADD COLUMN workflow_status VARCHAR(24) NOT NULL DEFAULT 'new'",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.workflow_status failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"assignee_admin_id",
		"ALTER TABLE souvenirs ADD COLUMN assignee_admin_id INT NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.assignee_admin_id failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"assignee_name",
		"ALTER TABLE souvenirs ADD COLUMN assignee_name VARCHAR(120) NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.assignee_name failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"follow_up_at",
		"ALTER TABLE souvenirs ADD COLUMN follow_up_at DATETIME NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.follow_up_at failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"souvenirs",
		"processed_at",
		"ALTER TABLE souvenirs ADD COLUMN processed_at DATETIME NULL",
	); err != nil {
		return fmt.Errorf("ensure souvenirs.processed_at failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"souvenirs",
		"idx_souvenirs_form_id",
		"CREATE INDEX idx_souvenirs_form_id ON souvenirs (form_id)",
	); err != nil {
		return fmt.Errorf("ensure souvenirs form_id index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"souvenirs",
		"idx_souvenirs_generated_link_id",
		"CREATE INDEX idx_souvenirs_generated_link_id ON souvenirs (generated_link_id)",
	); err != nil {
		return fmt.Errorf("ensure souvenirs generated_link_id index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"souvenirs",
		"idx_souvenirs_lottery_draw_id",
		"CREATE INDEX idx_souvenirs_lottery_draw_id ON souvenirs (lottery_draw_id)",
	); err != nil {
		return fmt.Errorf("ensure souvenirs lottery_draw_id index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"souvenirs",
		"idx_souvenirs_generated_link_device_id",
		"CREATE INDEX idx_souvenirs_generated_link_device_id ON souvenirs (generated_link_id, client_device_id)",
	); err != nil {
		return fmt.Errorf("ensure souvenirs generated_link_id + client_device_id index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"souvenirs",
		"idx_souvenirs_workflow_status_created_at",
		"CREATE INDEX idx_souvenirs_workflow_status_created_at ON souvenirs (workflow_status, created_at)",
	); err != nil {
		return fmt.Errorf("ensure souvenirs workflow_status + created_at index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"souvenirs",
		"idx_souvenirs_assignee_name",
		"CREATE INDEX idx_souvenirs_assignee_name ON souvenirs (assignee_name)",
	); err != nil {
		return fmt.Errorf("ensure souvenirs assignee_name index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"souvenirs",
		"idx_souvenirs_follow_up_at",
		"CREATE INDEX idx_souvenirs_follow_up_at ON souvenirs (follow_up_at)",
	); err != nil {
		return fmt.Errorf("ensure souvenirs follow_up_at index failed: %w", err)
	}

	if err := ensureClientAccessEventTable(db, database); err != nil {
		return err
	}

	if err := ensureFormTables(db, database); err != nil {
		return err
	}

	if err := ensureActivityEventTable(db, database); err != nil {
		return err
	}

	if err := ensureActivityModuleTables(db, database); err != nil {
		return err
	}

	if err := ensureDeliveryTables(db, database); err != nil {
		return err
	}

	if err := seedActivityDeliveryRecipients(db); err != nil {
		return err
	}

	if err := ensureSubmissionWorkflowTables(db, database); err != nil {
		return err
	}

	if err := ensureLotteryTables(db); err != nil {
		return err
	}

	if err := seedLotteryPrizes(db); err != nil {
		return err
	}

	if err := seedActivityModules(db); err != nil {
		return err
	}

	return nil
}

func ensureActivityTables(db *sql.DB, database string) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS activities (
			id INT AUTO_INCREMENT PRIMARY KEY,
			activity_key VARCHAR(96) NOT NULL,
			title VARCHAR(255) NOT NULL,
			description TEXT NULL,
			status VARCHAR(24) NOT NULL DEFAULT 'draft',
			page_template VARCHAR(24) NOT NULL DEFAULT 'lottery',
			default_expire_days INT NOT NULL DEFAULT 7,
			default_max_submissions INT NOT NULL DEFAULT 1,
			start_at DATETIME NULL,
			end_at DATETIME NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_activities_key (activity_key),
			KEY idx_activities_status_updated (status, updated_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure activities failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"activities",
		"idx_activities_status_updated",
		"CREATE INDEX idx_activities_status_updated ON activities (status, updated_at)",
	); err != nil {
		return fmt.Errorf("ensure activities status_updated index failed: %w", err)
	}

	return nil
}

func ensureTemplateTables(db *sql.DB, database string) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS claim_templates (
			id INT AUTO_INCREMENT PRIMARY KEY,
			template_key VARCHAR(96) NOT NULL,
			name VARCHAR(255) NOT NULL,
			description TEXT NULL,
			template_type VARCHAR(32) NOT NULL DEFAULT 'manual',
			source_type VARCHAR(24) NOT NULL DEFAULT 'uploaded',
			status VARCHAR(24) NOT NULL DEFAULT 'active',
			published_version_id INT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_claim_templates_key (template_key),
			KEY idx_claim_templates_type_status (template_type, status),
			KEY idx_claim_templates_source_updated (source_type, updated_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure claim_templates failed: %w", err)
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS claim_template_versions (
			id INT AUTO_INCREMENT PRIMARY KEY,
			template_id INT NOT NULL,
			version_no INT NOT NULL DEFAULT 1,
			manifest_json LONGTEXT NULL,
			storage_dir VARCHAR(512) NULL,
			entry_html VARCHAR(255) NOT NULL DEFAULT 'index.html',
			preview_image_path VARCHAR(255) NULL,
			validation_report_json LONGTEXT NULL,
			status VARCHAR(24) NOT NULL DEFAULT 'draft',
			checksum VARCHAR(128) NOT NULL DEFAULT '',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_claim_template_versions_template_version (template_id, version_no),
			KEY idx_claim_template_versions_template_status (template_id, status, version_no),
			KEY idx_claim_template_versions_checksum (checksum)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure claim_template_versions failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"activities",
		"default_template_version_id",
		"ALTER TABLE activities ADD COLUMN default_template_version_id INT NULL AFTER page_template",
	); err != nil {
		return fmt.Errorf("ensure activities.default_template_version_id failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"generated_links",
		"template_version_id",
		"ALTER TABLE generated_links ADD COLUMN template_version_id INT NULL AFTER page_template",
	); err != nil {
		return fmt.Errorf("ensure generated_links.template_version_id failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"activities",
		"idx_activities_default_template_version_id",
		"CREATE INDEX idx_activities_default_template_version_id ON activities (default_template_version_id)",
	); err != nil {
		return fmt.Errorf("ensure activities default_template_version_id index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"generated_links",
		"idx_generated_links_template_version_id",
		"CREATE INDEX idx_generated_links_template_version_id ON generated_links (template_version_id)",
	); err != nil {
		return fmt.Errorf("ensure generated_links template_version_id index failed: %w", err)
	}

	builtinVersionIDs, err := seedBuiltinClaimTemplates(db)
	if err != nil {
		return err
	}

	for templateType, versionID := range builtinVersionIDs {
		if _, err := db.Exec(
			`UPDATE activities SET default_template_version_id = ? WHERE (default_template_version_id IS NULL OR default_template_version_id = 0) AND COALESCE(page_template, '') = ?`,
			versionID,
			templateType,
		); err != nil {
			return fmt.Errorf("backfill activities.default_template_version_id failed: %w", err)
		}
		if _, err := db.Exec(
			`UPDATE generated_links SET template_version_id = ? WHERE (template_version_id IS NULL OR template_version_id = 0) AND COALESCE(page_template, '') = ?`,
			versionID,
			templateType,
		); err != nil {
			return fmt.Errorf("backfill generated_links.template_version_id failed: %w", err)
		}
	}

	return nil
}

func ensureFormTables(db *sql.DB, database string) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS forms (
			id INT AUTO_INCREMENT PRIMARY KEY,
			activity_id INT NOT NULL,
			title VARCHAR(255) NOT NULL,
			description TEXT NULL,
			is_active TINYINT(1) NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_forms_activity_id (activity_id),
			KEY idx_forms_activity_updated (activity_id, updated_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure forms failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"forms",
		"idx_forms_activity_updated",
		"CREATE INDEX idx_forms_activity_updated ON forms (activity_id, updated_at)",
	); err != nil {
		return fmt.Errorf("ensure forms activity_updated index failed: %w", err)
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS form_fields (
			id INT AUTO_INCREMENT PRIMARY KEY,
			form_id INT NOT NULL,
			field_key VARCHAR(64) NOT NULL,
			field_type VARCHAR(32) NOT NULL,
			label VARCHAR(255) NOT NULL,
			help_text TEXT NULL,
			placeholder VARCHAR(255) NULL,
			default_value TEXT NULL,
			required TINYINT(1) NOT NULL DEFAULT 0,
			options_json LONGTEXT NULL,
			validation_rules_json LONGTEXT NULL,
			conditions_json LONGTEXT NULL,
			sort_order INT NOT NULL DEFAULT 0,
			is_enabled TINYINT(1) NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_form_fields_form_key (form_id, field_key),
			KEY idx_form_fields_form_sort (form_id, sort_order, id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure form_fields failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"form_fields",
		"idx_form_fields_form_sort",
		"CREATE INDEX idx_form_fields_form_sort ON form_fields (form_id, sort_order, id)",
	); err != nil {
		return fmt.Errorf("ensure form_fields form_sort index failed: %w", err)
	}

	return nil
}

func ensureLotteryTables(db *sql.DB) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS lottery_prizes (
			id INT AUTO_INCREMENT PRIMARY KEY,
			prize_key VARCHAR(128) NOT NULL,
			title VARCHAR(255) NOT NULL,
			category VARCHAR(64) NOT NULL,
			value_label VARCHAR(32) NOT NULL,
			total_stock INT NOT NULL DEFAULT 0,
			remaining_stock INT NOT NULL DEFAULT 0,
			display_order INT NOT NULL DEFAULT 0,
			is_active TINYINT(1) NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_lottery_prize_key (prize_key),
			KEY idx_lottery_prizes_active_order (is_active, display_order)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure lottery_prizes failed: %w", err)
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS lottery_draw_records (
			id INT AUTO_INCREMENT PRIMARY KEY,
			generated_link_id INT NOT NULL,
			prize_id INT NOT NULL,
			draw_token VARCHAR(96) NOT NULL,
			status VARCHAR(24) NOT NULL DEFAULT 'pending',
			submission_id INT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			submitted_at DATETIME NULL,
			UNIQUE KEY uniq_lottery_draw_token (draw_token),
			KEY idx_lottery_draw_link_status (generated_link_id, status, created_at),
			KEY idx_lottery_draw_prize_status (prize_id, status, created_at),
			KEY idx_lottery_draw_submission (submission_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure lottery_draw_records failed: %w", err)
	}

	return nil
}

func ensureDefaultActivity(db *sql.DB) (int, error) {
	var existingID int
	err := db.QueryRow(`SELECT id FROM activities WHERE activity_key = 'default-activity' LIMIT 1`).Scan(&existingID)
	if err == nil && existingID > 0 {
		return existingID, nil
	}
	if err != nil && err != sql.ErrNoRows {
		return 0, fmt.Errorf("load default activity failed: %w", err)
	}

	result, err := db.Exec(
		`INSERT INTO activities
			(activity_key, title, description, status, page_template, default_expire_days, default_max_submissions)
		 VALUES ('default-activity', '默认活动', '系统自动创建，用于承接历史链接和默认新建链接。', 'published', 'lottery', 7, 1)`,
	)
	if err != nil {
		return 0, fmt.Errorf("create default activity failed: %w", err)
	}

	insertID, err := result.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("read default activity id failed: %w", err)
	}
	return int(insertID), nil
}

func seedBuiltinClaimTemplates(db *sql.DB) (map[string]int, error) {
	result := make(map[string]int, len(builtinClaimTemplateSeeds))

	for _, seed := range builtinClaimTemplateSeeds {
		var templateID int
		err := db.QueryRow(
			`SELECT id FROM claim_templates WHERE template_key = ? LIMIT 1`,
			seed.TemplateKey,
		).Scan(&templateID)
		if err == sql.ErrNoRows {
			insertResult, execErr := db.Exec(
				`INSERT INTO claim_templates
					(template_key, name, description, template_type, source_type, status)
				 VALUES (?, ?, ?, ?, 'builtin', 'active')`,
				seed.TemplateKey,
				seed.Name,
				seed.Description,
				seed.TemplateType,
			)
			if execErr != nil {
				return nil, fmt.Errorf("seed builtin claim template failed: %w", execErr)
			}
			insertID, _ := insertResult.LastInsertId()
			templateID = int(insertID)
		} else if err != nil {
			return nil, fmt.Errorf("load builtin claim template failed: %w", err)
		} else {
			if _, execErr := db.Exec(
				`UPDATE claim_templates
				 SET name = ?, description = ?, template_type = ?, source_type = 'builtin', status = 'active'
				 WHERE id = ?`,
				seed.Name,
				seed.Description,
				seed.TemplateType,
				templateID,
			); execErr != nil {
				return nil, fmt.Errorf("update builtin claim template failed: %w", execErr)
			}
		}

		var versionID int
		err = db.QueryRow(
			`SELECT id FROM claim_template_versions WHERE template_id = ? AND version_no = 1 LIMIT 1`,
			templateID,
		).Scan(&versionID)
		if err == sql.ErrNoRows {
			manifestJSON := fmt.Sprintf(`{"template_key":"%s","name":"%s","description":"%s","template_type":"%s","runtime_mode":"standard","entry_html":"index.html","supported_runtime_version":1}`,
				seed.TemplateKey,
				seed.Name,
				seed.Description,
				seed.TemplateType,
			)
			insertResult, execErr := db.Exec(
				`INSERT INTO claim_template_versions
					(template_id, version_no, manifest_json, storage_dir, entry_html, preview_image_path, validation_report_json, status, checksum)
				 VALUES (?, 1, ?, '', 'index.html', '', '{"builtin":true}', 'published', ?)`,
				templateID,
				manifestJSON,
				seed.TemplateKey,
			)
			if execErr != nil {
				return nil, fmt.Errorf("seed builtin claim template version failed: %w", execErr)
			}
			insertID, _ := insertResult.LastInsertId()
			versionID = int(insertID)
		} else if err != nil {
			return nil, fmt.Errorf("load builtin claim template version failed: %w", err)
		} else {
			if _, execErr := db.Exec(
				`UPDATE claim_template_versions
				 SET status = 'published', entry_html = 'index.html'
				 WHERE id = ?`,
				versionID,
			); execErr != nil {
				return nil, fmt.Errorf("update builtin claim template version failed: %w", execErr)
			}
		}

		if _, err := db.Exec(
			`UPDATE claim_templates SET published_version_id = ?, status = 'active' WHERE id = ?`,
			versionID,
			templateID,
		); err != nil {
			return nil, fmt.Errorf("publish builtin claim template failed: %w", err)
		}
		result[seed.TemplateType] = versionID
	}

	return result, nil
}

func ensureClientAccessEventTable(db *sql.DB, database string) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS client_access_events (
			id INT AUTO_INCREMENT PRIMARY KEY,
			generated_link_id INT NULL,
			link_hash VARCHAR(64) NOT NULL,
			page_template VARCHAR(24) NOT NULL DEFAULT 'manual',
			page_path VARCHAR(255) NOT NULL DEFAULT '',
			client_ip VARCHAR(64) NOT NULL DEFAULT '',
			client_device_id VARCHAR(64) NOT NULL DEFAULT '',
			client_device_type VARCHAR(16) NOT NULL DEFAULT 'unknown',
			client_browser VARCHAR(64) NOT NULL DEFAULT 'unknown',
			client_os VARCHAR(64) NOT NULL DEFAULT 'unknown',
			client_user_agent TEXT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure client_access_events failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"client_access_events",
		"idx_client_access_events_link_created_at",
		"CREATE INDEX idx_client_access_events_link_created_at ON client_access_events (generated_link_id, created_at)",
	); err != nil {
		return fmt.Errorf("ensure client_access_events link_created_at index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"client_access_events",
		"idx_client_access_events_link_client_ip",
		"CREATE INDEX idx_client_access_events_link_client_ip ON client_access_events (generated_link_id, client_ip)",
	); err != nil {
		return fmt.Errorf("ensure client_access_events link_client_ip index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"client_access_events",
		"idx_client_access_events_link_device_id",
		"CREATE INDEX idx_client_access_events_link_device_id ON client_access_events (generated_link_id, client_device_id)",
	); err != nil {
		return fmt.Errorf("ensure client_access_events link_device_id index failed: %w", err)
	}

	return nil
}

func ensureActivityEventTable(db *sql.DB, database string) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS activity_events (
			id INT AUTO_INCREMENT PRIMARY KEY,
			activity_id INT NULL,
			generated_link_id INT NULL,
			link_hash VARCHAR(64) NOT NULL DEFAULT '',
			page_template VARCHAR(24) NOT NULL DEFAULT 'manual',
			event_type VARCHAR(32) NOT NULL,
			page_path VARCHAR(255) NOT NULL DEFAULT '',
			client_ip VARCHAR(64) NOT NULL DEFAULT '',
			client_device_id VARCHAR(64) NOT NULL DEFAULT '',
			client_device_type VARCHAR(16) NOT NULL DEFAULT 'unknown',
			client_browser VARCHAR(64) NOT NULL DEFAULT 'unknown',
			client_os VARCHAR(64) NOT NULL DEFAULT 'unknown',
			client_user_agent TEXT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_activity_events_activity_type_time (activity_id, event_type, created_at),
			KEY idx_activity_events_link_type_time (generated_link_id, event_type, created_at),
			KEY idx_activity_events_device_type_time (client_device_id, event_type, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure activity_events failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"activity_events",
		"idx_activity_events_activity_type_time",
		"CREATE INDEX idx_activity_events_activity_type_time ON activity_events (activity_id, event_type, created_at)",
	); err != nil {
		return fmt.Errorf("ensure activity_events activity_type_time index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"activity_events",
		"idx_activity_events_link_type_time",
		"CREATE INDEX idx_activity_events_link_type_time ON activity_events (generated_link_id, event_type, created_at)",
	); err != nil {
		return fmt.Errorf("ensure activity_events link_type_time index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"activity_events",
		"idx_activity_events_device_type_time",
		"CREATE INDEX idx_activity_events_device_type_time ON activity_events (client_device_id, event_type, created_at)",
	); err != nil {
		return fmt.Errorf("ensure activity_events device_type_time index failed: %w", err)
	}

	return nil
}

func ensureActivityModuleTables(db *sql.DB, database string) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS activity_modules (
			id INT AUTO_INCREMENT PRIMARY KEY,
			activity_id INT NOT NULL,
			module_key VARCHAR(32) NOT NULL,
			enabled TINYINT(1) NOT NULL DEFAULT 1,
			config_json LONGTEXT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_activity_modules_activity_key (activity_id, module_key),
			KEY idx_activity_modules_activity_enabled (activity_id, enabled)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure activity_modules failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"activity_modules",
		"idx_activity_modules_activity_enabled",
		"CREATE INDEX idx_activity_modules_activity_enabled ON activity_modules (activity_id, enabled)",
	); err != nil {
		return fmt.Errorf("ensure activity_modules activity_enabled index failed: %w", err)
	}

	return nil
}

func ensureDeliveryTables(db *sql.DB, database string) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS activity_delivery_settings (
			id INT AUTO_INCREMENT PRIMARY KEY,
			activity_id INT NOT NULL,
			enabled TINYINT(1) NOT NULL DEFAULT 0,
			subject_template TEXT NULL,
			html_template LONGTEXT NULL,
			notify_on_first_click TINYINT(1) NOT NULL DEFAULT 1,
			notify_on_submit TINYINT(1) NOT NULL DEFAULT 1,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_activity_delivery_settings_activity (activity_id),
			KEY idx_activity_delivery_settings_updated (updated_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure activity_delivery_settings failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"activity_delivery_settings",
		"idx_activity_delivery_settings_updated",
		"CREATE INDEX idx_activity_delivery_settings_updated ON activity_delivery_settings (updated_at)",
	); err != nil {
		return fmt.Errorf("ensure activity_delivery_settings updated index failed: %w", err)
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS mail_send_batches (
			id INT AUTO_INCREMENT PRIMARY KEY,
			activity_id INT NOT NULL,
			created_by_name VARCHAR(120) NOT NULL DEFAULT 'admin',
			status VARCHAR(24) NOT NULL DEFAULT 'queued',
			requested_total INT NOT NULL DEFAULT 0,
			queued_total INT NOT NULL DEFAULT 0,
			success_total INT NOT NULL DEFAULT 0,
			failed_total INT NOT NULL DEFAULT 0,
			skipped_total INT NOT NULL DEFAULT 0,
			started_at DATETIME NULL,
			finished_at DATETIME NULL,
			last_error TEXT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			KEY idx_mail_send_batches_activity_created (activity_id, created_at),
			KEY idx_mail_send_batches_status_created (status, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure mail_send_batches failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"mail_send_batches",
		"idx_mail_send_batches_activity_created",
		"CREATE INDEX idx_mail_send_batches_activity_created ON mail_send_batches (activity_id, created_at)",
	); err != nil {
		return fmt.Errorf("ensure mail_send_batches activity_created index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"mail_send_batches",
		"idx_mail_send_batches_status_created",
		"CREATE INDEX idx_mail_send_batches_status_created ON mail_send_batches (status, created_at)",
	); err != nil {
		return fmt.Errorf("ensure mail_send_batches status_created index failed: %w", err)
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS mail_send_items (
			id INT AUTO_INCREMENT PRIMARY KEY,
			batch_id INT NOT NULL,
			activity_id INT NOT NULL,
			generated_link_id INT NOT NULL,
			user_id INT NULL,
			delivery_recipient_id INT NULL,
			recipient_email VARCHAR(255) NOT NULL,
			recipient_name VARCHAR(120) NULL,
			recipient_department VARCHAR(120) NULL,
			subject_rendered VARCHAR(255) NOT NULL,
			html_rendered LONGTEXT NULL,
			text_rendered LONGTEXT NULL,
			send_status VARCHAR(24) NOT NULL DEFAULT 'queued',
			provider_message_id VARCHAR(255) NULL,
			sent_at DATETIME NULL,
			error_message TEXT NULL,
			click_count INT NOT NULL DEFAULT 0,
			first_clicked_at DATETIME NULL,
			last_clicked_at DATETIME NULL,
			submit_count INT NOT NULL DEFAULT 0,
			first_submitted_at DATETIME NULL,
			last_submitted_at DATETIME NULL,
			first_click_notified_at DATETIME NULL,
			last_submit_notified_at DATETIME NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			KEY idx_mail_send_items_batch_status (batch_id, send_status, id),
			KEY idx_mail_send_items_activity_status (activity_id, send_status, created_at),
			KEY idx_mail_send_items_link_created (generated_link_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure mail_send_items failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"mail_send_items",
		"idx_mail_send_items_batch_status",
		"CREATE INDEX idx_mail_send_items_batch_status ON mail_send_items (batch_id, send_status, id)",
	); err != nil {
		return fmt.Errorf("ensure mail_send_items batch_status index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"mail_send_items",
		"idx_mail_send_items_activity_status",
		"CREATE INDEX idx_mail_send_items_activity_status ON mail_send_items (activity_id, send_status, created_at)",
	); err != nil {
		return fmt.Errorf("ensure mail_send_items activity_status index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"mail_send_items",
		"idx_mail_send_items_link_created",
		"CREATE INDEX idx_mail_send_items_link_created ON mail_send_items (generated_link_id, created_at)",
	); err != nil {
		return fmt.Errorf("ensure mail_send_items link_created index failed: %w", err)
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS activity_delivery_recipients (
			id INT AUTO_INCREMENT PRIMARY KEY,
			activity_id INT NOT NULL,
			source_type VARCHAR(24) NOT NULL DEFAULT 'manual',
			imported_user_id INT NULL,
			email VARCHAR(255) NOT NULL,
			normalized_email VARCHAR(255) NOT NULL,
			name VARCHAR(120) NOT NULL,
			department VARCHAR(120) NOT NULL DEFAULT '',
			generated_link_id INT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			updated_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_activity_delivery_recipients_activity_email (activity_id, normalized_email),
			UNIQUE KEY uniq_activity_delivery_recipients_link (generated_link_id),
			KEY idx_activity_delivery_recipients_activity_created (activity_id, created_at),
			KEY idx_activity_delivery_recipients_imported_user (imported_user_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure activity_delivery_recipients failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"activity_delivery_recipients",
		"idx_activity_delivery_recipients_activity_created",
		"CREATE INDEX idx_activity_delivery_recipients_activity_created ON activity_delivery_recipients (activity_id, created_at)",
	); err != nil {
		return fmt.Errorf("ensure activity_delivery_recipients activity_created index failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"activity_delivery_recipients",
		"idx_activity_delivery_recipients_imported_user",
		"CREATE INDEX idx_activity_delivery_recipients_imported_user ON activity_delivery_recipients (imported_user_id)",
	); err != nil {
		return fmt.Errorf("ensure activity_delivery_recipients imported_user index failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"mail_send_items",
		"delivery_recipient_id",
		"ALTER TABLE mail_send_items ADD COLUMN delivery_recipient_id INT NULL AFTER user_id",
	); err != nil {
		return fmt.Errorf("ensure mail_send_items.delivery_recipient_id failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"mail_send_items",
		"recipient_name",
		"ALTER TABLE mail_send_items ADD COLUMN recipient_name VARCHAR(120) NULL AFTER recipient_email",
	); err != nil {
		return fmt.Errorf("ensure mail_send_items.recipient_name failed: %w", err)
	}

	if _, err := addColumnIfMissing(
		db,
		database,
		"mail_send_items",
		"recipient_department",
		"ALTER TABLE mail_send_items ADD COLUMN recipient_department VARCHAR(120) NULL AFTER recipient_name",
	); err != nil {
		return fmt.Errorf("ensure mail_send_items.recipient_department failed: %w", err)
	}

	if _, err := makeColumnNullableIfNeeded(
		db,
		database,
		"mail_send_items",
		"user_id",
		"ALTER TABLE mail_send_items MODIFY COLUMN user_id INT NULL",
	); err != nil {
		return fmt.Errorf("ensure mail_send_items.user_id nullable failed: %w", err)
	}

	return nil
}

func seedActivityDeliveryRecipients(db *sql.DB) error {
	if _, err := db.Exec(`
		INSERT INTO activity_delivery_recipients (
			activity_id,
			source_type,
			imported_user_id,
			email,
			normalized_email,
			name,
			department,
			generated_link_id
		)
		SELECT
			gl.activity_id,
			'legacy_link',
			gl.user_id,
			COALESCE(u.email, ''),
			LOWER(TRIM(COALESCE(u.email, ''))) COLLATE utf8mb4_unicode_ci,
			COALESCE(u.username, ''),
			COALESCE(u.department, ''),
			gl.id
		FROM generated_links gl
		INNER JOIN imported_users u ON u.id = gl.user_id
		INNER JOIN (
			SELECT
				gl.activity_id,
				LOWER(TRIM(COALESCE(u.email, ''))) COLLATE utf8mb4_unicode_ci AS normalized_email,
				MAX(gl.id) AS max_link_id
			FROM generated_links gl
			INNER JOIN imported_users u ON u.id = gl.user_id
			WHERE gl.activity_id IS NOT NULL
			  AND COALESCE(gl.is_deleted, 0) = 0
			  AND TRIM(COALESCE(u.email, '')) <> ''
			GROUP BY gl.activity_id, LOWER(TRIM(COALESCE(u.email, ''))) COLLATE utf8mb4_unicode_ci
		) latest ON latest.max_link_id = gl.id
		LEFT JOIN activity_delivery_recipients adr
			ON adr.activity_id = gl.activity_id
		   AND adr.normalized_email = LOWER(TRIM(COALESCE(u.email, ''))) COLLATE utf8mb4_unicode_ci
		WHERE gl.activity_id IS NOT NULL
		  AND COALESCE(gl.is_deleted, 0) = 0
		  AND TRIM(COALESCE(u.email, '')) <> ''
		  AND adr.id IS NULL
	`); err != nil {
		return fmt.Errorf("seed activity_delivery_recipients failed: %w", err)
	}
	return nil
}

func ensureSubmissionWorkflowTables(db *sql.DB, database string) error {
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS submission_notes (
			id INT AUTO_INCREMENT PRIMARY KEY,
			submission_id INT NOT NULL,
			note_text TEXT NOT NULL,
			author_name VARCHAR(120) NOT NULL DEFAULT '管理员',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_submission_notes_submission_created (submission_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure submission_notes failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"submission_notes",
		"idx_submission_notes_submission_created",
		"CREATE INDEX idx_submission_notes_submission_created ON submission_notes (submission_id, created_at)",
	); err != nil {
		return fmt.Errorf("ensure submission_notes submission_created index failed: %w", err)
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS submission_tags (
			id INT AUTO_INCREMENT PRIMARY KEY,
			tag_name VARCHAR(64) NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_submission_tags_tag_name (tag_name)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure submission_tags failed: %w", err)
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS submission_tag_relations (
			id INT AUTO_INCREMENT PRIMARY KEY,
			submission_id INT NOT NULL,
			tag_id INT NOT NULL,
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			UNIQUE KEY uniq_submission_tag_relations_submission_tag (submission_id, tag_id),
			KEY idx_submission_tag_relations_tag_id (tag_id)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure submission_tag_relations failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"submission_tag_relations",
		"idx_submission_tag_relations_tag_id",
		"CREATE INDEX idx_submission_tag_relations_tag_id ON submission_tag_relations (tag_id)",
	); err != nil {
		return fmt.Errorf("ensure submission_tag_relations tag_id index failed: %w", err)
	}

	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS submission_timeline (
			id INT AUTO_INCREMENT PRIMARY KEY,
			submission_id INT NOT NULL,
			event_type VARCHAR(32) NOT NULL,
			event_summary VARCHAR(255) NOT NULL,
			payload_json LONGTEXT NULL,
			actor_name VARCHAR(120) NOT NULL DEFAULT '管理员',
			created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			KEY idx_submission_timeline_submission_created (submission_id, created_at)
		) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci
	`); err != nil {
		return fmt.Errorf("ensure submission_timeline failed: %w", err)
	}

	if _, err := addIndexIfMissing(
		db,
		database,
		"submission_timeline",
		"idx_submission_timeline_submission_created",
		"CREATE INDEX idx_submission_timeline_submission_created ON submission_timeline (submission_id, created_at)",
	); err != nil {
		return fmt.Errorf("ensure submission_timeline submission_created index failed: %w", err)
	}

	return nil
}

func seedActivityModules(db *sql.DB) error {
	moduleKeys := []string{"lottery", "benefits", "weak-password-check"}
	for _, moduleKey := range moduleKeys {
		if _, err := db.Exec(
			`INSERT INTO activity_modules (activity_id, module_key, enabled, config_json)
			 SELECT a.id, ?, 1, '{}'
			 FROM activities a
			 LEFT JOIN activity_modules am ON am.activity_id = a.id AND am.module_key = ?
			 WHERE am.id IS NULL`,
			moduleKey,
			moduleKey,
		); err != nil {
			return fmt.Errorf("seed activity_modules %s failed: %w", moduleKey, err)
		}
	}
	return nil
}

func seedLotteryPrizes(db *sql.DB) error {
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM lottery_prizes`).Scan(&count); err != nil {
		return fmt.Errorf("count lottery_prizes failed: %w", err)
	}
	if count > 0 {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin lottery prize seed failed: %w", err)
	}
	defer tx.Rollback()

	for _, seed := range defaultLotteryPrizeSeeds {
		if _, err := tx.Exec(
			`INSERT INTO lottery_prizes
				(prize_key, title, category, value_label, total_stock, remaining_stock, display_order, is_active)
			 VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			seed.PrizeKey,
			seed.Title,
			seed.Category,
			seed.ValueLabel,
			seed.TotalStock,
			seed.TotalStock,
			seed.DisplayOrder,
			seed.IsActive,
		); err != nil {
			return fmt.Errorf("seed lottery prize %s failed: %w", seed.PrizeKey, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit lottery prize seed failed: %w", err)
	}

	return nil
}

func addColumnIfMissing(db *sql.DB, database, tableName, columnName, ddl string) (bool, error) {
	exists, err := columnExists(db, database, tableName, columnName)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}

	if _, err := db.Exec(ddl); err != nil {
		return false, err
	}
	return true, nil
}

func addIndexIfMissing(db *sql.DB, database, tableName, indexName, ddl string) (bool, error) {
	exists, err := indexExists(db, database, tableName, indexName)
	if err != nil {
		return false, err
	}
	if exists {
		return false, nil
	}

	if _, err := db.Exec(ddl); err != nil {
		return false, err
	}
	return true, nil
}

func columnExists(db *sql.DB, database, tableName, columnName string) (bool, error) {
	var count int
	err := db.QueryRow(`
		SELECT COUNT(*)
		FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = ?
		  AND TABLE_NAME = ?
		  AND COLUMN_NAME = ?
	`, database, tableName, columnName).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}

func columnAllowsNull(db *sql.DB, database, tableName, columnName string) (bool, error) {
	var nullable string
	err := db.QueryRow(`
		SELECT IS_NULLABLE
		FROM information_schema.COLUMNS
		WHERE TABLE_SCHEMA = ?
		  AND TABLE_NAME = ?
		  AND COLUMN_NAME = ?
		LIMIT 1
	`, database, tableName, columnName).Scan(&nullable)
	if err == sql.ErrNoRows {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return nullable == "YES", nil
}

func makeColumnNullableIfNeeded(db *sql.DB, database, tableName, columnName, ddl string) (bool, error) {
	exists, err := columnExists(db, database, tableName, columnName)
	if err != nil {
		return false, err
	}
	if !exists {
		return false, nil
	}

	nullable, err := columnAllowsNull(db, database, tableName, columnName)
	if err != nil {
		return false, err
	}
	if nullable {
		return false, nil
	}

	if _, err := db.Exec(ddl); err != nil {
		return false, err
	}
	return true, nil
}

func indexExists(db *sql.DB, database, tableName, indexName string) (bool, error) {
	var count int
	err := db.QueryRow(`
		SELECT COUNT(*)
		FROM information_schema.STATISTICS
		WHERE TABLE_SCHEMA = ?
		  AND TABLE_NAME = ?
		  AND INDEX_NAME = ?
	`, database, tableName, indexName).Scan(&count)
	if err != nil {
		return false, err
	}
	return count > 0, nil
}
