package ledger

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"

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
			catName,
			FormatCents(cents),
			payment,
			note,
			source,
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
