package ledger

import (
	"database/sql"
)

// FindCategoryByName 按方向与名称查找启用中的分类（分类提示 → id）。
func (s *Service) FindCategoryByName(direction Direction, name string) (*Category, error) {
	if name == "" {
		return nil, nil
	}
	var c Category
	var dir string
	var enabled int
	err := s.db.QueryRow(
		`SELECT id, direction, name, sort, enabled FROM categories
		 WHERE name = ? AND enabled = 1 AND (direction = ? OR ? = '')
		 ORDER BY CASE WHEN direction = ? THEN 0 ELSE 1 END LIMIT 1`,
		name, string(direction), string(direction), string(direction),
	).Scan(&c.ID, &dir, &c.Name, &c.Sort, &enabled)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	c.Direction = Direction(dir)
	c.Enabled = enabled == 1
	return &c, nil
}
