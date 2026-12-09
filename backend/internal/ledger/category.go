package ledger

import (
	"fmt"
	"strings"
)

// Category 是分类选项。
type Category struct {
	ID        int64     `json:"id"`
	Direction Direction `json:"direction"`
	Name      string    `json:"name"`
	Sort      int       `json:"sort"`
	Enabled   bool      `json:"enabled"`
}

// ListCategories 返回分类（可按方向过滤、可含停用项）。
func (s *Service) ListCategories(direction Direction, includeDisabled bool) ([]Category, error) {
	if direction != "" && !direction.Valid() {
		return nil, validErr("direction 必须是 income|expense")
	}
	q := `SELECT id, direction, name, sort, enabled FROM categories WHERE 1=1`
	var args []any
	if direction != "" {
		q += ` AND direction = ?`
		args = append(args, string(direction))
	}
	if !includeDisabled {
		q += ` AND enabled = 1`
	}
	q += ` ORDER BY direction, sort, id`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Category
	for rows.Next() {
		var c Category
		var dir string
		var enabled int
		if err := rows.Scan(&c.ID, &dir, &c.Name, &c.Sort, &enabled); err != nil {
			return nil, err
		}
		c.Direction = Direction(dir)
		c.Enabled = enabled == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateCategory 新建分类。
func (s *Service) CreateCategory(direction Direction, name string) (*Category, error) {
	if !direction.Valid() {
		return nil, validErr("direction 必须是 income|expense")
	}
	if name == "" || len(name) > 20 {
		return nil, validErr("分类名必须为 1-20 字")
	}
	var sort int
	if err := s.db.QueryRow(
		`SELECT COALESCE(MAX(sort)+1, 1) FROM categories WHERE direction=?`, string(direction),
	).Scan(&sort); err != nil {
		return nil, err
	}
	res, err := s.db.Exec(
		`INSERT INTO categories(direction, name, sort, enabled)
		 VALUES (?,?,?, 1)`,
		string(direction), name, sort,
	)
	if err != nil {
		return nil, fmt.Errorf("%w: 分类名可能已存在", ErrValidation)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return &Category{ID: id, Direction: direction, Name: name, Sort: sort, Enabled: true}, nil
}

// UpdateCategory 修改分类名/启停/排序。
func (s *Service) UpdateCategory(id int64, name string, sort *int, enabled *bool) error {
	if name != "" && len(name) > 20 {
		return validErr("分类名必须为 1-20 字")
	}
	sets := []string{}
	args := []any{}
	if name != "" {
		sets = append(sets, "name = ?")
		args = append(args, name)
	}
	if sort != nil {
		sets = append(sets, "sort = ?")
		args = append(args, *sort)
	}
	if enabled != nil {
		sets = append(sets, "enabled = ?")
		args = append(args, boolToInt(*enabled))
	}
	if len(sets) == 0 {
		return validErr("没有需要修改的字段")
	}
	args = append(args, id)
	res, err := s.db.Exec(`UPDATE categories SET `+joinSets(sets)+` WHERE id = ?`, args...)
	if err != nil {
		// 改名撞 UNIQUE(direction, name) 约束：与 CreateCategory 同语义包装，
		// 避免裸驱动错误以 500 直出前端。
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return fmt.Errorf("%w: 分类名可能已存在", ErrValidation)
		}
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteCategory 仅允许删除未被流水引用的分类；否则建议停用。
func (s *Service) DeleteCategory(id int64) error {
	var n int64
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM transactions WHERE category_id = ?`, id,
	).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("%w: 分类已被 %d 条流水引用，请改用停用", ErrValidation, n)
	}
	res, err := s.db.Exec(`DELETE FROM categories WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if nn, _ := res.RowsAffected(); nn == 0 {
		return ErrNotFound
	}
	return nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func joinSets(sets []string) string {
	out := ""
	for i, s := range sets {
		if i > 0 {
			out += ", "
		}
		out += s
	}
	return out
}
