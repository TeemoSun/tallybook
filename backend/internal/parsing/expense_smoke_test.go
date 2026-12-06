package parsing

import "testing"

func TestParseExpenseSmoke(t *testing.T) {
	cases := []struct {
		in      string
		nEntry  int
		first   int64
		clarify string
		plan    bool
		oos     string
	}{
		{"午饭 28.5", 1, 2850, "", false, ""},
		{"咖啡 18，打车 22", 2, 1800, "", false, ""},
		{"午饭加咖啡一共 35", 1, 3500, "", false, ""},
		{"买了两瓶水，3元", 0, 0, "是总价，还是每", false, ""},
		{"明天打算买键盘，预算 299", 0, 0, "", true, ""},
		{"昨天那单退款 39", 0, 0, "", false, "退款"},
		{"转给张三 500", 0, 0, "", false, "转给"},
		{"中午吃了饭", 0, 0, "花了多少钱", false, ""},
		{"昨天买了双鞋 329", 1, 32900, "", false, ""},
		{"收到工资 6500", 1, 650000, "", false, ""},
		{"午饭三十四块五毛", 1, 3450, "", false, ""},
	}
	for _, c := range cases {
		got := ParseExpense(c.in, "2026-12-06")
		if c.plan && !got.IsPlan {
			t.Errorf("%q: want plan", c.in)
		}
		if c.oos != "" && got.OutOfScope == "" {
			t.Errorf("%q: want out-of-scope", c.in)
		}
		if c.clarify != "" {
			if got.Clarify == "" || (len(got.Clarify) > 0 && !containsStr(got.Clarify, c.clarify)) {
				t.Errorf("%q: clarify = %q, want contains %q", c.in, got.Clarify, c.clarify)
			}
			continue
		}
		if c.clarify == "" && got.Clarify != "" {
			t.Errorf("%q: unexpected clarify %q", c.in, got.Clarify)
		}
		if len(got.Entries) != c.nEntry {
			t.Errorf("%q: entries = %d, want %d (clarify=%q)", c.in, len(got.Entries), c.nEntry, got.Clarify)
			continue
		}
		if c.first != 0 && got.Entries[0].AmountCents != c.first {
			t.Errorf("%q: first amount = %d, want %d", c.in, got.Entries[0].AmountCents, c.first)
		}
	}
}

func containsStr(s, sub string) bool {
	return len(s) >= len(sub) && stringsContains(s, sub)
}

func stringsContains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
