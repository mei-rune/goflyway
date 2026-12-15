package goflyway

import (
	"io"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
)

var SqlHandleHooks []func(string) (string, error)

// 预编译的正则表达式，用于匹配 Goose StatementBegin/StatementEnd 指令（goose 部分可选）
var gooseStatementDirectiveRE = regexp.MustCompile(`(?i)--\s*\+(goose\s+)?Statement(Begin|End)`)

// 预编译的正则表达式，用于匹配不带 goose 的 statementBegin/statementEnd 指令
var legacyStatementDirectiveRE = regexp.MustCompile(`(?i)--\s*\+statement(Begin|End)`)

// ConvertFlywayToGoose 将 Flyway SQL 转换为 Goose SQL 格式
func ConvertFlywayToGoose(in io.Reader) (string, error) {
	// 分割 SQL 语句
	splitStart := time.Now()
	statements, err := Split(in)
	atomic.AddInt64(&statSplitNanos, int64(time.Since(splitStart)))
	if err != nil {
		return "", err
	}

	var result strings.Builder
	result.WriteString("-- +goose Up\n")

	for i, stmt := range statements {
		// 将 Windows \r\n 换行符统一转换为 Unix \n
		stmt = strings.ReplaceAll(stmt, "\r\n", "\n")

		// 保留语句中的原始换行和缩进
		trimmedStmt := stmt

		for {
			idx := strings.IndexRune(trimmedStmt, '\n')
			if idx < 0 {
				break
			}
			line := trimmedStmt[:idx+1]
			if strings.TrimSpace(line) != "" {
				break
			}

			trimmedStmt = trimmedStmt[idx+1:]
			result.WriteString(line)
		}

		// 转换旧的 statementBegin/statementEnd 指令为 goose 格式
		trimmedStmt = legacyStatementDirectiveRE.ReplaceAllString(trimmedStmt, "-- +goose statement$1")

		// 检查语句是否包含内部分号（除结尾分号外）
		hasInternalSemicolon := hasInternalSemicolon(trimmedStmt)

		for _, hook := range SqlHandleHooks {
			trimmedStmt, err = hook(trimmedStmt)
			if err != nil {
				return "", err
			}
		}

		////////////////////////////////////////////
		// 我自已有一部份老代码中有这个
		// 使用正则表达式匹配，忽略大小写和空白字符变化
		if gooseStatementDirectiveRE.MatchString(trimmedStmt) {
			hasInternalSemicolon = false
		}
		////////////////////////////////////////////

		// 去除尾部空白（但不能去除 StatementEnd 后面的内容）
		if !gooseStatementDirectiveRE.MatchString(trimmedStmt) {
			trimmedStmt = strings.TrimRight(trimmedStmt, "\n\r\t ")
		}

		// 对于复杂语句，添加额外的 Goose 指令
		if hasInternalSemicolon {
			result.WriteString("\n-- +goose StatementBegin\n")
		}

		// 添加语句内容
		result.WriteString(trimmedStmt)

		// 对于复杂语句，添加结束指令
		if hasInternalSemicolon {
			result.WriteString("\n-- +goose StatementEnd")
		}

		// 为最后一条语句添加分号（在新行）
		if i == len(statements)-1 && len(statements) > 0 {
			if !hasSemicolonAtEnt(statements[i]) {
				result.WriteString("\n;\n")
			} else {
				result.WriteString("\n")
			}
		} else {
			result.WriteString("\n")
		}
	}

	result.WriteString("\n-- +goose Down")
	result.WriteString("\n-- Down migration is not supported in automatic conversion")
	result.WriteString("\n")
	// 确保使用 Unix 换行符，避免 Windows \r\n 导致 goose 解析器无法识别行尾的分号
	finalStr := strings.ReplaceAll(result.String(), "\r\n", "\n")
	finalStr = strings.ReplaceAll(finalStr, "\r", "")
	return finalStr, nil
}

// hasInternalSemicolon 检查语句是否包含内部分号（非结尾分号）
func hasInternalSemicolon(stmt string) bool {
	trimFunc := func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\n' || r == '\r' || r == ';'
	}

	var sb strings.Builder
	lines := strings.Split(stmt, "\n")
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		index := strings.Index(line, "--")
		if index == 0 {
			continue
		}
		if index > 0 {
			line = strings.TrimSpace(line[:index])
			if line == "" {
				continue
			}
		}
		if sb.Len() > 0 {
			sb.WriteString("\n")
		}
		sb.WriteString(line)
	}

	// 去除尾部空白和分号
	trimmed := strings.TrimRightFunc(sb.String(), trimFunc)

	// 检查剩余部分是否包含分号
	return strings.Contains(trimmed, ";")
}

func hasSemicolonAtEnt(stmt string) bool {
	lines := strings.Split(stmt, "\n")

	var lastNonCommentLine string
	for i := len(lines) - 1; ; i-- {
		if i < 0 {
			return true
		}

		trimmed := strings.TrimSpace(lines[i])
		if trimmed != "" && !strings.HasPrefix(trimmed, "--") {
			lastNonCommentLine = trimmed
			break
		}
	}

	if idx := strings.Index(lastNonCommentLine, "--"); idx != -1 {
		lastNonCommentLine = strings.TrimSpace(lastNonCommentLine[:idx])
	}

	return strings.HasSuffix(lastNonCommentLine, ";")
}
