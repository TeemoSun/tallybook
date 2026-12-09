package parsing

import (
	"context"
	"testing"
	"time"
)

// 回归：L2 兜底的查询/记账判定边界。修复前 isQueryText 用"含数字即非查询"排除，
// 「12月花了多少」的月份数字被误判为记账金额，兜底路径直接入账 12 元支出。
func TestIntentQueryBoundary(t *testing.T) {
	p := &Pipeline{}
	cases := []struct{ in, kind string }{
		{"12月花了多少", "query"},
		{"本月花了多少", "query"},
		{"上月支出怎么样", "query"},
		{"午饭 28.5", "record"},
		{"买了杯奶茶 12元", "record"},
	}
	for _, c := range cases {
		d, err := p.ParseMessage(context.Background(), c.in, time.Date(2026, 12, 9, 10, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		t.Logf("%q -> kind=%s", c.in, d.Kind)
		if d.Kind != c.kind {
			t.Errorf("%q kind = %s, want %s", c.in, d.Kind, c.kind)
		}
	}
}
