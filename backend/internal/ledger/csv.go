package ledger

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"

	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

// ExportCSV 导出指定月份（空 = 当前月）的全部流水（含已撤销，带状态列），
// UTF-8 BOM 便于 Excel 直接打开。
func (s *Service) ExportCSV(month string) ([]byte, error) {
	if month == "" {
		month = tz.Now().Format("2006-01")
	}
	start, end, err := tz.MonthBounds(month)
	if err != nil {
		return nil, validErr("%v", err)
	}
	rows, err := s.db.Query(
		`SELECT t.seq, t.txn_date, COALESCE(t.txn_time, ''), t.direction,
		        COALESCE(c.name, '待分类'), t.amount_cents,
		        COALESCE(t.payment_method, ''), COALESCE(t.note, ''), t.source, t.status
		 FROM transactions t LEFT JOIN categories c ON c.id = t.category_id
		 WHERE t.txn_date >= ? AND t.txn_date < ?
		 ORDER BY t.txn_date ASC, t.seq ASC`,
		start, end,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var buf bytes.Buffer
	buf.WriteString("\xEF\xBB\xBF") // UTF-8 BOM
	w := csv.NewWriter(&buf)
	if err := w.Write([]string{
		"编号", "交易日期", "交易时刻", "方向", "分类", "金额(元)", "支付方式", "备注", "来源", "状态",
	}); err != nil {
		return nil, err
	}
	for rows.Next() {
		var seq, cents int64
		var date, txnTime, dir, catName, payment, note, source, status string
		if err := rows.Scan(&seq, &date, &txnTime, &dir, &catName, &cents, &payment, &note, &source, &status); err != nil {
			return nil, err
		}
		if err := w.Write([]string{
			strconv.FormatInt(seq, 10),
			date,
			txnTime,
			dirLabel(dir),
			sanitizeCSVCell(catName),
			FormatCents(cents),
			sanitizeCSVCell(payment),
			sanitizeCSVCell(note),
			sanitizeCSVCell(source),
			statusLabel(status),
		}); err != nil {
			return nil, err
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// sanitizeCSVCell 中和公式注入：Excel/LibreOffice 会把 = + - @ 开头的单元格
// 当公式执行（=cmd|'/c calc'!A1）。前置单引号使其按文本解析。
func sanitizeCSVCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@':
		return "'" + s
	}
	return s
}

func dirLabel(d string) string {
	if d == "income" {
		return "收入"
	}
	return "支出"
}

func statusLabel(s string) string {
	if s == "void" {
		return "已撤销"
	}
	return "有效"
}

// FormatCents 分转元字符串，如 2850 -> "28.50"（账本金额显示的唯一实现）。
func FormatCents(cents int64) string {
	sign := ""
	if cents < 0 {
		sign = "-"
		cents = -cents
	}
	return fmt.Sprintf("%s%d.%02d", sign, cents/100, cents%100)
}

// ParseInputCents 解析金额文本（如 "28.5"、"35元"）为分。
// 供模型改账裁决复核使用：金额必须可本地解析；不支持中文数字（改账场景
// 模型被提示词约束输出阿拉伯数字原文子串）。
func ParseInputCents(text string) (int64, error) {
	s := strings.TrimSpace(text)
	s = strings.TrimSuffix(s, "元")
	s = strings.TrimSuffix(s, "块")
	// 元/角/分拆解
	neg := false
	if strings.HasPrefix(s, "-") {
		neg = true
		s = s[1:]
	}
	parts := strings.SplitN(s, ".", 2)
	if len(parts) == 0 || parts[0] == "" {
		return 0, fmt.Errorf("金额无法解析: %q", text)
	}
	var yuan int64
	if _, err := fmt.Sscanf(parts[0], "%d", &yuan); err != nil {
		return 0, fmt.Errorf("金额无法解析: %q", text)
	}
	cents := yuan * 100
	if len(parts) == 2 {
		frac := parts[1]
		if len(frac) == 1 {
			frac += "0"
		}
		if len(frac) != 2 {
			return 0, fmt.Errorf("金额小数位过多: %q", text)
		}
		var f int64
		if _, err := fmt.Sscanf(frac, "%d", &f); err != nil {
			return 0, fmt.Errorf("金额无法解析: %q", text)
		}
		cents += f
	}
	if neg {
		cents = -cents
	}
	return cents, nil
}
