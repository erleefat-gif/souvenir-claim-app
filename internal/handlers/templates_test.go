package handlers

import (
	"archive/zip"
	"bytes"
	"context"
	"strings"
	"testing"
)

func TestBuildTemplatePreviewBootstrapMockMode(t *testing.T) {
	version := claimTemplateVersionRecord{
		ID:                 11,
		TemplateID:         3,
		TemplateKey:        "builtin-lottery",
		TemplateName:       "内置抽奖页",
		TemplateType:       "lottery",
		TemplateSourceType: templateSourceBuiltin,
	}

	bootstrap, err := buildTemplatePreviewBootstrap(context.Background(), nil, version, templatePreviewModeMock, "")
	if err != nil {
		t.Fatalf("buildTemplatePreviewBootstrap returned error: %v", err)
	}

	if got := bootstrap["previewMode"]; got != true {
		t.Fatalf("unexpected previewMode: %#v", got)
	}

	runtimeData, ok := bootstrap["runtimeData"].(templateRuntimePayload)
	if !ok {
		t.Fatalf("runtimeData type mismatch: %T", bootstrap["runtimeData"])
	}
	status, ok := runtimeData.Status["preview_mode"].(bool)
	if !ok || !status {
		t.Fatalf("expected preview runtime status, got %#v", runtimeData.Status["preview_mode"])
	}
}

func TestRenderBuiltinTemplatePreviewHTMLIncludesRuntimeSlots(t *testing.T) {
	version := claimTemplateVersionRecord{
		ID:                  9,
		TemplateID:          2,
		TemplateKey:         "builtin-manual",
		TemplateName:        "内置手动选择页",
		TemplateDescription: "系统内置预览",
		TemplateType:        "manual",
		TemplateSourceType:  templateSourceBuiltin,
	}

	htmlText, err := renderBuiltinTemplatePreviewHTML(version, map[string]interface{}{
		"templateType": "manual",
		"previewMode":  true,
		"runtimeData":  buildTemplateMockRuntimePayload(version),
	})
	if err != nil {
		t.Fatalf("renderBuiltinTemplatePreviewHTML returned error: %v", err)
	}

	requiredSnippets := []string{
		`data-sca-slot="interactive-root"`,
		`data-sca-slot="status-root"`,
		`/static/js/template-runtime.js`,
		`window.__SCA_TEMPLATE_BOOTSTRAP__`,
		`系统内置模板`,
	}
	for _, snippet := range requiredSnippets {
		if !strings.Contains(htmlText, snippet) {
			t.Fatalf("expected preview html to contain %q", snippet)
		}
	}
}

func TestParseTemplatePackageSupportsSingleRootDirectoryZip(t *testing.T) {
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)

	files := map[string]string{
		"student-info-stats/manifest.json": `{
  "template_key": "student-info-stats",
  "name": "学生信息统计",
  "description": "测试模板",
  "template_type": "manual",
  "runtime_mode": "standard",
  "entry_html": "index.html",
  "supported_runtime_version": 1
}`,
		"student-info-stats/index.html": `<!DOCTYPE html>
<html lang="zh-CN">
<body>
  <h1 data-sca-text="page-title">标题</h1>
  <p data-sca-text="page-subtitle">副标题</p>
  <div data-sca-slot="interactive-root"></div>
  <div data-sca-slot="status-root"></div>
</body>
</html>`,
	}

	for path, content := range files {
		writer, err := archive.Create(path)
		if err != nil {
			t.Fatalf("create zip entry failed: %v", err)
		}
		if _, err := writer.Write([]byte(content)); err != nil {
			t.Fatalf("write zip entry failed: %v", err)
		}
	}

	if err := archive.Close(); err != nil {
		t.Fatalf("close zip writer failed: %v", err)
	}

	pkg, err := parseTemplatePackage(buffer.Bytes())
	if err != nil {
		t.Fatalf("parseTemplatePackage returned error: %v", err)
	}
	if pkg.Manifest.TemplateKey != "student-info-stats" {
		t.Fatalf("unexpected template key: %s", pkg.Manifest.TemplateKey)
	}
	if _, ok := pkg.Files["manifest.json"]; !ok {
		t.Fatalf("expected manifest.json to be normalized to archive root")
	}
	if _, ok := pkg.Files["index.html"]; !ok {
		t.Fatalf("expected index.html to be normalized to archive root")
	}
}

func TestNormalizeTemplatePackageFileMapFlattensSingleRoot(t *testing.T) {
	files := map[string][]byte{
		"student-info-stats/manifest.json": []byte(`{"template_key":"student-info-stats"}`),
		"student-info-stats/index.html":    []byte(`<div data-sca-slot="interactive-root"></div>`),
	}

	normalized := normalizeTemplatePackageFileMap(files)
	if _, ok := normalized["manifest.json"]; !ok {
		t.Fatalf("expected manifest.json to exist at root after normalization")
	}
	if _, ok := normalized["index.html"]; !ok {
		t.Fatalf("expected index.html to exist at root after normalization")
	}
}

func TestBuildClaimTemplateDeletePolicy(t *testing.T) {
	record := claimTemplateRecord{
		SourceType: templateSourceUploaded,
		UsageSummary: claimTemplateUsageSummary{
			ActivityRefCount: 0,
			LinkRefCount:     0,
		},
	}
	canDelete, reason := buildClaimTemplateDeletePolicy(record)
	if !canDelete || reason != "" {
		t.Fatalf("expected uploaded unreferenced template to be deletable, got canDelete=%v reason=%q", canDelete, reason)
	}

	record.SourceType = templateSourceBuiltin
	canDelete, reason = buildClaimTemplateDeletePolicy(record)
	if canDelete {
		t.Fatalf("expected builtin template to be blocked from deletion")
	}
	if !strings.Contains(reason, "内置模板") {
		t.Fatalf("expected builtin block reason, got %q", reason)
	}

	record.SourceType = templateSourceUploaded
	record.UsageSummary = claimTemplateUsageSummary{
		ActivityRefCount: 2,
		LinkRefCount:     5,
	}
	canDelete, reason = buildClaimTemplateDeletePolicy(record)
	if canDelete {
		t.Fatalf("expected referenced uploaded template to be blocked from deletion")
	}
	if !strings.Contains(reason, "2 个活动") || !strings.Contains(reason, "5 条链接") {
		t.Fatalf("expected usage counts in delete block reason, got %q", reason)
	}
}
