package database

import (
	"path/filepath"
	"testing"
)

func TestFreshInstallSiteTitleDefault(t *testing.T) {
	setupConfigSeedDB(t)
	if got := configValueForTest(t, "site_title"); got != "个人笔记" {
		t.Fatalf("fresh site_title=%q want 个人笔记", got)
	}
}

func TestUpgrade2710MigratesLegacyDefaultTitleOnly(t *testing.T) {
	cases := []struct {
		name, before, want string
	}{
		{"legacy default", "Sticky note", "个人笔记"},
		{"custom preserved", "我的知识库", "我的知识库"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "title.db")
			if err := Init(path, "2.7.9"); err != nil {
				t.Fatalf("init 2.7.9: %v", err)
			}
			if _, err := DB.Exec("INSERT OR IGNORE INTO upgrade_records (version) VALUES ('2.7.9')"); err != nil {
				t.Fatal(err)
			}
			if _, err := DB.Exec("UPDATE configs SET value = ? WHERE key = 'site_title'", tc.before); err != nil {
				t.Fatal(err)
			}
			if err := DB.Close(); err != nil {
				t.Fatal(err)
			}
			DB = nil
			t.Cleanup(func() {
				if DB != nil {
					_ = DB.Close()
					DB = nil
				}
			})

			if err := Init(path, "2.7.10"); err != nil {
				t.Fatalf("upgrade init 2.7.10: %v", err)
			}
			if got := configValueForTest(t, "site_title"); got != tc.want {
				t.Fatalf("site_title=%q want %q", got, tc.want)
			}
		})
	}
}
