package models

import (
	"sync"
	"testing"

	"github.com/beego/beego/v2/client/orm"
	"github.com/dubey-omprakash/openvpn-ui/secret"
)

var registerOnce sync.Once

func newTestSettingsDB(t *testing.T) orm.Ormer {
	t.Helper()
	// registration may only happen once per process
	registerOnce.Do(func() {
		_ = orm.RegisterDriver("sqlite3", orm.DRSqlite)
		if err := orm.RegisterDataBase("default", "sqlite3", "file:smtptest?mode=memory&cache=shared"); err != nil {
			t.Fatal(err)
		}
		orm.RegisterModel(new(Settings))
	})
	if err := orm.RunSyncdb("default", true, false); err != nil {
		t.Fatal(err)
	}
	return orm.NewOrm()
}

func TestProtectSMTPPasswordEncryptsPlainText(t *testing.T) {
	o := newTestSettingsDB(t)
	t.Setenv(secret.EnvKey, "test-key-for-migration")
	s := &Settings{Profile: "default", MIAddress: "a", MINetwork: "b", OVConfigPath: "c", EasyRSAPath: "d", SMTPPassword: "plain-pw"}
	if _, err := o.Insert(s); err != nil {
		t.Fatal(err)
	}
	protectSMTPPassword(o, s)
	stored := Settings{Profile: "default"}
	if err := o.Read(&stored, "Profile"); err != nil {
		t.Fatal(err)
	}
	if !secret.IsEncrypted(stored.SMTPPassword) || stored.SMTPPassword == "plain-pw" {
		t.Fatalf("the password was not encrypted in the database: %q", stored.SMTPPassword)
	}
	if plain, err := secret.Decrypt(stored.SMTPPassword); err != nil || plain != "plain-pw" {
		t.Fatalf("round trip failed: %q %v", plain, err)
	}
	// a second start must not encrypt again
	before := stored.SMTPPassword
	protectSMTPPassword(o, &stored)
	if stored.SMTPPassword != before {
		t.Fatal("an encrypted password must be left alone")
	}
}

func TestProtectSMTPPasswordWithoutKeyLeavesPlainText(t *testing.T) {
	o := newTestSettingsDB(t)
	t.Setenv(secret.EnvKey, "")
	s := &Settings{Profile: "default", MIAddress: "a", MINetwork: "b", OVConfigPath: "c", EasyRSAPath: "d", SMTPPassword: "plain-pw"}
	if _, err := o.Insert(s); err != nil {
		t.Fatal(err)
	}
	protectSMTPPassword(o, s)
	if s.SMTPPassword != "plain-pw" {
		t.Fatalf("without a key the value must stay unchanged, got %q", s.SMTPPassword)
	}
}
