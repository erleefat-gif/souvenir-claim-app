package handlers

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"souvenir-claim-app/internal/config"

	"github.com/gorilla/mux"
)

const (
	templateSourceBuiltin  = "builtin"
	templateSourceUploaded = "uploaded"

	templateStatusActive = "active"

	templateVersionStatusDraft     = "draft"
	templateVersionStatusPublished = "published"
	templateVersionStatusArchived  = "archived"

	templateRuntimeModeStandard    = "standard"
	templateRuntimeVersion         = 1
	templateStorageRoot            = "storage/templates"
	templateDefaultMaxUploadBytes  = 8 << 20
	templateAssetPathPublicPrefix  = "/template-assets"
	templateAssetPathAdminPrefix   = "/admin/templates/assets"
	templatePreviewModeMock        = "mock"
	templatePreviewModeRuntime     = "runtime"
	templateManifestFileName       = "manifest.json"
	templateDefaultEntryHTML       = "index.html"
	templateValidationNoExternalJS = "不允许包含自定义脚本、内联脚本或外链脚本"
)

var (
	templateKeyPattern            = regexp.MustCompile(`^[a-z][a-z0-9_-]{2,63}$`)
	templateExternalResourceRegex = regexp.MustCompile(`(?i)(?:src|href)\s*=\s*["'](?:https?:)?//`)
	templateInlineScriptRegex     = regexp.MustCompile(`(?i)<script[\s>]`)
	templateScriptFileRegex       = regexp.MustCompile(`(?i)\.(?:js|mjs|cjs)$`)
	templateImportRegex           = regexp.MustCompile(`(?i)@import\s+url\((?:["'])?(?:https?:)?//`)
	templateInlineHandlerRegex    = regexp.MustCompile(`(?i)\son[a-z]+\s*=`)
)

type claimTemplateRecord struct {
	ID                 int
	TemplateKey        string
	Name               string
	Description        string
	TemplateType       string
	SourceType         string
	Status             string
	PublishedVersionID int
	CreatedAt          time.Time
	UpdatedAt          time.Time
	PublishedVersion   claimTemplateVersionRecord
	LatestVersion      claimTemplateVersionRecord
	LatestDraftVersion claimTemplateVersionRecord
	VersionCount       int
	UsageSummary       claimTemplateUsageSummary
	CanDelete          bool
	DeleteBlockReason  string
}

type claimTemplateUsageSummary struct {
	ActivityRefCount int
	LinkRefCount     int
}

type claimTemplateVersionRecord struct {
	ID                   int
	TemplateID           int
	VersionNo            int
	ManifestJSON         string
	StorageDir           string
	EntryHTML            string
	PreviewImagePath     string
	ValidationReportJSON string
	Status               string
	Checksum             string
	CreatedAt            time.Time
	UpdatedAt            time.Time
	TemplateKey          string
	TemplateName         string
	TemplateDescription  string
	TemplateType         string
	TemplateSourceType   string
}

type claimTemplateManifest struct {
	TemplateKey             string `json:"template_key"`
	Name                    string `json:"name"`
	Description             string `json:"description"`
	TemplateType            string `json:"template_type"`
	RuntimeMode             string `json:"runtime_mode"`
	EntryHTML               string `json:"entry_html"`
	SupportedRuntimeVersion int    `json:"supported_runtime_version"`
	Author                  string `json:"author,omitempty"`
	PreviewImage            string `json:"preview_image,omitempty"`
}

type templateValidationReport struct {
	Errors   []string `json:"errors"`
	Warnings []string `json:"warnings"`
	Slots    []string `json:"slots"`
}

type parsedTemplatePackage struct {
	Manifest         claimTemplateManifest
	EntryHTMLContent string
	Files            map[string][]byte
	Validation       templateValidationReport
	Checksum         string
}

type templateSummary struct {
	ID           int    `json:"template_id"`
	VersionID    int    `json:"template_version_id"`
	TemplateKey  string `json:"template_key"`
	Name         string `json:"template_name"`
	Type         string `json:"template_type"`
	SourceType   string `json:"template_source_type"`
	VersionNo    int    `json:"version_no"`
	Status       string `json:"status"`
	EntryHTML    string `json:"entry_html"`
	PreviewImage string `json:"preview_image_path"`
}

type templateRuntimePayload struct {
	Link      map[string]interface{} `json:"link"`
	Activity  map[string]interface{} `json:"activity"`
	Template  map[string]interface{} `json:"template"`
	Form      map[string]interface{} `json:"form"`
	Lottery   map[string]interface{} `json:"lottery"`
	Benefits  map[string]interface{} `json:"benefits"`
	WeakCheck map[string]interface{} `json:"weak_check"`
	Submit    map[string]interface{} `json:"submit"`
	Status    map[string]interface{} `json:"status"`
}

func TemplateManagementHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			items, err := loadClaimTemplates(r.Context(), db)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "模板列表加载失败")
				return
			}
			options, err := loadPublishedClaimTemplateOptions(r.Context(), db)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "模板选项加载失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"list":    items,
					"options": options,
				},
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
	}
}

func TemplateUploadHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseMultipartForm(templateDefaultMaxUploadBytes); err != nil {
			writeJSONError(w, http.StatusBadRequest, "模板包解析失败")
			return
		}

		pkg, err := parseTemplateUploadRequest(r)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		templateRecord, versionRecord, err := saveUploadedTemplatePackage(r.Context(), db, pkg)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}

		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"template": serializeClaimTemplateRecord(templateRecord),
				"version":  serializeClaimTemplateVersion(versionRecord),
			},
		})
	}
}

func parseTemplateUploadRequest(r *http.Request) (parsedTemplatePackage, error) {
	file, header, err := r.FormFile("file")
	if err == nil {
		defer file.Close()
		if !strings.HasSuffix(strings.ToLower(strings.TrimSpace(header.Filename)), ".zip") {
			return parsedTemplatePackage{}, fmt.Errorf("当前仅支持 ZIP 模板包上传")
		}

		payload, readErr := io.ReadAll(io.LimitReader(file, templateDefaultMaxUploadBytes+1))
		if readErr != nil {
			return parsedTemplatePackage{}, fmt.Errorf("模板包读取失败")
		}
		if len(payload) == 0 {
			return parsedTemplatePackage{}, fmt.Errorf("模板包内容为空")
		}
		if len(payload) > templateDefaultMaxUploadBytes {
			return parsedTemplatePackage{}, fmt.Errorf("模板包不能超过 8MB")
		}
		return parseTemplatePackage(payload)
	}

	var fileHeaders []*multipart.FileHeader
	if r.MultipartForm != nil {
		fileHeaders = r.MultipartForm.File["package_files"]
	}
	if len(fileHeaders) == 0 {
		return parsedTemplatePackage{}, fmt.Errorf("请上传 ZIP 模板包或选择模板目录")
	}

	paths := []string{}
	if r.MultipartForm != nil {
		paths = r.MultipartForm.Value["package_paths"]
	}
	return parseTemplatePackageFromMultipartFiles(fileHeaders, paths)
}

func TemplateDetailHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		templateID, err := parsePositiveIntStrict(muxPathVar(r, "id"))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的模板ID")
			return
		}

		switch r.Method {
		case http.MethodGet:
			record, found, err := getClaimTemplateByID(r.Context(), db, templateID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "模板详情加载失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "模板不存在")
				return
			}
			versions, err := loadClaimTemplateVersions(r.Context(), db, templateID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "模板版本加载失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"template": serializeClaimTemplateRecord(record),
					"versions": serializeClaimTemplateVersions(versions),
				},
			})
		case http.MethodPut:
			var payload struct {
				Name        string `json:"name"`
				Description string `json:"description"`
				Status      string `json:"status"`
			}
			if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
				writeJSONError(w, http.StatusBadRequest, "无效的请求格式")
				return
			}
			name := strings.TrimSpace(payload.Name)
			if name == "" {
				writeJSONError(w, http.StatusBadRequest, "模板名称不能为空")
				return
			}
			status := normalizeClaimTemplateStatus(payload.Status)
			if _, err := db.ExecContext(
				r.Context(),
				`UPDATE claim_templates SET name = ?, description = ?, status = ? WHERE id = ?`,
				name,
				strings.TrimSpace(payload.Description),
				status,
				templateID,
			); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "模板更新失败")
				return
			}
			record, found, err := getClaimTemplateByID(r.Context(), db, templateID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "模板详情加载失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "模板不存在")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data":   serializeClaimTemplateRecord(record),
			})
		case http.MethodDelete:
			record, found, err := getClaimTemplateByID(r.Context(), db, templateID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, "模板详情加载失败")
				return
			}
			if !found {
				writeJSONError(w, http.StatusNotFound, "模板不存在")
				return
			}
			if !record.CanDelete {
				writeJSONError(w, http.StatusConflict, record.DeleteBlockReason)
				return
			}
			if err := deleteClaimTemplate(r.Context(), db, record); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "模板删除失败")
				return
			}
			writeJSON(w, http.StatusOK, map[string]interface{}{
				"status": "success",
				"data": map[string]interface{}{
					"id": templateID,
				},
			})
		default:
			writeJSONError(w, http.StatusMethodNotAllowed, "不支持的请求方法")
		}
	}
}

func TemplateVersionsHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		templateID, err := parsePositiveIntStrict(muxPathVar(r, "id"))
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "无效的模板ID")
			return
		}
		versions, err := loadClaimTemplateVersions(r.Context(), db, templateID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板版本加载失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data": map[string]interface{}{
				"versions": serializeClaimTemplateVersions(versions),
			},
		})
	}
}

func TemplateVersionPublishHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		templateID, versionID, ok := parseTemplateAndVersionPath(w, r)
		if !ok {
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
			return
		}
		defer tx.Rollback()

		version, found, err := getClaimTemplateVersionByID(r.Context(), tx, versionID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板版本加载失败")
			return
		}
		if !found || version.TemplateID != templateID {
			writeJSONError(w, http.StatusNotFound, "模板版本不存在")
			return
		}

		if _, err := tx.ExecContext(r.Context(),
			`UPDATE claim_template_versions SET status = ? WHERE template_id = ? AND status = ?`,
			templateVersionStatusArchived,
			templateID,
			templateVersionStatusPublished,
		); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板版本归档失败")
			return
		}
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE claim_template_versions SET status = ? WHERE id = ?`,
			templateVersionStatusPublished,
			versionID,
		); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板版本发布失败")
			return
		}
		if _, err := tx.ExecContext(r.Context(),
			`UPDATE claim_templates SET published_version_id = ?, status = ? WHERE id = ?`,
			versionID,
			templateStatusActive,
			templateID,
		); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板发布状态更新失败")
			return
		}
		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板发布失败")
			return
		}

		record, _, err := getClaimTemplateVersionByID(r.Context(), db, versionID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板版本加载失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   serializeClaimTemplateVersion(record),
		})
	}
}

func TemplateVersionArchiveHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		templateID, versionID, ok := parseTemplateAndVersionPath(w, r)
		if !ok {
			return
		}

		tx, err := db.BeginTx(r.Context(), nil)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "事务初始化失败")
			return
		}
		defer tx.Rollback()

		version, found, err := getClaimTemplateVersionByID(r.Context(), tx, versionID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板版本加载失败")
			return
		}
		if !found || version.TemplateID != templateID {
			writeJSONError(w, http.StatusNotFound, "模板版本不存在")
			return
		}

		if _, err := tx.ExecContext(r.Context(),
			`UPDATE claim_template_versions SET status = ? WHERE id = ?`,
			templateVersionStatusArchived,
			versionID,
		); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板版本归档失败")
			return
		}
		if version.Status == templateVersionStatusPublished {
			if _, err := tx.ExecContext(r.Context(),
				`UPDATE claim_templates SET published_version_id = NULL WHERE id = ? AND published_version_id = ?`,
				templateID,
				versionID,
			); err != nil {
				writeJSONError(w, http.StatusInternalServerError, "模板归档状态更新失败")
				return
			}
		}
		if err := tx.Commit(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板归档失败")
			return
		}

		record, _, err := getClaimTemplateVersionByID(r.Context(), db, versionID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板版本加载失败")
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   serializeClaimTemplateVersion(record),
		})
	}
}

func TemplateVersionPreviewHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		templateID, versionID, ok := parseTemplateAndVersionPath(w, r)
		if !ok {
			return
		}
		version, found, err := getClaimTemplateVersionByID(r.Context(), db, versionID)
		if err != nil {
			http.Error(w, "模板版本加载失败", http.StatusInternalServerError)
			return
		}
		if !found || version.TemplateID != templateID {
			http.NotFound(w, r)
			return
		}

		mode := normalizeTemplatePreviewMode(r.URL.Query().Get("mode"))
		if version.TemplateSourceType == templateSourceBuiltin {
			if mode == templatePreviewModeRuntime {
				hash := strings.TrimSpace(r.URL.Query().Get("link_hash"))
				if hash != "" {
					http.Redirect(w, r, "/claim/"+hash, http.StatusFound)
					return
				}
				http.Error(w, "真实运行时预览需要提供 link_hash", http.StatusBadRequest)
				return
			}
			bootstrap, err := buildTemplatePreviewBootstrap(r.Context(), db, version, templatePreviewModeMock, "")
			if err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			htmlText, err := renderBuiltinTemplatePreviewHTML(version, bootstrap)
			if err != nil {
				http.Error(w, "内置模板预览渲染失败", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = w.Write([]byte(htmlText))
			return
		}

		bootstrap, err := buildTemplatePreviewBootstrap(r.Context(), db, version, mode, strings.TrimSpace(r.URL.Query().Get("link_hash")))
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		htmlText, err := renderStoredTemplateHTML(version, templatePreviewAssetBase(version.ID), bootstrap)
		if err != nil {
			http.Error(w, "模板预览渲染失败", http.StatusInternalServerError)
			return
		}

		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(htmlText))
	}
}

func TemplateVersionDownloadHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		templateID, versionID, ok := parseTemplateAndVersionPath(w, r)
		if !ok {
			return
		}
		version, found, err := getClaimTemplateVersionByID(r.Context(), db, versionID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板版本加载失败")
			return
		}
		if !found || version.TemplateID != templateID {
			writeJSONError(w, http.StatusNotFound, "模板版本不存在")
			return
		}
		if strings.TrimSpace(version.StorageDir) == "" {
			writeJSONError(w, http.StatusBadRequest, "当前版本没有可下载的模板包")
			return
		}

		var buffer bytes.Buffer
		zipWriter := zip.NewWriter(&buffer)
		if err := filepath.Walk(version.StorageDir, func(path string, info os.FileInfo, walkErr error) error {
			if walkErr != nil {
				return walkErr
			}
			if info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(version.StorageDir, path)
			if err != nil {
				return err
			}
			rel = filepath.ToSlash(rel)
			writer, err := zipWriter.Create(rel)
			if err != nil {
				return err
			}
			content, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			_, err = writer.Write(content)
			return err
		}); err != nil {
			_ = zipWriter.Close()
			writeJSONError(w, http.StatusInternalServerError, "模板包下载失败")
			return
		}
		if err := zipWriter.Close(); err != nil {
			writeJSONError(w, http.StatusInternalServerError, "模板包下载失败")
			return
		}

		filename := fmt.Sprintf("%s-v%d.zip", version.TemplateKey, version.VersionNo)
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
		_, _ = w.Write(buffer.Bytes())
	}
}

func TemplateRuntimeHandler(db *sql.DB, cfg *config.Config) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		hash := strings.TrimSpace(r.URL.Query().Get("link_hash"))
		if hash == "" {
			hash = strings.TrimSpace(r.URL.Query().Get("linkHash"))
		}
		if hash == "" {
			writeJSONError(w, http.StatusBadRequest, "请提供 link_hash")
			return
		}

		payload, err := buildTemplateRuntimeData(r.Context(), db, cfg, hash)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"status": "success",
			"data":   payload,
		})
	}
}

func TemplatePublicAssetHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		serveTemplateAsset(w, r, db, false)
	}
}

func TemplateAdminAssetHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		serveTemplateAsset(w, r, db, true)
	}
}

func loadPublishedClaimTemplateOptions(ctx context.Context, db *sql.DB) ([]map[string]interface{}, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT
			t.id,
			t.template_key,
			t.name,
			t.description,
			t.template_type,
			t.source_type,
			COALESCE(t.published_version_id, 0),
			COALESCE(v.version_no, 0),
			COALESCE(v.preview_image_path, '')
		FROM claim_templates t
		INNER JOIN claim_template_versions v ON v.id = t.published_version_id
		WHERE COALESCE(t.status, ?) = ?
		  AND COALESCE(v.status, ?) = ?
		ORDER BY
			CASE COALESCE(t.source_type, ?) WHEN ? THEN 0 ELSE 1 END,
			CASE COALESCE(t.template_type, ?) WHEN ? THEN 0 WHEN ? THEN 1 WHEN ? THEN 2 ELSE 3 END,
			t.name ASC,
			t.id ASC
	`,
		templateStatusActive,
		templateStatusActive,
		templateVersionStatusPublished,
		templateVersionStatusPublished,
		templateSourceUploaded,
		templateSourceBuiltin,
		pageTemplateManual,
		pageTemplateManual,
		pageTemplateLottery,
		pageTemplateBenefits,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	options := make([]map[string]interface{}, 0)
	for rows.Next() {
		var (
			templateID       int
			templateKey      string
			name             string
			description      string
			templateType     string
			sourceType       string
			versionID        int
			versionNo        int
			previewImagePath string
		)
		if err := rows.Scan(
			&templateID,
			&templateKey,
			&name,
			&description,
			&templateType,
			&sourceType,
			&versionID,
			&versionNo,
			&previewImagePath,
		); err != nil {
			return nil, err
		}
		options = append(options, map[string]interface{}{
			"template_id":          templateID,
			"template_version_id":  versionID,
			"template_key":         templateKey,
			"template_name":        name,
			"template_description": description,
			"template_type":        templateType,
			"template_type_label":  pageTemplateLabel(templateType),
			"template_source_type": sourceType,
			"template_source_label": map[bool]string{
				true:  "系统内置",
				false: "上传模板",
			}[sourceType == templateSourceBuiltin],
			"version_no":          versionNo,
			"preview_image_path":  previewImagePath,
			"preview_url":         adminTemplatePreviewURL(templateID, versionID, templatePreviewModeMock),
			"runtime_preview_url": adminTemplatePreviewURL(templateID, versionID, templatePreviewModeRuntime),
		})
	}
	return options, rows.Err()
}

func loadClaimTemplates(ctx context.Context, db *sql.DB) ([]map[string]interface{}, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT
			t.id,
			COALESCE(t.template_key, ''),
			COALESCE(t.name, ''),
			COALESCE(t.description, ''),
			COALESCE(t.template_type, ?),
			COALESCE(t.source_type, ?),
			COALESCE(t.status, ?),
			COALESCE(t.published_version_id, 0),
			t.created_at,
			t.updated_at,
			COALESCE(vc.version_count, 0),
			COALESCE(v.id, 0),
			COALESCE(v.version_no, 0),
			COALESCE(v.entry_html, ''),
			COALESCE(v.preview_image_path, ''),
			COALESCE(v.status, '')
		FROM claim_templates t
		LEFT JOIN (
			SELECT template_id, COUNT(*) AS version_count
			FROM claim_template_versions
			GROUP BY template_id
		) vc ON vc.template_id = t.id
		LEFT JOIN claim_template_versions v ON v.id = t.published_version_id
		ORDER BY
			CASE COALESCE(t.source_type, ?) WHEN ? THEN 0 ELSE 1 END,
			t.updated_at DESC,
			t.id DESC
	`,
		pageTemplateManual,
		templateSourceUploaded,
		templateStatusActive,
		templateSourceUploaded,
		templateSourceBuiltin,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		record, err := scanClaimTemplate(rows.Scan)
		if err != nil {
			return nil, err
		}
		if err := hydrateClaimTemplateRecord(ctx, db, &record); err != nil {
			return nil, err
		}
		items = append(items, serializeClaimTemplateRecord(record))
	}
	return items, rows.Err()
}

func getClaimTemplateByID(ctx context.Context, db *sql.DB, id int) (claimTemplateRecord, bool, error) {
	record, err := scanClaimTemplate(db.QueryRowContext(ctx, `
		SELECT
			t.id,
			COALESCE(t.template_key, ''),
			COALESCE(t.name, ''),
			COALESCE(t.description, ''),
			COALESCE(t.template_type, ?),
			COALESCE(t.source_type, ?),
			COALESCE(t.status, ?),
			COALESCE(t.published_version_id, 0),
			t.created_at,
			t.updated_at,
			COALESCE(vc.version_count, 0),
			COALESCE(v.id, 0),
			COALESCE(v.version_no, 0),
			COALESCE(v.entry_html, ''),
			COALESCE(v.preview_image_path, ''),
			COALESCE(v.status, '')
		FROM claim_templates t
		LEFT JOIN (
			SELECT template_id, COUNT(*) AS version_count
			FROM claim_template_versions
			GROUP BY template_id
		) vc ON vc.template_id = t.id
		LEFT JOIN claim_template_versions v ON v.id = t.published_version_id
		WHERE t.id = ?
		LIMIT 1
	`,
		pageTemplateManual,
		templateSourceUploaded,
		templateStatusActive,
		id,
	).Scan)
	if err == sql.ErrNoRows {
		return claimTemplateRecord{}, false, nil
	}
	if err != nil {
		return claimTemplateRecord{}, false, err
	}
	if err := hydrateClaimTemplateRecord(ctx, db, &record); err != nil {
		return claimTemplateRecord{}, false, err
	}
	return record, true, nil
}

func hydrateClaimTemplateRecord(ctx context.Context, db *sql.DB, record *claimTemplateRecord) error {
	if record == nil || record.ID < 1 {
		return nil
	}
	latestVersion, foundLatestVersion, err := loadLatestClaimTemplateVersion(ctx, db, record.ID, "")
	if err != nil {
		return err
	}
	if foundLatestVersion {
		record.LatestVersion = latestVersion
	}

	latestDraftVersion, foundLatestDraftVersion, err := loadLatestClaimTemplateVersion(ctx, db, record.ID, templateVersionStatusDraft)
	if err != nil {
		return err
	}
	if foundLatestDraftVersion {
		record.LatestDraftVersion = latestDraftVersion
	}

	usageSummary, err := loadClaimTemplateUsageSummary(ctx, db, record.ID)
	if err != nil {
		return err
	}
	record.UsageSummary = usageSummary
	record.CanDelete, record.DeleteBlockReason = buildClaimTemplateDeletePolicy(*record)
	return nil
}

func loadLatestClaimTemplateVersion(ctx context.Context, db *sql.DB, templateID int, status string) (claimTemplateVersionRecord, bool, error) {
	query := `
		SELECT
			v.id,
			v.template_id,
			v.version_no,
			COALESCE(v.manifest_json, ''),
			COALESCE(v.storage_dir, ''),
			COALESCE(v.entry_html, ''),
			COALESCE(v.preview_image_path, ''),
			COALESCE(v.validation_report_json, ''),
			COALESCE(v.status, ?),
			COALESCE(v.checksum, ''),
			v.created_at,
			v.updated_at,
			COALESCE(t.template_key, ''),
			COALESCE(t.name, ''),
			COALESCE(t.description, ''),
			COALESCE(t.template_type, ?),
			COALESCE(t.source_type, ?)
		FROM claim_template_versions v
		INNER JOIN claim_templates t ON t.id = v.template_id
		WHERE v.template_id = ?
	`
	args := []interface{}{
		templateVersionStatusDraft,
		pageTemplateManual,
		templateSourceUploaded,
		templateID,
	}
	if rawStatus := strings.TrimSpace(status); rawStatus != "" {
		query += " AND COALESCE(v.status, '') = ?"
		args = append(args, normalizeClaimTemplateVersionStatus(rawStatus))
	}
	query += " ORDER BY v.version_no DESC, v.id DESC LIMIT 1"

	record, err := scanClaimTemplateVersion(db.QueryRowContext(ctx, query, args...).Scan)
	if err == sql.ErrNoRows {
		return claimTemplateVersionRecord{}, false, nil
	}
	if err != nil {
		return claimTemplateVersionRecord{}, false, err
	}
	return record, true, nil
}

func loadClaimTemplateUsageSummary(ctx context.Context, db *sql.DB, templateID int) (claimTemplateUsageSummary, error) {
	var summary claimTemplateUsageSummary
	err := db.QueryRowContext(ctx, `
		SELECT
			(
				SELECT COUNT(*)
				FROM activities a
				INNER JOIN claim_template_versions v1 ON v1.id = a.default_template_version_id
				WHERE v1.template_id = ? AND a.status != 'archived'
			) AS activity_ref_count,
			(
				SELECT COUNT(*)
				FROM generated_links l
				INNER JOIN claim_template_versions v2 ON v2.id = l.template_version_id
				WHERE v2.template_id = ? AND COALESCE(l.is_deleted, 0) = 0
			) AS link_ref_count
	`,
		templateID,
		templateID,
	).Scan(&summary.ActivityRefCount, &summary.LinkRefCount)
	return summary, err
}

func buildClaimTemplateDeletePolicy(record claimTemplateRecord) (bool, string) {
	if record.SourceType == templateSourceBuiltin {
		return false, "系统内置模板不支持删除"
	}
	if record.UsageSummary.ActivityRefCount > 0 || record.UsageSummary.LinkRefCount > 0 {
		reasons := make([]string, 0, 2)
		if record.UsageSummary.ActivityRefCount > 0 {
			reasons = append(reasons, fmt.Sprintf("%d 个活动", record.UsageSummary.ActivityRefCount))
		}
		if record.UsageSummary.LinkRefCount > 0 {
			reasons = append(reasons, fmt.Sprintf("%d 条链接", record.UsageSummary.LinkRefCount))
		}
		return false, fmt.Sprintf("当前模板仍被%s引用，请先解除引用后再删除", strings.Join(reasons, "、"))
	}
	return true, ""
}

func deleteClaimTemplate(ctx context.Context, db *sql.DB, record claimTemplateRecord) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// 安全清理：解除活动和链接对该模板版本的引用
	if _, err := tx.ExecContext(ctx, `
		UPDATE activities a
		INNER JOIN claim_template_versions v ON v.id = a.default_template_version_id
		SET a.default_template_version_id = NULL
		WHERE v.template_id = ?
	`, record.ID); err != nil {
		return fmt.Errorf("解除活动引用失败: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE generated_links l
		INNER JOIN claim_template_versions v ON v.id = l.template_version_id
		SET l.template_version_id = NULL
		WHERE v.template_id = ?
	`, record.ID); err != nil {
		return fmt.Errorf("解除链接引用失败: %w", err)
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM claim_template_versions WHERE template_id = ?`, record.ID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `DELETE FROM claim_templates WHERE id = ?`, record.ID)
	if err != nil {
		return err
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected < 1 {
		return sql.ErrNoRows
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if err := removeClaimTemplateStorageDir(record.ID); err != nil {
		fmt.Printf("template storage cleanup failed for template %d: %v\n", record.ID, err)
	}
	return nil
}

func removeClaimTemplateStorageDir(templateID int) error {
	if templateID < 1 {
		return nil
	}
	rootAbs, err := filepath.Abs(templateStorageRoot)
	if err != nil {
		return err
	}
	targetAbs, err := filepath.Abs(filepath.Join(templateStorageRoot, strconv.Itoa(templateID)))
	if err != nil {
		return err
	}
	rel, err := filepath.Rel(rootAbs, targetAbs)
	if err != nil {
		return err
	}
	if rel == "." || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("invalid template storage path")
	}
	if err := os.RemoveAll(targetAbs); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

func loadClaimTemplateVersions(ctx context.Context, db *sql.DB, templateID int) ([]claimTemplateVersionRecord, error) {
	rows, err := db.QueryContext(ctx, `
		SELECT
			v.id,
			v.template_id,
			v.version_no,
			COALESCE(v.manifest_json, ''),
			COALESCE(v.storage_dir, ''),
			COALESCE(v.entry_html, ''),
			COALESCE(v.preview_image_path, ''),
			COALESCE(v.validation_report_json, ''),
			COALESCE(v.status, ?),
			COALESCE(v.checksum, ''),
			v.created_at,
			v.updated_at,
			COALESCE(t.template_key, ''),
			COALESCE(t.name, ''),
			COALESCE(t.description, ''),
			COALESCE(t.template_type, ?),
			COALESCE(t.source_type, ?)
		FROM claim_template_versions v
		INNER JOIN claim_templates t ON t.id = v.template_id
		WHERE v.template_id = ?
		ORDER BY v.version_no DESC, v.id DESC
	`,
		templateVersionStatusDraft,
		pageTemplateManual,
		templateSourceUploaded,
		templateID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	versions := make([]claimTemplateVersionRecord, 0)
	for rows.Next() {
		record, err := scanClaimTemplateVersion(rows.Scan)
		if err != nil {
			return nil, err
		}
		versions = append(versions, record)
	}
	return versions, rows.Err()
}

func getClaimTemplateVersionByID(ctx context.Context, queryer interface {
	QueryRowContext(context.Context, string, ...interface{}) *sql.Row
}, versionID int) (claimTemplateVersionRecord, bool, error) {
	record, err := scanClaimTemplateVersion(queryer.QueryRowContext(ctx, `
		SELECT
			v.id,
			v.template_id,
			v.version_no,
			COALESCE(v.manifest_json, ''),
			COALESCE(v.storage_dir, ''),
			COALESCE(v.entry_html, ''),
			COALESCE(v.preview_image_path, ''),
			COALESCE(v.validation_report_json, ''),
			COALESCE(v.status, ?),
			COALESCE(v.checksum, ''),
			v.created_at,
			v.updated_at,
			COALESCE(t.template_key, ''),
			COALESCE(t.name, ''),
			COALESCE(t.description, ''),
			COALESCE(t.template_type, ?),
			COALESCE(t.source_type, ?)
		FROM claim_template_versions v
		INNER JOIN claim_templates t ON t.id = v.template_id
		WHERE v.id = ?
		LIMIT 1
	`,
		templateVersionStatusDraft,
		pageTemplateManual,
		templateSourceUploaded,
		versionID,
	).Scan)
	if err == sql.ErrNoRows {
		return claimTemplateVersionRecord{}, false, nil
	}
	if err != nil {
		return claimTemplateVersionRecord{}, false, err
	}
	return record, true, nil
}

func resolvePublishedTemplateSelection(ctx context.Context, db *sql.DB, versionID int, fallbackType string) (templateSummary, error) {
	if versionID > 0 {
		record, found, err := getClaimTemplateVersionByID(ctx, db, versionID)
		if err != nil {
			return templateSummary{}, err
		}
		if !found {
			return templateSummary{}, fmt.Errorf("所选模板版本不存在")
		}
		if normalizeClaimTemplateVersionStatus(record.Status) != templateVersionStatusPublished {
			return templateSummary{}, fmt.Errorf("所选模板版本尚未发布")
		}
		return buildTemplateSummary(record), nil
	}

	templateType, ok := validateRequestedPageTemplate(fallbackType)
	if !ok {
		templateType = defaultLinkPageTemplate
	}
	record, found, err := getPublishedBuiltinTemplateByType(ctx, db, templateType)
	if err != nil {
		return templateSummary{}, err
	}
	if !found {
		return templateSummary{}, fmt.Errorf("未找到可用的内置模板")
	}
	return buildTemplateSummary(record), nil
}

func getPublishedBuiltinTemplateByType(ctx context.Context, db *sql.DB, templateType string) (claimTemplateVersionRecord, bool, error) {
	record, err := scanClaimTemplateVersion(db.QueryRowContext(ctx, `
		SELECT
			v.id,
			v.template_id,
			v.version_no,
			COALESCE(v.manifest_json, ''),
			COALESCE(v.storage_dir, ''),
			COALESCE(v.entry_html, ''),
			COALESCE(v.preview_image_path, ''),
			COALESCE(v.validation_report_json, ''),
			COALESCE(v.status, ?),
			COALESCE(v.checksum, ''),
			v.created_at,
			v.updated_at,
			COALESCE(t.template_key, ''),
			COALESCE(t.name, ''),
			COALESCE(t.description, ''),
			COALESCE(t.template_type, ?),
			COALESCE(t.source_type, ?)
		FROM claim_templates t
		INNER JOIN claim_template_versions v ON v.id = t.published_version_id
		WHERE COALESCE(t.template_type, '') = ?
		  AND COALESCE(t.source_type, '') = ?
		  AND COALESCE(v.status, '') = ?
		ORDER BY t.id ASC
		LIMIT 1
	`,
		templateVersionStatusDraft,
		pageTemplateManual,
		templateSourceUploaded,
		templateType,
		templateSourceBuiltin,
		templateVersionStatusPublished,
	).Scan)
	if err == sql.ErrNoRows {
		return claimTemplateVersionRecord{}, false, nil
	}
	if err != nil {
		return claimTemplateVersionRecord{}, false, err
	}
	return record, true, nil
}

func saveUploadedTemplatePackage(ctx context.Context, db *sql.DB, pkg parsedTemplatePackage) (claimTemplateRecord, claimTemplateVersionRecord, error) {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板上传事务初始化失败")
	}
	defer tx.Rollback()

	var templateID int
	var sourceType string
	err = tx.QueryRowContext(ctx,
		`SELECT id, COALESCE(source_type, ?) FROM claim_templates WHERE template_key = ? LIMIT 1`,
		templateSourceUploaded,
		pkg.Manifest.TemplateKey,
	).Scan(&templateID, &sourceType)
	if err != nil && err != sql.ErrNoRows {
		return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板上传失败")
	}
	if err == nil && sourceType == templateSourceBuiltin {
		return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("当前模板 key 已被系统内置模板占用，请更换 template_key")
	}

	if templateID < 1 {
		result, err := tx.ExecContext(ctx, `
			INSERT INTO claim_templates
				(template_key, name, description, template_type, source_type, status)
			VALUES (?, ?, ?, ?, ?, ?)
		`,
			pkg.Manifest.TemplateKey,
			pkg.Manifest.Name,
			pkg.Manifest.Description,
			pkg.Manifest.TemplateType,
			templateSourceUploaded,
			templateStatusActive,
		)
		if err != nil {
			return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板保存失败")
		}
		insertID, _ := result.LastInsertId()
		templateID = int(insertID)
	} else {
		if _, err := tx.ExecContext(ctx, `
			UPDATE claim_templates
			SET name = ?, description = ?, template_type = ?, status = ?
			WHERE id = ?
		`,
			pkg.Manifest.Name,
			pkg.Manifest.Description,
			pkg.Manifest.TemplateType,
			templateStatusActive,
			templateID,
		); err != nil {
			return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板更新失败")
		}
	}

	var maxVersionNo int
	if err := tx.QueryRowContext(ctx, `SELECT COALESCE(MAX(version_no), 0) FROM claim_template_versions WHERE template_id = ?`, templateID).Scan(&maxVersionNo); err != nil {
		return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板版本号生成失败")
	}
	versionNo := maxVersionNo + 1

	manifestJSONBytes, _ := json.Marshal(pkg.Manifest)
	validationJSONBytes, _ := json.Marshal(pkg.Validation)

	result, err := tx.ExecContext(ctx, `
		INSERT INTO claim_template_versions
			(template_id, version_no, manifest_json, storage_dir, entry_html, preview_image_path, validation_report_json, status, checksum)
		VALUES (?, ?, ?, '', ?, ?, ?, ?, ?)
	`,
		templateID,
		versionNo,
		string(manifestJSONBytes),
		pkg.Manifest.EntryHTML,
		pkg.Manifest.PreviewImage,
		string(validationJSONBytes),
		templateVersionStatusDraft,
		pkg.Checksum,
	)
	if err != nil {
		return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板版本保存失败")
	}
	versionID64, _ := result.LastInsertId()
	versionID := int(versionID64)

	storageDir := templateVersionStorageDir(templateID, versionNo, versionID)
	if err := os.MkdirAll(storageDir, 0755); err != nil {
		return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板存储目录创建失败")
	}

	for relativePath, content := range pkg.Files {
		fullPath := filepath.Join(storageDir, filepath.FromSlash(relativePath))
		if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
			return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板资源目录创建失败")
		}
		if err := os.WriteFile(fullPath, content, 0644); err != nil {
			return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板资源写入失败")
		}
	}

	if _, err := tx.ExecContext(ctx, `
		UPDATE claim_template_versions
		SET storage_dir = ?, preview_image_path = ?
		WHERE id = ?
	`,
		storageDir,
		strings.TrimSpace(pkg.Manifest.PreviewImage),
		versionID,
	); err != nil {
		return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板版本存储信息更新失败")
	}

	if err := tx.Commit(); err != nil {
		return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板上传提交失败")
	}

	templateRecord, _, err := getClaimTemplateByID(ctx, db, templateID)
	if err != nil {
		return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板详情读取失败")
	}
	versionRecord, _, err := getClaimTemplateVersionByID(ctx, db, versionID)
	if err != nil {
		return claimTemplateRecord{}, claimTemplateVersionRecord{}, fmt.Errorf("模板版本读取失败")
	}
	return templateRecord, versionRecord, nil
}

func parseTemplatePackage(payload []byte) (parsedTemplatePackage, error) {
	reader, err := zip.NewReader(bytes.NewReader(payload), int64(len(payload)))
	if err != nil {
		return parsedTemplatePackage{}, fmt.Errorf("ZIP 模板包解析失败")
	}

	files := make(map[string][]byte, len(reader.File))

	for _, file := range reader.File {
		normalizedName, err := normalizeTemplateArchivePath(file.Name)
		if err != nil {
			return parsedTemplatePackage{}, fmt.Errorf("模板包中存在非法路径：%s", file.Name)
		}
		if normalizedName == "" || file.FileInfo().IsDir() {
			continue
		}
		if templateScriptFileRegex.MatchString(normalizedName) {
			return parsedTemplatePackage{}, fmt.Errorf("%s", templateValidationNoExternalJS)
		}
		content, err := readZipFile(file)
		if err != nil {
			return parsedTemplatePackage{}, fmt.Errorf("模板包资源读取失败")
		}
		files[normalizedName] = content
	}
	return parseTemplatePackageFileMap(files, payload)
}

func parseTemplatePackageFromMultipartFiles(fileHeaders []*multipart.FileHeader, paths []string) (parsedTemplatePackage, error) {
	files := make(map[string][]byte, len(fileHeaders))
	totalSize := 0
	for index, header := range fileHeaders {
		if header == nil {
			continue
		}
		relativePath := strings.TrimSpace(header.Filename)
		if index < len(paths) && strings.TrimSpace(paths[index]) != "" {
			relativePath = strings.TrimSpace(paths[index])
		}
		normalizedName, err := normalizeTemplateArchivePath(relativePath)
		if err != nil {
			return parsedTemplatePackage{}, fmt.Errorf("模板目录中存在非法路径：%s", relativePath)
		}
		if normalizedName == "" {
			continue
		}
		if templateScriptFileRegex.MatchString(normalizedName) {
			return parsedTemplatePackage{}, fmt.Errorf("%s", templateValidationNoExternalJS)
		}

		file, err := header.Open()
		if err != nil {
			return parsedTemplatePackage{}, fmt.Errorf("模板目录资源读取失败")
		}
		content, readErr := io.ReadAll(io.LimitReader(file, templateDefaultMaxUploadBytes+1))
		_ = file.Close()
		if readErr != nil {
			return parsedTemplatePackage{}, fmt.Errorf("模板目录资源读取失败")
		}
		if len(content) == 0 {
			continue
		}
		totalSize += len(content)
		if totalSize > templateDefaultMaxUploadBytes {
			return parsedTemplatePackage{}, fmt.Errorf("模板包不能超过 8MB")
		}
		files[normalizedName] = content
	}
	if len(files) == 0 {
		return parsedTemplatePackage{}, fmt.Errorf("模板目录中没有可上传的文件")
	}
	return parseTemplatePackageFileMap(files, nil)
}

func parseTemplatePackageFileMap(rawFiles map[string][]byte, originalPayload []byte) (parsedTemplatePackage, error) {
	files := normalizeTemplatePackageFileMap(rawFiles)
	manifestBytes := files[templateManifestFileName]
	if len(manifestBytes) == 0 {
		return parsedTemplatePackage{}, fmt.Errorf("模板包缺少 manifest.json")
	}

	var manifest claimTemplateManifest
	if err := json.Unmarshal(manifestBytes, &manifest); err != nil {
		return parsedTemplatePackage{}, fmt.Errorf("manifest.json 解析失败")
	}

	manifest.TemplateKey = strings.TrimSpace(strings.ToLower(manifest.TemplateKey))
	manifest.Name = strings.TrimSpace(manifest.Name)
	manifest.Description = strings.TrimSpace(manifest.Description)
	manifest.TemplateType = normalizePageTemplate(manifest.TemplateType)
	manifest.RuntimeMode = strings.TrimSpace(strings.ToLower(manifest.RuntimeMode))
	manifest.EntryHTML = normalizeTemplateEntryHTML(manifest.EntryHTML)
	manifest.Author = strings.TrimSpace(manifest.Author)
	manifest.PreviewImage = normalizeTemplateAssetPath(manifest.PreviewImage)

	if !templateKeyPattern.MatchString(manifest.TemplateKey) {
		return parsedTemplatePackage{}, fmt.Errorf("manifest.json 中的 template_key 不合法")
	}
	if manifest.Name == "" {
		return parsedTemplatePackage{}, fmt.Errorf("manifest.json 中的 name 不能为空")
	}
	if _, ok := validateRequestedPageTemplate(manifest.TemplateType); !ok {
		return parsedTemplatePackage{}, fmt.Errorf("manifest.json 中的 template_type 无效")
	}
	if manifest.RuntimeMode == "" {
		manifest.RuntimeMode = templateRuntimeModeStandard
	}
	if manifest.RuntimeMode != templateRuntimeModeStandard {
		return parsedTemplatePackage{}, fmt.Errorf("当前仅支持 standard 运行时模板")
	}
	if manifest.EntryHTML == "" {
		manifest.EntryHTML = templateDefaultEntryHTML
	}
	if manifest.SupportedRuntimeVersion == 0 {
		manifest.SupportedRuntimeVersion = templateRuntimeVersion
	}
	if manifest.SupportedRuntimeVersion != templateRuntimeVersion {
		return parsedTemplatePackage{}, fmt.Errorf("当前仅支持运行时版本 1")
	}

	entryHTMLBytes := files[manifest.EntryHTML]
	if len(entryHTMLBytes) == 0 {
		return parsedTemplatePackage{}, fmt.Errorf("模板包缺少入口文件 %s", manifest.EntryHTML)
	}
	if manifest.PreviewImage != "" {
		if _, ok := files[manifest.PreviewImage]; !ok {
			return parsedTemplatePackage{}, fmt.Errorf("manifest.json 中声明的 preview_image 不存在")
		}
	}

	htmlText := string(entryHTMLBytes)
	validation := validateUploadedTemplateHTML(htmlText)
	if len(validation.Errors) > 0 {
		return parsedTemplatePackage{}, fmt.Errorf("模板校验失败：%s", strings.Join(validation.Errors, "；"))
	}

	checksum := buildTemplatePackageChecksum(originalPayload, files)
	return parsedTemplatePackage{
		Manifest:         manifest,
		EntryHTMLContent: htmlText,
		Files:            files,
		Validation:       validation,
		Checksum:         checksum,
	}, nil
}

func normalizeTemplatePackageFileMap(rawFiles map[string][]byte) map[string][]byte {
	normalized := make(map[string][]byte, len(rawFiles))
	for path, content := range rawFiles {
		cleanPath := normalizeTemplateAssetPath(path)
		if cleanPath == "" {
			continue
		}
		normalized[cleanPath] = content
	}
	if len(normalized) == 0 {
		return normalized
	}
	if _, exists := normalized[templateManifestFileName]; exists {
		return normalized
	}

	rootPrefix, ok := detectSingleTemplateRoot(normalized)
	if !ok {
		return normalized
	}

	flattened := make(map[string][]byte, len(normalized))
	rootPrefix = rootPrefix + "/"
	for path, content := range normalized {
		flattenedPath := strings.TrimPrefix(path, rootPrefix)
		if flattenedPath == path {
			flattened[path] = content
			continue
		}
		flattened[flattenedPath] = content
	}
	if _, exists := flattened[templateManifestFileName]; exists {
		return flattened
	}
	return normalized
}

func detectSingleTemplateRoot(files map[string][]byte) (string, bool) {
	rootPrefix := ""
	for path := range files {
		segments := strings.Split(path, "/")
		if len(segments) < 2 {
			return "", false
		}
		if rootPrefix == "" {
			rootPrefix = segments[0]
			continue
		}
		if rootPrefix != segments[0] {
			return "", false
		}
	}
	return rootPrefix, rootPrefix != ""
}

func buildTemplatePackageChecksum(originalPayload []byte, files map[string][]byte) string {
	if len(originalPayload) > 0 {
		sum := sha256.Sum256(originalPayload)
		return hex.EncodeToString(sum[:])
	}
	keys := make([]string, 0, len(files))
	for path := range files {
		keys = append(keys, path)
	}
	sort.Strings(keys)
	hasher := sha256.New()
	for _, path := range keys {
		_, _ = hasher.Write([]byte(path))
		_, _ = hasher.Write([]byte{0})
		_, _ = hasher.Write(files[path])
		_, _ = hasher.Write([]byte{0})
	}
	return hex.EncodeToString(hasher.Sum(nil))
}

func validateUploadedTemplateHTML(htmlText string) templateValidationReport {
	report := templateValidationReport{
		Errors:   []string{},
		Warnings: []string{},
		Slots:    []string{},
	}
	lowerText := strings.ToLower(htmlText)
	if templateInlineScriptRegex.MatchString(lowerText) || templateInlineHandlerRegex.MatchString(lowerText) {
		report.Errors = append(report.Errors, templateValidationNoExternalJS)
	}
	if templateExternalResourceRegex.MatchString(lowerText) || templateImportRegex.MatchString(lowerText) {
		report.Errors = append(report.Errors, "模板中不允许引用外部资源")
	}
	requiredChecks := map[string]*regexp.Regexp{
		"page-title":       regexp.MustCompile(`(?i)data-sca-text\s*=\s*["']page-title["']`),
		"page-subtitle":    regexp.MustCompile(`(?i)data-sca-text\s*=\s*["']page-subtitle["']`),
		"interactive-root": regexp.MustCompile(`(?i)data-sca-slot\s*=\s*["']interactive-root["']`),
		"status-root":      regexp.MustCompile(`(?i)data-sca-slot\s*=\s*["']status-root["']`),
	}
	for slot, matcher := range requiredChecks {
		if matcher.MatchString(htmlText) {
			report.Slots = append(report.Slots, slot)
			continue
		}
		report.Errors = append(report.Errors, fmt.Sprintf("缺少必填插槽：%s", slot))
	}
	sort.Strings(report.Slots)
	return report
}

func buildTemplateRuntimeData(ctx context.Context, db *sql.DB, cfg *config.Config, hash string) (templateRuntimePayload, error) {
	link, found, err := getLinkByHash(ctx, db, hash, false)
	if err != nil {
		return templateRuntimePayload{}, fmt.Errorf("链接校验失败")
	}
	if !found {
		return templateRuntimePayload{}, fmt.Errorf("链接不存在")
	}

	active, statusCode, statusLabel, effectiveCount, remaining := resolveLinkStatus(
		time.Now(),
		link.Expiration,
		link.SubmissionCount,
		link.MaxSubmissions,
		link.IsUsed,
		link.IsPaused,
	)
	if !active {
		return templateRuntimePayload{}, fmt.Errorf("%s", linkSubmitErrorMessage(statusCode, link))
	}

	activityActive, activityStatusCode, activityStatusLabel := resolveActivityAvailability(time.Now(), link.Activity)
	if !activityActive {
		return templateRuntimePayload{}, fmt.Errorf("%s", activityAccessErrorMessage(activityStatusCode, link.Activity))
	}

	moduleEnabled, moduleKey, err := isActivityModuleEnabled(ctx, db, link.Activity.ID, link.PageTemplate)
	if err != nil {
		return templateRuntimePayload{}, fmt.Errorf("活动模块校验失败")
	}
	if !moduleEnabled {
		return templateRuntimePayload{}, fmt.Errorf("%s", activityModuleAccessMessage(moduleKey))
	}

	form, err := ensureActivityForm(ctx, db, link.Activity)
	if err != nil {
		return templateRuntimePayload{}, fmt.Errorf("活动表单加载失败")
	}

	templateInfo := map[string]interface{}{
		"template_id":          0,
		"template_version_id":  0,
		"template_key":         "",
		"template_name":        pageTemplateLabel(link.PageTemplate),
		"template_type":        normalizePageTemplate(link.PageTemplate),
		"template_type_label":  pageTemplateLabel(link.PageTemplate),
		"template_source_type": templateSourceBuiltin,
	}
	if link.TemplateVersion.ID > 0 {
		summary := buildTemplateSummary(link.TemplateVersion)
		templateInfo = map[string]interface{}{
			"template_id":          summary.ID,
			"template_version_id":  summary.VersionID,
			"template_key":         summary.TemplateKey,
			"template_name":        summary.Name,
			"template_type":        summary.Type,
			"template_type_label":  pageTemplateLabel(summary.Type),
			"template_source_type": summary.SourceType,
		}
	}

	lotteryPayload := map[string]interface{}{
		"enabled": normalizePageTemplate(link.PageTemplate) == pageTemplateLottery,
		"prizes":  []map[string]interface{}{},
	}
	if normalizePageTemplate(link.PageTemplate) == pageTemplateLottery {
		prizes, err := loadLotteryPrizes(ctx, db, true, false, false)
		if err == nil {
			lotteryPayload["prizes"] = serializeLotteryPrizes(prizes)
		}
		if pendingDraw, pendingFound, pendingErr := getPendingLotteryDrawByLinkID(ctx, db, link.ID, false); pendingErr == nil && pendingFound {
			lotteryPayload["pending_draw"] = serializeLotteryDrawPublic(pendingDraw)
		}
	}

	return templateRuntimePayload{
		Link:     serializeLinkRecord(publicFrontendBaseURL(&http.Request{Host: ""}, cfg), "", "", time.Now(), link, nil, cfg != nil && strings.TrimSpace(cfg.Security.FrontendBaseURL) != ""),
		Activity: serializeActivitySummary(time.Now(), link.Activity),
		Template: templateInfo,
		Form:     serializeActivityForm(form),
		Lottery:  lotteryPayload,
		Benefits: map[string]interface{}{
			"enabled": normalizePageTemplate(link.PageTemplate) == pageTemplateBenefits,
		},
		WeakCheck: map[string]interface{}{
			"enabled": normalizePageTemplate(link.PageTemplate) == pageTemplateWeakCheck,
		},
		Submit: map[string]interface{}{
			"token_url":         "/api/token",
			"submit_url":        "/api/submit",
			"secure_config_url": "/api/secure/config",
			"lottery_draw_url":  "/api/lottery/draw",
		},
		Status: map[string]interface{}{
			"ok":                    true,
			"status_code":           statusCode,
			"status_label":          statusLabel,
			"activity_status_code":  activityStatusCode,
			"activity_status_label": activityStatusLabel,
			"submission_count":      effectiveCount,
			"remaining_submissions": remaining,
		},
	}, nil
}

func buildTemplateMockRuntimePayload(version claimTemplateVersionRecord) templateRuntimePayload {
	templateType := normalizePageTemplate(version.TemplateType)
	mockActivity := activityRecord{
		ID:                    1,
		ActivityKey:           "mock-activity",
		Title:                 "安全演练模板预览",
		Description:           "这是模板上传后的模拟预览数据，用于确认布局、排版和运行时挂载位置。",
		Status:                activityStatusPublished,
		PageTemplate:          templateType,
		DefaultExpireDays:     7,
		DefaultMaxSubmissions: 1,
	}
	mockLink := linkRecord{
		ID:             1,
		Hash:           "preview-link-hash",
		Expiration:     time.Now().Add(48 * time.Hour),
		MaxSubmissions: 1,
		PageTemplate:   templateType,
		Activity:       mockActivity,
	}
	mockForm := activityFormRecord{
		ID:          1,
		ActivityID:  1,
		Title:       "模板预览表单",
		Description: "运行时将根据活动配置自动挂载交互表单。",
		IsActive:    true,
		Fields:      defaultFormFieldsForTemplate(templateType),
	}
	return templateRuntimePayload{
		Link: map[string]interface{}{
			"hash":                  mockLink.Hash,
			"link":                  "/claim/preview-link-hash",
			"status":                "有效",
			"status_code":           linkStatusAvailable,
			"max_submissions":       1,
			"submission_count":      0,
			"remaining_submissions": 1,
		},
		Activity: serializeActivitySummary(time.Now(), mockActivity),
		Template: map[string]interface{}{
			"template_id":          version.TemplateID,
			"template_version_id":  version.ID,
			"template_key":         version.TemplateKey,
			"template_name":        version.TemplateName,
			"template_type":        templateType,
			"template_type_label":  pageTemplateLabel(templateType),
			"template_source_type": version.TemplateSourceType,
		},
		Form:    serializeActivityForm(mockForm),
		Lottery: map[string]interface{}{"enabled": templateType == pageTemplateLottery},
		Benefits: map[string]interface{}{
			"enabled": templateType == pageTemplateBenefits,
		},
		WeakCheck: map[string]interface{}{
			"enabled": templateType == pageTemplateWeakCheck,
		},
		Submit: map[string]interface{}{
			"token_url":         "/api/token",
			"submit_url":        "/api/submit",
			"secure_config_url": "/api/secure/config",
			"lottery_draw_url":  "/api/lottery/draw",
		},
		Status: map[string]interface{}{
			"ok":              true,
			"status_code":     linkStatusAvailable,
			"status_label":    "预览模式",
			"preview_mode":    true,
			"template_type":   templateType,
			"remaining_limit": 1,
		},
	}
}

func buildTemplatePreviewBootstrap(ctx context.Context, db *sql.DB, version claimTemplateVersionRecord, mode string, linkHash string) (map[string]interface{}, error) {
	bootstrap := map[string]interface{}{
		"templateType": version.TemplateType,
		"pageStage":    "claim",
	}
	if mode == templatePreviewModeRuntime {
		if strings.TrimSpace(linkHash) == "" {
			return nil, fmt.Errorf("真实运行时预览需要提供 link_hash")
		}
		bootstrap["linkHash"] = linkHash
		bootstrap["runtimeUrl"] = fmt.Sprintf("/api/templates/runtime?link_hash=%s", linkHash)
		return bootstrap, nil
	}

	bootstrap["previewMode"] = true
	bootstrap["runtimeData"] = buildTemplateMockRuntimePayload(version)
	return bootstrap, nil
}

func renderStoredTemplateHTML(version claimTemplateVersionRecord, assetBase string, bootstrap map[string]interface{}) (string, error) {
	if strings.TrimSpace(version.StorageDir) == "" {
		return "", fmt.Errorf("模板版本没有可渲染的资源目录")
	}
	entryPath := filepath.Join(version.StorageDir, filepath.FromSlash(normalizeTemplateEntryHTML(version.EntryHTML)))
	content, err := os.ReadFile(entryPath)
	if err != nil {
		return "", err
	}
	return injectTemplateRuntimeHTML(string(content), assetBase, bootstrap), nil
}

func renderBuiltinTemplatePreviewHTML(version claimTemplateVersionRecord, bootstrap map[string]interface{}) (string, error) {
	return injectTemplateRuntimeHTML(builtinTemplatePreviewShell(version), "/", bootstrap), nil
}

func builtinTemplatePreviewShell(version claimTemplateVersionRecord) string {
	templateName := strings.TrimSpace(version.TemplateName)
	if templateName == "" {
		templateName = pageTemplateLabel(version.TemplateType)
	}
	templateDescription := strings.TrimSpace(version.TemplateDescription)
	if templateDescription == "" {
		templateDescription = "这是系统内置模板的标准运行时预览，用于在不生成真实链接的情况下确认版式和交互挂载效果。"
	}
	typeLabel := pageTemplateLabel(version.TemplateType)
	return fmt.Sprintf(`<!DOCTYPE html>
<html lang="zh-CN">
<head>
  <meta charset="UTF-8">
  <meta name="viewport" content="width=device-width, initial-scale=1.0, viewport-fit=cover">
  <title>%s</title>
  <style>
    :root {
      --bg-base: #f4f6fb;
      --bg-accent: rgba(37, 99, 235, 0.08);
      --panel-bg: rgba(255, 255, 255, 0.9);
      --panel-border: rgba(148, 163, 184, 0.22);
      --text-main: #0f172a;
      --text-soft: #475569;
      --pill-bg: rgba(37, 99, 235, 0.1);
      --pill-text: #1d4ed8;
      --shadow-main: 0 28px 72px rgba(15, 23, 42, 0.12);
    }

    * { box-sizing: border-box; }

    body {
      margin: 0;
      min-height: 100vh;
      font-family: "PingFang SC", "Hiragino Sans GB", "Microsoft YaHei", sans-serif;
      color: var(--text-main);
      background:
        radial-gradient(circle at top left, rgba(59, 130, 246, 0.18), transparent 32%%),
        radial-gradient(circle at bottom right, rgba(14, 165, 233, 0.14), transparent 28%%),
        linear-gradient(180deg, #eff6ff 0%%, var(--bg-base) 48%%, #eef2ff 100%%);
    }

    .preview-shell {
      width: min(1180px, calc(100%% - 24px));
      margin: 0 auto;
      padding: 32px 0 56px;
      display: grid;
      gap: 22px;
    }

    .preview-hero {
      border-radius: 28px;
      border: 1px solid var(--panel-border);
      background:
        linear-gradient(180deg, rgba(255, 255, 255, 0.92), rgba(255, 255, 255, 0.82)),
        var(--panel-bg);
      box-shadow: var(--shadow-main);
      padding: 28px;
      display: grid;
      gap: 18px;
    }

    .preview-pill {
      display: inline-flex;
      width: fit-content;
      padding: 8px 14px;
      border-radius: 999px;
      background: var(--pill-bg);
      color: var(--pill-text);
      font-size: 13px;
      font-weight: 700;
      letter-spacing: 0.04em;
    }

    .preview-title {
      margin: 0;
      font-size: clamp(2rem, 4.5vw, 3.2rem);
      line-height: 1.08;
      letter-spacing: -0.04em;
    }

    .preview-subtitle {
      margin: 0;
      max-width: 780px;
      font-size: 15px;
      line-height: 1.9;
      color: var(--text-soft);
    }

    .preview-grid {
      display: grid;
      grid-template-columns: minmax(0, 1.35fr) minmax(320px, 0.85fr);
      gap: 22px;
      align-items: start;
    }

    .preview-panel {
      border-radius: 24px;
      border: 1px solid var(--panel-border);
      background: var(--panel-bg);
      box-shadow: 0 18px 48px rgba(15, 23, 42, 0.08);
      padding: 24px;
    }

    .preview-panel h2 {
      margin: 0;
      font-size: 1.08rem;
    }

    .preview-panel p {
      margin: 0;
      color: var(--text-soft);
      line-height: 1.8;
      font-size: 14px;
    }

    .preview-side {
      display: grid;
      gap: 16px;
    }

    .preview-meta {
      display: grid;
      gap: 10px;
    }

    .preview-meta-item {
      padding: 14px 16px;
      border-radius: 18px;
      background: rgba(248, 250, 252, 0.92);
      border: 1px solid rgba(226, 232, 240, 0.92);
    }

    .preview-meta-label {
      font-size: 12px;
      text-transform: uppercase;
      letter-spacing: 0.08em;
      color: #94a3b8;
      margin-bottom: 6px;
    }

    .preview-meta-value {
      font-size: 14px;
      color: var(--text-main);
      line-height: 1.75;
    }

    .preview-footer {
      font-size: 13px;
      color: #64748b;
      line-height: 1.8;
    }

    @media (max-width: 960px) {
      .preview-grid {
        grid-template-columns: 1fr;
      }
    }
  </style>
</head>
<body>
  <main class="preview-shell">
    <section class="preview-hero">
      <div class="preview-pill">系统内置模板 · %s · Mock 预览</div>
      <div class="preview-copy">
        <h1 class="preview-title" data-sca-text="page-title">%s</h1>
        <p class="preview-subtitle" data-sca-text="page-subtitle">%s</p>
      </div>
    </section>

    <section class="preview-grid">
      <div class="preview-panel">
        <div data-sca-slot="status-root"></div>
        <div data-sca-slot="interactive-root"></div>
      </div>

      <aside class="preview-side">
        <div class="preview-panel preview-meta">
          <h2>预览说明</h2>
          <div class="preview-meta-item">
            <div class="preview-meta-label">模板类型</div>
            <div class="preview-meta-value">%s</div>
          </div>
          <div class="preview-meta-item">
            <div class="preview-meta-label">使用方式</div>
            <div class="preview-meta-value">%s</div>
          </div>
          <div class="preview-meta-item">
            <div class="preview-meta-label">页面说明</div>
            <div class="preview-meta-value" data-sca-text="activity-description">%s</div>
          </div>
        </div>

        <div class="preview-panel">
          <h2>页脚提示</h2>
          <p class="preview-footer" data-sca-text="footer-note">页面交互与数据提交由系统统一运行时接管。</p>
        </div>
      </aside>
    </section>
  </main>
</body>
</html>`,
		html.EscapeString(templateName),
		html.EscapeString(typeLabel),
		html.EscapeString(templateName),
		html.EscapeString(templateDescription),
		html.EscapeString(typeLabel),
		html.EscapeString(templateName),
		html.EscapeString(templateDescription),
	)
}

func injectTemplateRuntimeHTML(rawHTML string, assetBase string, bootstrap map[string]interface{}) string {
	bootstrapJSON, _ := json.Marshal(bootstrap)
	baseTag := fmt.Sprintf(`<base href="%s">`, html.EscapeString(strings.TrimRight(assetBase, "/")+"/"))
	headInjection := strings.Join([]string{
		baseTag,
		`<script src="/static/js/runtime-config.js"></script>`,
		`<script src="/static/js/runtime-config.override.js"></script>`,
		`<script src="/static/js/secure-submit.js"></script>`,
		`<script src="/static/js/dynamic-form.js"></script>`,
	}, "\n")
	analyticsData := map[string]interface{}{
		"pageTemplate": strings.TrimSpace(fmt.Sprintf("%v", bootstrap["templateType"])),
		"pageStage":    "claim",
	}
	analyticsJSON, _ := json.Marshal(analyticsData)

	bodyInjection := strings.Join([]string{
		fmt.Sprintf(`<script>window.__SCA_TEMPLATE_BOOTSTRAP__ = %s; window.__CLIENT_ANALYTICS_PAGE__ = %s;</script>`, string(bootstrapJSON), string(analyticsJSON)),
		`<script src="/static/js/template-runtime.js"></script>`,
		`<script src="/static/js/client-analytics.js"></script>`,
	}, "\n")

	htmlText := rawHTML
	if strings.Contains(strings.ToLower(htmlText), "</head>") {
		htmlText = replaceCaseInsensitive(htmlText, "</head>", headInjection+"\n</head>")
	} else {
		htmlText = headInjection + "\n" + htmlText
	}
	if strings.Contains(strings.ToLower(htmlText), "</body>") {
		htmlText = replaceCaseInsensitive(htmlText, "</body>", bodyInjection+"\n</body>")
	} else {
		htmlText += "\n" + bodyInjection
	}
	return htmlText
}

func serveTemplateAsset(w http.ResponseWriter, r *http.Request, db *sql.DB, allowDraft bool) {
	versionID, err := parsePositiveIntStrict(muxPathVar(r, "version_id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	version, found, err := getClaimTemplateVersionByID(r.Context(), db, versionID)
	if err != nil || !found {
		http.NotFound(w, r)
		return
	}
	if !allowDraft && normalizeClaimTemplateVersionStatus(version.Status) != templateVersionStatusPublished {
		http.NotFound(w, r)
		return
	}
	if strings.TrimSpace(version.StorageDir) == "" {
		http.NotFound(w, r)
		return
	}

	assetPath := normalizeTemplateAssetPath(muxPathVar(r, "asset"))
	if assetPath == "" {
		http.NotFound(w, r)
		return
	}
	fullPath, ok := safeTemplateAssetPath(version.StorageDir, assetPath)
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, fullPath)
}

func scanClaimTemplate(scan func(dest ...interface{}) error) (claimTemplateRecord, error) {
	var record claimTemplateRecord
	if err := scan(
		&record.ID,
		&record.TemplateKey,
		&record.Name,
		&record.Description,
		&record.TemplateType,
		&record.SourceType,
		&record.Status,
		&record.PublishedVersionID,
		&record.CreatedAt,
		&record.UpdatedAt,
		&record.VersionCount,
		&record.PublishedVersion.ID,
		&record.PublishedVersion.VersionNo,
		&record.PublishedVersion.EntryHTML,
		&record.PublishedVersion.PreviewImagePath,
		&record.PublishedVersion.Status,
	); err != nil {
		return claimTemplateRecord{}, err
	}
	record.TemplateType = normalizePageTemplate(record.TemplateType)
	record.SourceType = normalizeClaimTemplateSourceType(record.SourceType)
	record.Status = normalizeClaimTemplateStatus(record.Status)
	record.PublishedVersion.TemplateID = record.ID
	record.PublishedVersion.TemplateKey = record.TemplateKey
	record.PublishedVersion.TemplateName = record.Name
	record.PublishedVersion.TemplateDescription = record.Description
	record.PublishedVersion.TemplateType = record.TemplateType
	record.PublishedVersion.TemplateSourceType = record.SourceType
	record.PublishedVersion.Status = normalizeClaimTemplateVersionStatus(record.PublishedVersion.Status)
	return record, nil
}

func scanClaimTemplateVersion(scan func(dest ...interface{}) error) (claimTemplateVersionRecord, error) {
	var record claimTemplateVersionRecord
	if err := scan(
		&record.ID,
		&record.TemplateID,
		&record.VersionNo,
		&record.ManifestJSON,
		&record.StorageDir,
		&record.EntryHTML,
		&record.PreviewImagePath,
		&record.ValidationReportJSON,
		&record.Status,
		&record.Checksum,
		&record.CreatedAt,
		&record.UpdatedAt,
		&record.TemplateKey,
		&record.TemplateName,
		&record.TemplateDescription,
		&record.TemplateType,
		&record.TemplateSourceType,
	); err != nil {
		return claimTemplateVersionRecord{}, err
	}
	record.TemplateType = normalizePageTemplate(record.TemplateType)
	record.TemplateSourceType = normalizeClaimTemplateSourceType(record.TemplateSourceType)
	record.Status = normalizeClaimTemplateVersionStatus(record.Status)
	record.EntryHTML = normalizeTemplateEntryHTML(record.EntryHTML)
	return record, nil
}

func serializeClaimTemplateRecord(record claimTemplateRecord) map[string]interface{} {
	payload := map[string]interface{}{
		"id":                   record.ID,
		"template_key":         record.TemplateKey,
		"name":                 record.Name,
		"description":          record.Description,
		"template_type":        record.TemplateType,
		"template_type_label":  pageTemplateLabel(record.TemplateType),
		"source_type":          record.SourceType,
		"source_type_label":    claimTemplateSourceLabel(record.SourceType),
		"status":               record.Status,
		"status_label":         claimTemplateStatusLabel(record.Status),
		"published_version_id": record.PublishedVersionID,
		"version_count":        record.VersionCount,
		"created_at":           formatOptionalTime(record.CreatedAt),
		"updated_at":           formatOptionalTime(record.UpdatedAt),
		"published_version":    nil,
		"latest_version":       nil,
		"latest_draft_version": nil,
		"usage_summary": map[string]interface{}{
			"activity_ref_count": record.UsageSummary.ActivityRefCount,
			"link_ref_count":     record.UsageSummary.LinkRefCount,
		},
		"can_delete":          record.CanDelete,
		"delete_block_reason": record.DeleteBlockReason,
	}
	if record.PublishedVersion.ID > 0 {
		payload["published_version"] = serializeClaimTemplateVersion(record.PublishedVersion)
	}
	if record.LatestVersion.ID > 0 {
		payload["latest_version"] = serializeClaimTemplateVersion(record.LatestVersion)
	}
	if record.LatestDraftVersion.ID > 0 {
		payload["latest_draft_version"] = serializeClaimTemplateVersion(record.LatestDraftVersion)
	}
	return payload
}

func serializeClaimTemplateVersion(record claimTemplateVersionRecord) map[string]interface{} {
	validationReport := map[string]interface{}{}
	if strings.TrimSpace(record.ValidationReportJSON) != "" {
		_ = json.Unmarshal([]byte(record.ValidationReportJSON), &validationReport)
	}
	return map[string]interface{}{
		"id":                    record.ID,
		"template_id":           record.TemplateID,
		"template_key":          record.TemplateKey,
		"template_name":         record.TemplateName,
		"template_description":  record.TemplateDescription,
		"template_type":         record.TemplateType,
		"template_type_label":   pageTemplateLabel(record.TemplateType),
		"template_source_type":  record.TemplateSourceType,
		"template_source_label": claimTemplateSourceLabel(record.TemplateSourceType),
		"version_no":            record.VersionNo,
		"entry_html":            record.EntryHTML,
		"preview_image_path":    record.PreviewImagePath,
		"status":                record.Status,
		"status_label":          claimTemplateVersionStatusLabel(record.Status),
		"checksum":              record.Checksum,
		"created_at":            formatOptionalTime(record.CreatedAt),
		"updated_at":            formatOptionalTime(record.UpdatedAt),
		"validation_report":     validationReport,
		"preview_url":           adminTemplatePreviewURL(record.TemplateID, record.ID, templatePreviewModeMock),
		"runtime_preview_url":   adminTemplatePreviewURL(record.TemplateID, record.ID, templatePreviewModeRuntime),
		"download_url":          fmt.Sprintf("/admin/templates/%d/versions/%d/download", record.TemplateID, record.ID),
	}
}

func serializeClaimTemplateVersions(records []claimTemplateVersionRecord) []map[string]interface{} {
	items := make([]map[string]interface{}, 0, len(records))
	for _, record := range records {
		items = append(items, serializeClaimTemplateVersion(record))
	}
	return items
}

func buildTemplateSummary(record claimTemplateVersionRecord) templateSummary {
	return templateSummary{
		ID:           record.TemplateID,
		VersionID:    record.ID,
		TemplateKey:  record.TemplateKey,
		Name:         record.TemplateName,
		Type:         record.TemplateType,
		SourceType:   record.TemplateSourceType,
		VersionNo:    record.VersionNo,
		Status:       record.Status,
		EntryHTML:    record.EntryHTML,
		PreviewImage: record.PreviewImagePath,
	}
}

func claimTemplateSourceLabel(value string) string {
	if normalizeClaimTemplateSourceType(value) == templateSourceBuiltin {
		return "系统内置"
	}
	return "上传模板"
}

func claimTemplateStatusLabel(value string) string {
	if normalizeClaimTemplateStatus(value) == templateStatusActive {
		return "可用"
	}
	return "已停用"
}

func claimTemplateVersionStatusLabel(value string) string {
	switch normalizeClaimTemplateVersionStatus(value) {
	case templateVersionStatusPublished:
		return "已发布"
	case templateVersionStatusArchived:
		return "已归档"
	default:
		return "草稿"
	}
}

func normalizeClaimTemplateSourceType(value string) string {
	if strings.EqualFold(strings.TrimSpace(value), templateSourceBuiltin) {
		return templateSourceBuiltin
	}
	return templateSourceUploaded
}

func normalizeClaimTemplateStatus(value string) string {
	if strings.TrimSpace(strings.ToLower(value)) == templateStatusActive {
		return templateStatusActive
	}
	return templateStatusActive
}

func normalizeClaimTemplateVersionStatus(value string) string {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case templateVersionStatusPublished:
		return templateVersionStatusPublished
	case templateVersionStatusArchived:
		return templateVersionStatusArchived
	default:
		return templateVersionStatusDraft
	}
}

func normalizeTemplatePreviewMode(value string) string {
	switch strings.TrimSpace(strings.ToLower(value)) {
	case templatePreviewModeRuntime:
		return templatePreviewModeRuntime
	default:
		return templatePreviewModeMock
	}
}

func normalizeTemplateEntryHTML(value string) string {
	normalized := normalizeTemplateAssetPath(value)
	if normalized == "" {
		return templateDefaultEntryHTML
	}
	return normalized
}

func normalizeTemplateAssetPath(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}
	trimmed = strings.ReplaceAll(trimmed, "\\", "/")
	trimmed = strings.TrimPrefix(trimmed, "/")
	return trimmed
}

func normalizeTemplateArchivePath(value string) (string, error) {
	trimmed := normalizeTemplateAssetPath(value)
	if trimmed == "" {
		return "", nil
	}
	cleaned := filepath.ToSlash(filepath.Clean(trimmed))
	if cleaned == "." || strings.HasPrefix(cleaned, "../") || cleaned == ".." || strings.Contains(cleaned, "/../") {
		return "", fmt.Errorf("invalid archive path")
	}
	return strings.TrimPrefix(cleaned, "./"), nil
}

func readZipFile(file *zip.File) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	return io.ReadAll(reader)
}

func templateVersionStorageDir(templateID, versionNo, versionID int) string {
	return filepath.Join(templateStorageRoot, strconv.Itoa(templateID), fmt.Sprintf("v%d-%d", versionNo, versionID))
}

func safeTemplateAssetPath(baseDir string, relativePath string) (string, bool) {
	if strings.TrimSpace(baseDir) == "" {
		return "", false
	}
	cleaned := normalizeTemplateAssetPath(relativePath)
	if cleaned == "" {
		return "", false
	}
	fullPath := filepath.Join(baseDir, filepath.FromSlash(cleaned))
	rel, err := filepath.Rel(baseDir, fullPath)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", false
	}
	return fullPath, true
}

func adminTemplatePreviewURL(templateID, versionID int, mode string) string {
	return fmt.Sprintf("/admin/templates/%d/versions/%d/preview?mode=%s", templateID, versionID, normalizeTemplatePreviewMode(mode))
}

func templatePreviewAssetBase(versionID int) string {
	return fmt.Sprintf("%s/%d", templateAssetPathAdminPrefix, versionID)
}

func replaceCaseInsensitive(source string, needle string, replacement string) string {
	lowerSource := strings.ToLower(source)
	lowerNeedle := strings.ToLower(needle)
	index := strings.Index(lowerSource, lowerNeedle)
	if index < 0 {
		return source
	}
	return source[:index] + replacement + source[index+len(needle):]
}

func parseTemplateAndVersionPath(w http.ResponseWriter, r *http.Request) (int, int, bool) {
	templateID, err := parsePositiveIntStrict(muxPathVar(r, "id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的模板ID")
		return 0, 0, false
	}
	versionID, err := parsePositiveIntStrict(muxPathVar(r, "version_id"))
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, "无效的模板版本ID")
		return 0, 0, false
	}
	return templateID, versionID, true
}

func muxPathVar(r *http.Request, key string) string {
	if r == nil {
		return ""
	}
	return mux.Vars(r)[key]
}
