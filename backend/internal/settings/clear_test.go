package settings_test

import (
	"testing"

	"github.com/TeemoSun/tallybook/backend/internal/db"
	"github.com/TeemoSun/tallybook/backend/internal/settings"
)

func TestClearableKeys(t *testing.T) {
	database, _ := db.Open(t.TempDir())
	defer database.Close()
	_ = db.Migrate(database)
	st, _ := settings.New(database)

	if err := st.Update(map[string]string{"wechat.bot_token": "tok-1", "wechat.ilink_user_id": "u-1"}); err != nil {
		t.Fatalf("set: %v", err)
	}
	if st.Get("wechat.bot_token") != "tok-1" {
		t.Fatal("token not set")
	}
	// 哨兵清除
	if err := st.Update(map[string]string{"wechat.bot_token": "-", "wechat.ilink_user_id": "-"}); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if st.Get("wechat.bot_token") != "" || st.Get("wechat.ilink_user_id") != "" {
		t.Fatalf("not cleared: token=%q user=%q", st.Get("wechat.bot_token"), st.Get("wechat.ilink_user_id"))
	}
	// 空串对 secret 仍是"保持不变"
	_ = st.Update(map[string]string{"wechat.bot_token": "tok-2"})
	_ = st.Update(map[string]string{"wechat.bot_token": ""})
	if st.Get("wechat.bot_token") != "tok-2" {
		t.Fatal("empty should keep value")
	}
}
