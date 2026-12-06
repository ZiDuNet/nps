package controllers

import (
	"ehang.io/nps/lib/connectionlog"
	"ehang.io/nps/lib/jsonlog"
	"ehang.io/nps/web/audit"
	"github.com/astaxie/beego"
)

// journalRotationConfig reuses the runtime log rotation settings so the
// independent audit and connection journals are bounded by the same limits as
// the main log instead of growing forever.
func journalRotationConfig() jsonlog.RotateConfig {
	return jsonlog.RotateConfig{
		MaxSizeMB:   int64(beego.AppConfig.DefaultInt("log_max_size", 2)),
		MaxBackups:  beego.AppConfig.DefaultInt("log_max_files", 10),
		MaxAgeDays:  beego.AppConfig.DefaultInt("log_max_days", 7),
		Compress:    beego.AppConfig.DefaultBool("log_compress", false),
		RotateDaily: beego.AppConfig.DefaultBool("log_rotate_daily", true),
	}
}

func configureJournals() {
	audit.Configure(beego.AppConfig.String("audit_log_path"))
	connectionlog.Configure(beego.AppConfig.String("connection_log_path"))
	cfg := journalRotationConfig()
	audit.ConfigureRotation(cfg)
	connectionlog.ConfigureRotation(cfg)
}
