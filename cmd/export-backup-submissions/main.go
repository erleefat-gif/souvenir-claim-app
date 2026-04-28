package main

import (
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"souvenir-claim-app/internal/securedata"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

type sqlValue struct {
	Raw    string
	IsNull bool
}

type submissionRow struct {
	ID                   int
	Model                string
	Name                 string
	EmployeeID           string
	Phone                string
	Address              string
	IPAddress            string
	GeneratedLinkID      int
	PrizeID              string
	PrizeName            string
	LotteryDrawID        int
	CreatedAt            string
	LinkHash             string
	PageTemplate         string
	PageTemplateLabel    string
	LinkedUserID         int
	LinkedUsername       string
	LinkedUserEmail      string
	LinkedUserDepartment string
}

type generatedLink struct {
	ID           int
	UserID       int
	LinkHash     string
	PageTemplate string
}

type importedUser struct {
	ID         int
	Username   string
	Email      string
	Department string
}

func main() {
	var backupPath string
	var outputDir string

	flag.StringVar(&backupPath, "backup", "", "备份目录路径")
	flag.StringVar(&outputDir, "outdir", "", "导出目录，默认在备份目录下创建 exports")
	flag.Parse()

	if strings.TrimSpace(backupPath) == "" {
		fatal(errors.New("请通过 -backup 指定备份目录"))
	}

	root, err := resolveBackupRoot(backupPath)
	if err != nil {
		fatal(err)
	}

	if strings.TrimSpace(outputDir) == "" {
		outputDir = filepath.Join(root, "exports")
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		fatal(fmt.Errorf("创建导出目录失败: %w", err))
	}

	submissionKey, err := readEnvValue(filepath.Join(root, "config", "app.env"), "SUBMISSION_ENCRYPTION_KEY")
	if err != nil {
		fatal(fmt.Errorf("读取 SUBMISSION_ENCRYPTION_KEY 失败: %w", err))
	}
	if err := securedata.Init(submissionKey, ""); err != nil {
		fatal(fmt.Errorf("初始化解密服务失败: %w", err))
	}

	dumpPath := filepath.Join(root, "database", "diaoyu.sql")
	submissionRows, err := loadTableRows(dumpPath, "souvenirs")
	if err != nil {
		fatal(fmt.Errorf("读取 souvenirs 失败: %w", err))
	}
	linkRows, err := loadTableRows(dumpPath, "generated_links")
	if err != nil {
		fatal(fmt.Errorf("读取 generated_links 失败: %w", err))
	}
	userRows, err := loadTableRows(dumpPath, "imported_users")
	if err != nil {
		fatal(fmt.Errorf("读取 imported_users 失败: %w", err))
	}

	links, err := parseGeneratedLinks(linkRows)
	if err != nil {
		fatal(fmt.Errorf("解析 generated_links 失败: %w", err))
	}
	users, err := parseImportedUsers(userRows)
	if err != nil {
		fatal(fmt.Errorf("解析 imported_users 失败: %w", err))
	}
	submissions, err := parseSubmissions(submissionRows, links, users)
	if err != nil {
		fatal(fmt.Errorf("解析/解密 souvenirs 失败: %w", err))
	}

	csvPath := filepath.Join(outputDir, "submission-records-plaintext.csv")
	xlsxPath := filepath.Join(outputDir, "submission-records-plaintext.xlsx")

	if err := writeCSV(csvPath, submissions); err != nil {
		fatal(fmt.Errorf("写入 CSV 失败: %w", err))
	}
	if err := writeXLSX(xlsxPath, submissions); err != nil {
		fatal(fmt.Errorf("写入 Excel 失败: %w", err))
	}

	fmt.Printf("导出完成:\n%s\n%s\n", csvPath, xlsxPath)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "错误:", err)
	os.Exit(1)
}

func resolveBackupRoot(input string) (string, error) {
	root, err := filepath.Abs(input)
	if err != nil {
		return "", err
	}
	if isBackupRoot(root) {
		return root, nil
	}

	entries, err := os.ReadDir(root)
	if err != nil {
		return "", err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		candidate := filepath.Join(root, entry.Name())
		if isBackupRoot(candidate) {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("未找到有效备份目录: %s", root)
}

func isBackupRoot(path string) bool {
	configPath := filepath.Join(path, "config", "app.env")
	dumpPath := filepath.Join(path, "database", "diaoyu.sql")
	if _, err := os.Stat(configPath); err != nil {
		return false
	}
	if _, err := os.Stat(dumpPath); err != nil {
		return false
	}
	return true
}

func readEnvValue(path, key string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	prefix := key + "="
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimSpace(strings.TrimPrefix(line, prefix)), nil
		}
	}
	return "", fmt.Errorf("未在 %s 找到 %s", path, key)
}

func loadTableRows(dumpPath, table string) ([][]sqlValue, error) {
	data, err := os.ReadFile(dumpPath)
	if err != nil {
		return nil, err
	}
	marker := "INSERT INTO `" + table + "` VALUES "
	content := string(data)
	var rows [][]sqlValue
	for {
		index := strings.Index(content, marker)
		if index < 0 {
			break
		}
		content = content[index+len(marker):]
		end := strings.Index(content, ";\n")
		if end < 0 {
			end = strings.Index(content, ";")
		}
		if end < 0 {
			return nil, fmt.Errorf("未找到表 %s 的 INSERT 结束位置", table)
		}
		chunk := content[:end]
		parsed, err := parseInsertValues(chunk)
		if err != nil {
			return nil, err
		}
		rows = append(rows, parsed...)
		content = content[end+1:]
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("未找到表 %s 的 INSERT 数据", table)
	}
	return rows, nil
}

func parseInsertValues(input string) ([][]sqlValue, error) {
	rows := make([][]sqlValue, 0)
	i := 0
	for i < len(input) {
		for i < len(input) && (input[i] == ' ' || input[i] == '\n' || input[i] == '\r' || input[i] == '\t' || input[i] == ',') {
			i++
		}
		if i >= len(input) {
			break
		}
		if input[i] != '(' {
			return nil, fmt.Errorf("期望 '('，实际为 %q", input[i])
		}
		i++

		row := make([]sqlValue, 0)
		for {
			value, next, err := parseSQLValue(input, i)
			if err != nil {
				return nil, err
			}
			row = append(row, value)
			i = next

			for i < len(input) && (input[i] == ' ' || input[i] == '\n' || input[i] == '\r' || input[i] == '\t') {
				i++
			}
			if i >= len(input) {
				return nil, errors.New("INSERT 数据意外结束")
			}
			if input[i] == ',' {
				i++
				continue
			}
			if input[i] == ')' {
				i++
				break
			}
			return nil, fmt.Errorf("期望 ',' 或 ')'，实际为 %q", input[i])
		}
		rows = append(rows, row)
	}
	return rows, nil
}

func parseSQLValue(input string, start int) (sqlValue, int, error) {
	i := start
	for i < len(input) && (input[i] == ' ' || input[i] == '\n' || input[i] == '\r' || input[i] == '\t') {
		i++
	}
	if i >= len(input) {
		return sqlValue{}, i, errors.New("值读取超出范围")
	}

	if input[i] == '\'' {
		return parseQuotedString(input, i)
	}
	if strings.HasPrefix(input[i:], "NULL") {
		return sqlValue{IsNull: true}, i + 4, nil
	}

	j := i
	for j < len(input) && input[j] != ',' && input[j] != ')' {
		j++
	}
	return sqlValue{Raw: strings.TrimSpace(input[i:j])}, j, nil
}

func parseQuotedString(input string, start int) (sqlValue, int, error) {
	var builder strings.Builder
	i := start + 1
	for i < len(input) {
		ch := input[i]
		switch ch {
		case '\\':
			if i+1 >= len(input) {
				return sqlValue{}, i, errors.New("字符串转义不完整")
			}
			next := input[i+1]
			switch next {
			case '0':
				builder.WriteByte(0)
			case 'b':
				builder.WriteByte('\b')
			case 'n':
				builder.WriteByte('\n')
			case 'r':
				builder.WriteByte('\r')
			case 't':
				builder.WriteByte('\t')
			case 'Z':
				builder.WriteByte(26)
			default:
				builder.WriteByte(next)
			}
			i += 2
		case '\'':
			return sqlValue{Raw: builder.String()}, i + 1, nil
		default:
			builder.WriteByte(ch)
			i++
		}
	}
	return sqlValue{}, i, errors.New("字符串缺少结束引号")
}

func parseGeneratedLinks(rows [][]sqlValue) (map[int]generatedLink, error) {
	result := make(map[int]generatedLink, len(rows))
	for _, row := range rows {
		if len(row) < 9 {
			return nil, fmt.Errorf("generated_links 列数异常: %d", len(row))
		}
		id, err := atoiValue(row[0])
		if err != nil {
			return nil, err
		}
		userID, err := atoiValue(row[1])
		if err != nil {
			return nil, err
		}
		result[id] = generatedLink{
			ID:           id,
			UserID:       userID,
			LinkHash:     row[2].Raw,
			PageTemplate: row[8].Raw,
		}
	}
	return result, nil
}

func parseImportedUsers(rows [][]sqlValue) (map[int]importedUser, error) {
	result := make(map[int]importedUser, len(rows))
	for _, row := range rows {
		if len(row) < 5 {
			return nil, fmt.Errorf("imported_users 列数异常: %d", len(row))
		}
		id, err := atoiValue(row[0])
		if err != nil {
			return nil, err
		}
		result[id] = importedUser{
			ID:         id,
			Username:   row[2].Raw,
			Email:      row[3].Raw,
			Department: row[4].Raw,
		}
	}
	return result, nil
}

func parseSubmissions(rows [][]sqlValue, links map[int]generatedLink, users map[int]importedUser) ([]submissionRow, error) {
	result := make([]submissionRow, 0, len(rows))
	for _, row := range rows {
		if len(row) < 12 {
			return nil, fmt.Errorf("souvenirs 列数异常: %d", len(row))
		}
		id, err := atoiValue(row[0])
		if err != nil {
			return nil, err
		}
		model, err := securedata.DecryptString(row[1].Raw)
		if err != nil {
			return nil, fmt.Errorf("解密 model 失败(id=%d): %w", id, err)
		}
		name, err := securedata.DecryptString(row[2].Raw)
		if err != nil {
			return nil, fmt.Errorf("解密 name 失败(id=%d): %w", id, err)
		}
		employeeID, err := securedata.DecryptString(row[3].Raw)
		if err != nil {
			return nil, fmt.Errorf("解密 employee_id 失败(id=%d): %w", id, err)
		}
		phone, err := securedata.DecryptString(row[4].Raw)
		if err != nil {
			return nil, fmt.Errorf("解密 phone 失败(id=%d): %w", id, err)
		}
		address, err := securedata.DecryptString(row[5].Raw)
		if err != nil {
			return nil, fmt.Errorf("解密 address 失败(id=%d): %w", id, err)
		}
		prizeName, err := securedata.DecryptString(row[9].Raw)
		if err != nil {
			return nil, fmt.Errorf("解密 prize_name 失败(id=%d): %w", id, err)
		}

		generatedLinkID, _ := atoiValue(row[7])
		lotteryDrawID, _ := atoiValue(row[10])

		record := submissionRow{
			ID:              id,
			Model:           model,
			Name:            name,
			EmployeeID:      employeeID,
			Phone:           phone,
			Address:         address,
			IPAddress:       row[6].Raw,
			GeneratedLinkID: generatedLinkID,
			PrizeID:         row[8].Raw,
			PrizeName:       prizeName,
			LotteryDrawID:   lotteryDrawID,
			CreatedAt:       row[11].Raw,
		}

		if link, ok := links[generatedLinkID]; ok {
			record.LinkHash = link.LinkHash
			record.PageTemplate = link.PageTemplate
			record.PageTemplateLabel = templateLabel(link.PageTemplate)
			record.LinkedUserID = link.UserID
			if user, ok := users[link.UserID]; ok {
				record.LinkedUsername = user.Username
				record.LinkedUserEmail = user.Email
				record.LinkedUserDepartment = user.Department
			}
		}

		result = append(result, record)
	}

	slices.SortFunc(result, func(a, b submissionRow) int {
		if a.CreatedAt == b.CreatedAt {
			return a.ID - b.ID
		}
		if a.CreatedAt > b.CreatedAt {
			return -1
		}
		return 1
	})

	return result, nil
}

func atoiValue(value sqlValue) (int, error) {
	if value.IsNull || strings.TrimSpace(value.Raw) == "" {
		return 0, nil
	}
	return strconv.Atoi(strings.TrimSpace(value.Raw))
}

func templateLabel(template string) string {
	switch strings.TrimSpace(template) {
	case "manual":
		return "登记模板"
	case "lottery":
		return "抽奖模板"
	case "benefits":
		return "福利模板"
	case "weak-password-check":
		return "弱口令排查模板"
	default:
		return template
	}
}

func writeCSV(path string, rows []submissionRow) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := csv.NewWriter(file)
	defer writer.Flush()

	headers := exportHeaders()
	if err := writer.Write(headers); err != nil {
		return err
	}
	for _, row := range rows {
		if err := writer.Write(exportValues(row)); err != nil {
			return err
		}
	}
	return writer.Error()
}

func writeXLSX(path string, rows []submissionRow) error {
	book := excelize.NewFile()
	sheet := "提交记录"
	book.SetSheetName(book.GetSheetName(0), sheet)

	headers := exportHeaders()
	for index, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(index+1, 1)
		if err := book.SetCellValue(sheet, cell, header); err != nil {
			return err
		}
	}
	for rowIndex, row := range rows {
		values := exportValues(row)
		for colIndex, value := range values {
			cell, _ := excelize.CoordinatesToCellName(colIndex+1, rowIndex+2)
			if err := book.SetCellValue(sheet, cell, value); err != nil {
				return err
			}
		}
	}

	headerStyle, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#D9EAF7"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center"},
	})
	if err == nil {
		_ = book.SetCellStyle(sheet, "A1", "R1", headerStyle)
	}
	_ = book.SetPanes(sheet, &excelize.Panes{
		Freeze:      true,
		Split:       false,
		XSplit:      0,
		YSplit:      1,
		TopLeftCell: "A2",
		ActivePane:  "bottomLeft",
	})
	_ = book.SetColWidth(sheet, "A", "R", 18)
	_ = book.SetColWidth(sheet, "B", "B", 20)
	_ = book.SetColWidth(sheet, "C", "E", 16)
	_ = book.SetColWidth(sheet, "F", "F", 26)
	_ = book.SetColWidth(sheet, "G", "G", 16)
	_ = book.SetColWidth(sheet, "H", "J", 18)
	_ = book.SetColWidth(sheet, "K", "M", 20)
	_ = book.SetColWidth(sheet, "N", "N", 16)
	_ = book.SetColWidth(sheet, "O", "O", 20)
	_ = book.SetColWidth(sheet, "P", "P", 30)
	_ = book.SetColWidth(sheet, "Q", "Q", 20)
	_ = book.SetColWidth(sheet, "R", "R", 20)

	return book.SaveAs(path)
}

func exportHeaders() []string {
	return []string{
		"记录ID",
		"来源模板",
		"来源模板名称",
		"链接Hash",
		"链接用户ID",
		"链接用户名",
		"链接用户邮箱",
		"链接用户部门",
		"款式/模板值",
		"姓名",
		"证件号/工号",
		"手机号",
		"地址",
		"奖品ID",
		"奖品名称",
		"提交IP",
		"生成链接ID",
		"提交时间",
	}
}

func exportValues(row submissionRow) []string {
	return []string{
		strconv.Itoa(row.ID),
		row.PageTemplate,
		row.PageTemplateLabel,
		row.LinkHash,
		intToString(row.LinkedUserID),
		row.LinkedUsername,
		row.LinkedUserEmail,
		row.LinkedUserDepartment,
		row.Model,
		row.Name,
		row.EmployeeID,
		row.Phone,
		row.Address,
		row.PrizeID,
		row.PrizeName,
		row.IPAddress,
		intToString(row.GeneratedLinkID),
		row.CreatedAt,
	}
}

func intToString(value int) string {
	if value == 0 {
		return ""
	}
	return strconv.Itoa(value)
}
