package handlers

const mysqlUnicodeCICollation = "utf8mb4_unicode_ci"

func mysqlUnicodeTextExpr(expr string) string {
	return "CAST(COALESCE(" + expr + ", '') AS CHAR CHARACTER SET utf8mb4) COLLATE " + mysqlUnicodeCICollation
}

func mysqlPreferredTextExpr(primaryExpr, fallbackExpr string) string {
	primary := mysqlUnicodeTextExpr(primaryExpr)
	fallback := mysqlUnicodeTextExpr(fallbackExpr)
	return "CASE WHEN TRIM(" + primary + ") <> '' THEN " + primary + " ELSE " + fallback + " END"
}

func mysqlUnicodeParamExpr() string {
	return "CAST(? AS CHAR CHARACTER SET utf8mb4) COLLATE " + mysqlUnicodeCICollation
}
