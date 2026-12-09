// Package ledger 实现账本领域服务：流水、分类、月度统计与 CSV 导出。
// 网页 API 与渠道解析共用同一套校验与写入规则。
package ledger

import (
	"database/sql"
	"fmt"

	"github.com/TeemoSun/tallybook/backend/internal/tz"
)

type Direction string

const (
	Income  Direction = "income"
	Expense Direction = "expense"
)

func (d Direction) Valid() bool { return d == Income || d == Expense }

type Status string

const (
	Active Status = "active"
	Void   Status = "void"
)

// 单笔金额上限：99,999.99 元（与迁移中的 CHECK 约束一致）。
const MaxAmountCents = 9_999_999

// Transaction 是一条流水（含关联分类名的读取视图）。
type Transaction struct {
	ID            int64     `json:"id"`
	Seq           int64     `json:"seq"`
	Direction     Direction `json:"direction"`
	AmountCents   int64     `json:"amount_cents"`
	CategoryID    *int64    `json:"category_id,omitempty"`
	CategoryName  string    `json:"category_name"` // NULL 分类显示为“待分类”
	PaymentMethod string    `json:"payment_method,omitempty"`
	Note          string    `json:"note,omitempty"`
	TxnDate       string    `json:"txn_date"`
	TxnTime       string    `json:"txn_time,omitempty"` // 空 = 未知时刻
	Source        string    `json:"source"`
	BatchID       string    `json:"batch_id,omitempty"`
	Status        Status    `json:"status"`
	CreatedAt     string    `json:"created_at"`
	UpdatedAt     string    `json:"updated_at"`
}

// TxnInput 是创建/修改流水的输入。
type TxnInput struct {
	Direction     Direction
	AmountCents   int64
	CategoryID    *int64
	PaymentMethod string
	Note          string
	TxnDate       string // '2006-01-02'
	TxnTime       string // '' 或 'HH:MM'
	Source        string // manual | wechat | web_parse_draft
}

func (in *TxnInput) validate() error {
	if !in.Direction.Valid() {
		return validErr("direction 必须是 income|expense")
	}
	if in.AmountCents <= 0 || in.AmountCents > MaxAmountCents {
		return validErr("金额必须在 0.01 ~ %.2f 元之间", float64(MaxAmountCents)/100)
	}
	if !tz.ValidDate(in.TxnDate) {
		return validErr("交易日期格式必须是 YYYY-MM-DD")
	}
	if in.TxnTime != "" && !tz.ValidTime(in.TxnTime) {
		return validErr("交易时刻格式必须是 HH:MM")
	}
	switch in.Source {
	case "manual", "wechat", "web_parse_draft":
	default:
		return validErr("source 必须是 manual|wechat|web_parse_draft")
	}
	return nil
}

// 领域错误。
var (
	ErrNotFound      = fmt.Errorf("记录不存在")
	ErrAlreadyVoided = fmt.Errorf("记录已撤销")
	ErrValidation    = fmt.Errorf("校验失败") // 包装具体原因
	ErrCategoryBad   = fmt.Errorf("分类无效") // 不存在/停用/方向不匹配
)

// Service 是账本领域服务。方法内部自管短事务；M2 渠道提交将复用同包的批写入助手。
type Service struct {
	db *sql.DB
}

func New(database *sql.DB) *Service { return &Service{db: database} }

// DB 供 webapi 健康检查等场景只读使用。
func (s *Service) DB() *sql.DB { return s.db }

func validErr(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrValidation, fmt.Sprintf(format, a...))
}

// validateCategory 校验分类存在、启用且方向匹配；nil 视为不分类。
func (s *Service) validateCategory(direction Direction, categoryID *int64) error {
	if categoryID == nil {
		return nil
	}
	var enabled bool
	var dir Direction
	err := s.db.QueryRow(
		`SELECT direction, enabled FROM categories WHERE id = ?`, *categoryID,
	).Scan(&dir, &enabled)
	if err == sql.ErrNoRows {
		return fmt.Errorf("%w: 分类 %d 不存在", ErrCategoryBad, *categoryID)
	}
	if err != nil {
		return err
	}
	return checkCategory(direction, *categoryID, dir, enabled)
}

// validateCategoryInTx 事务内版本：用调用方事务连接校验分类（避免事务持有
// 期间再对 *sql.DB 发查询触发单写连接死锁）。
func (s *Service) validateCategoryInTx(tx *sql.Tx, direction Direction, categoryID *int64) error {
	if categoryID == nil {
		return nil
	}
	var enabled bool
	var dir Direction
	err := tx.QueryRow(
		`SELECT direction, enabled FROM categories WHERE id = ?`, *categoryID,
	).Scan(&dir, &enabled)
	if err == sql.ErrNoRows {
		return fmt.Errorf("%w: 分类 %d 不存在", ErrCategoryBad, *categoryID)
	}
	if err != nil {
		return err
	}
	return checkCategory(direction, *categoryID, dir, enabled)
}

func checkCategory(direction Direction, id int64, dir Direction, enabled bool) error {
	if !enabled {
		return fmt.Errorf("%w: 分类 %d 已停用", ErrCategoryBad, id)
	}
	if dir != direction {
		return fmt.Errorf("%w: 分类方向与流水方向不一致", ErrCategoryBad)
	}
	return nil
}
