package routers

import (
	"net/http"

	"ehang.io/nps/web"
	"ehang.io/nps/web/controllers"
	"github.com/astaxie/beego"
)

func Init() {
	controllers.InitCaptcha()
	beego.ErrorController(&controllers.ErrorController{})
	web_base_url := beego.AppConfig.String("web_base_url")
	if len(web_base_url) > 0 {
		ns := beego.NewNamespace(web_base_url,
			beego.NSRouter("/ip/register", &controllers.LoginController{}, "*:IPRegister"),
			beego.NSRouter("/", &controllers.IndexController{}, "*:Index"),
			beego.NSRouter("/index/help/content", &controllers.IndexController{}, "GET:HelpContent"),
			beego.NSRouter("/index/usagehistory", &controllers.IndexController{}, "GET:UsageHistory"),
			beego.NSRouter("/overview", &controllers.DashboardController{}, "*:Entry"),
			beego.NSRouter("/overview/admin", &controllers.DashboardController{}, "*:Admin"),
			beego.NSRouter("/overview/user", &controllers.DashboardController{}, "*:User"),
			beego.NSRouter("/overview/data", &controllers.DashboardController{}, "*:TopologyData"),
			beego.NSRouter("/overview/access/role", &controllers.DashboardController{}, "*:AccessRole"),
			beego.NSRouter("/overview/accesskey", &controllers.DashboardAccessController{}, "GET:Status;POST:Generate"),
			beego.NSRouter("/overview/accesskey/revoke", &controllers.DashboardAccessController{}, "POST:Revoke"),
			beego.NSAutoRouter(&controllers.IndexController{}),
			beego.NSAutoRouter(&controllers.LoginController{}),
			beego.NSRouter("/login/register/code", &controllers.LoginController{}, "POST:RegisterEmailCode"),
			beego.NSRouter("/login/recover", &controllers.LoginController{}, "GET:Recover;POST:ResetPassword"),
			beego.NSRouter("/login/recover/code", &controllers.LoginController{}, "POST:ResetEmailCode"),
			beego.NSAutoRouter(&controllers.ClientController{}),
			beego.NSAutoRouter(&controllers.UserController{}),
			beego.NSAutoRouter(&controllers.AuthController{}),
			beego.NSRouter("/global/config", &controllers.GlobalController{}, "GET:Config"),
			beego.NSRouter("/global/config/save", &controllers.GlobalController{}, "POST:SaveConfig"),
			beego.NSRouter("/global/config/source", &controllers.GlobalController{}, "GET:ConfigSource;POST:SaveConfigSource"),
			beego.NSRouter("/global/config/restart", &controllers.GlobalController{}, "POST:Restart"),
			beego.NSRouter("/global/version-check", &controllers.GlobalController{}, "GET:VersionCheckProxy"),
			beego.NSRouter("/global/server-update", &controllers.GlobalController{}, "GET:ServerUpdate"),
			beego.NSRouter("/global/server-update/apply", &controllers.GlobalController{}, "POST:ServerUpdateApply"),
			beego.NSRouter("/global/registration", &controllers.GlobalController{}, "GET:Registration"),
			beego.NSRouter("/global/registration/save", &controllers.GlobalController{}, "POST:SaveRegistration"),
			beego.NSRouter("/global/certificate", &controllers.GlobalController{}, "GET:Certificate"),
			beego.NSRouter("/global/certificate/config", &controllers.GlobalController{}, "POST:SaveCertificateConfig"),
			beego.NSRouter("/global/certificate/platform-domains", &controllers.GlobalController{}, "POST:SaveCertificatePlatformDomains"),
			beego.NSRouter("/global/security", &controllers.SecurityController{}, "GET:Settings"),
			beego.NSRouter("/security/devices", &controllers.SecurityController{}, "GET:DeviceList"),
			beego.NSRouter("/security/revoke", &controllers.SecurityController{}, "POST:RevokeDevice"),
			beego.NSRouter("/security/revoke-all", &controllers.SecurityController{}, "POST:RevokeAllDevices"),
			beego.NSRouter("/security/pow/save", &controllers.SecurityController{}, "POST:SavePoW"),
			beego.NSRouter("/security/totp/start", &controllers.SecurityController{}, "POST:TOTPStart"),
			beego.NSRouter("/security/totp/confirm", &controllers.SecurityController{}, "POST:TOTPConfirm"),
			beego.NSRouter("/security/totp/disable", &controllers.SecurityController{}, "POST:TOTPDisable"),
			beego.NSRouter("/global/bridgecertificate", &controllers.GlobalController{}, "GET:BridgeCertificate;POST:SaveBridgeCertificate"),
			beego.NSRouter("/global/bridgecertificate/check", &controllers.GlobalController{}, "POST:CheckBridgeCertificate"),
			beego.NSRouter("/global/banlist", &controllers.GlobalController{}, "GET:Banlist;POST:Banlist"),
			beego.NSRouter("/global/unban", &controllers.GlobalController{}, "POST:Unban"),
			beego.NSRouter("/global/unbanall", &controllers.GlobalController{}, "POST:Unbanall"),
			beego.NSRouter("/global/banclean", &controllers.GlobalController{}, "POST:Banclean"),
			beego.NSRouter("/global/ipregister", &controllers.GlobalController{}, "GET:IPRegisterPage"),
			beego.NSRouter("/global/ipregister/list", &controllers.GlobalController{}, "POST:IPRegisterList"),
			beego.NSRouter("/global/ipregister/revoke", &controllers.GlobalController{}, "POST:IPRegisterRevoke"),
			beego.NSRouter("/global/ipregister/clean", &controllers.GlobalController{}, "POST:IPRegisterClean"),
			beego.NSRouter("/global/ipregister/clear", &controllers.GlobalController{}, "POST:IPRegisterClear"),
			beego.NSRouter("/global/geo", &controllers.GlobalController{}, "GET:GeoStatus"),
			beego.NSRouter("/global/updategeo", &controllers.GlobalController{}, "POST:UpdateGeoData"),
			beego.NSAutoRouter(&controllers.GlobalController{}),
			beego.NSAutoRouter(&controllers.AuditController{}),
			beego.NSAutoRouter(&controllers.AnnouncementController{}),
			beego.NSNamespace("/api/v1", apiV1Routers()...),
		)
		beego.AddNamespace(ns)
	} else {
		beego.Router("/ip/register", &controllers.LoginController{}, "*:IPRegister")
		beego.Router("/", &controllers.IndexController{}, "*:Index")
		beego.Router("/index/help/content", &controllers.IndexController{}, "GET:HelpContent")
		beego.Router("/index/usagehistory", &controllers.IndexController{}, "GET:UsageHistory")
		beego.Router("/overview", &controllers.DashboardController{}, "*:Entry")
		beego.Router("/overview/admin", &controllers.DashboardController{}, "*:Admin")
		beego.Router("/overview/user", &controllers.DashboardController{}, "*:User")
		beego.Router("/overview/data", &controllers.DashboardController{}, "*:TopologyData")
		beego.Router("/overview/access/role", &controllers.DashboardController{}, "*:AccessRole")
		beego.Router("/overview/accesskey", &controllers.DashboardAccessController{}, "GET:Status;POST:Generate")
		beego.Router("/overview/accesskey/revoke", &controllers.DashboardAccessController{}, "POST:Revoke")
		beego.AutoRouter(&controllers.IndexController{})
		beego.AutoRouter(&controllers.LoginController{})
		beego.Router("/login/register/code", &controllers.LoginController{}, "POST:RegisterEmailCode")
		beego.Router("/login/recover", &controllers.LoginController{}, "GET:Recover;POST:ResetPassword")
		beego.Router("/login/recover/code", &controllers.LoginController{}, "POST:ResetEmailCode")
		beego.AutoRouter(&controllers.ClientController{})
		beego.AutoRouter(&controllers.UserController{})
		beego.AutoRouter(&controllers.AuthController{})
		beego.Router("/global/config", &controllers.GlobalController{}, "GET:Config")
		beego.Router("/global/config/save", &controllers.GlobalController{}, "POST:SaveConfig")
		beego.Router("/global/config/source", &controllers.GlobalController{}, "GET:ConfigSource;POST:SaveConfigSource")
		beego.Router("/global/config/restart", &controllers.GlobalController{}, "POST:Restart")
		beego.Router("/global/version-check", &controllers.GlobalController{}, "GET:VersionCheckProxy")
		beego.Router("/global/server-update", &controllers.GlobalController{}, "GET:ServerUpdate")
		beego.Router("/global/server-update/apply", &controllers.GlobalController{}, "POST:ServerUpdateApply")
		beego.Router("/global/registration", &controllers.GlobalController{}, "GET:Registration")
		beego.Router("/global/registration/save", &controllers.GlobalController{}, "POST:SaveRegistration")
		beego.Router("/global/certificate", &controllers.GlobalController{}, "GET:Certificate")
		beego.Router("/global/certificate/config", &controllers.GlobalController{}, "POST:SaveCertificateConfig")
		beego.Router("/global/certificate/platform-domains", &controllers.GlobalController{}, "POST:SaveCertificatePlatformDomains")
		beego.Router("/global/security", &controllers.SecurityController{}, "GET:Settings")
		beego.Router("/security/devices", &controllers.SecurityController{}, "GET:DeviceList")
		beego.Router("/security/revoke", &controllers.SecurityController{}, "POST:RevokeDevice")
		beego.Router("/security/revoke-all", &controllers.SecurityController{}, "POST:RevokeAllDevices")
		beego.Router("/security/pow/save", &controllers.SecurityController{}, "POST:SavePoW")
		beego.Router("/security/totp/start", &controllers.SecurityController{}, "POST:TOTPStart")
		beego.Router("/security/totp/confirm", &controllers.SecurityController{}, "POST:TOTPConfirm")
		beego.Router("/security/totp/disable", &controllers.SecurityController{}, "POST:TOTPDisable")
		beego.Router("/global/bridgecertificate", &controllers.GlobalController{}, "GET:BridgeCertificate;POST:SaveBridgeCertificate")
		beego.Router("/global/bridgecertificate/check", &controllers.GlobalController{}, "POST:CheckBridgeCertificate")
		beego.Router("/global/banlist", &controllers.GlobalController{}, "GET:Banlist;POST:Banlist")
		beego.Router("/global/unban", &controllers.GlobalController{}, "POST:Unban")
		beego.Router("/global/unbanall", &controllers.GlobalController{}, "POST:Unbanall")
		beego.Router("/global/banclean", &controllers.GlobalController{}, "POST:Banclean")
		beego.Router("/global/ipregister", &controllers.GlobalController{}, "GET:IPRegisterPage")
		beego.Router("/global/ipregister/list", &controllers.GlobalController{}, "POST:IPRegisterList")
		beego.Router("/global/ipregister/revoke", &controllers.GlobalController{}, "POST:IPRegisterRevoke")
		beego.Router("/global/ipregister/clean", &controllers.GlobalController{}, "POST:IPRegisterClean")
		beego.Router("/global/ipregister/clear", &controllers.GlobalController{}, "POST:IPRegisterClear")
		beego.Router("/global/geo", &controllers.GlobalController{}, "GET:GeoStatus")
		beego.Router("/global/updategeo", &controllers.GlobalController{}, "POST:UpdateGeoData")
		beego.AutoRouter(&controllers.GlobalController{})
		beego.AutoRouter(&controllers.AuditController{})
		beego.AutoRouter(&controllers.AnnouncementController{})
		beego.AddNamespace(beego.NewNamespace("/api/v1", apiV1Routers()...))
	}
	// MCP (Model Context Protocol) streamable HTTP endpoint. It is mounted at
	// the root regardless of web_base_url so agents always use a stable /mcp.
	beego.Handler("/mcp", controllers.NewMCPHandler())
	// Bundled Skill package download. Public: users install the Skill from their
	// own panel without cloning the repository.
	beego.Handler("/skill/nps.tar.gz", http.HandlerFunc(skillDownloadHandler))
	// One-command NPC deployment. Public by design: the URL contains the
	// deployment code, and the claim endpoint enforces expiry, revocation,
	// usage limits and the global switch.
	beego.Handler("/deploy", controllers.NewDeployHandler(), true)
}

func skillDownloadHandler(w http.ResponseWriter, r *http.Request) {
	data, err := web.SkillPackageTarGz()
	if err != nil {
		http.Error(w, "skill package unavailable", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="nps-skill.tar.gz"`)
	w.Header().Set("Cache-Control", "no-store")
	if _, err := w.Write(data); err != nil {
		http.Error(w, "failed to stream skill package", http.StatusInternalServerError)
	}
}

// apiV1Routers returns the versioned public API surface. The same route set is
// mounted below web_base_url when one is configured and at the root otherwise.
// Legacy /client, /index, /user, /global and /auth routes stay untouched.
func apiV1Routers() []beego.LinkNamespace {
	return []beego.LinkNamespace{
		// Public bootstrap endpoints (no credentials required).
		beego.NSRouter("/", &controllers.ApiV1InfoController{}, "GET:Info"),
		beego.NSRouter("/time", &controllers.ApiV1InfoController{}, "GET:Time"),
		beego.NSRouter("/authkey", &controllers.ApiV1InfoController{}, "GET:AuthKey"),
		beego.NSRouter("/ip-register", &controllers.ApiV1InfoController{}, "POST:IPRegister"),

		// Account-scoped dashboard snapshots.
		beego.NSRouter("/status", &controllers.ApiV1Controller{}, "GET:Status"),
		beego.NSRouter("/status/live", &controllers.ApiV1Controller{}, "GET:StatusLive"),
		beego.NSRouter("/status/history", &controllers.ApiV1Controller{}, "GET:StatusHistory"),
		beego.NSRouter("/overview", &controllers.ApiV1Controller{}, "GET:Overview"),

		// Clients.
		beego.NSRouter("/clients", &controllers.ApiV1Controller{}, "GET:Clients;POST:ClientsCreate"),
		beego.NSRouter("/clients/:id", &controllers.ApiV1Controller{}, "GET:ClientGet;PATCH:ClientUpdate;PUT:ClientUpdate;DELETE:ClientDelete"),
		beego.NSRouter("/clients/:id/status", &controllers.ApiV1Controller{}, "POST:ClientStatus"),
		beego.NSRouter("/clients/:id/upgrade", &controllers.ApiV1Controller{}, "POST:ClientUpgrade"),
		beego.NSRouter("/clients/:id/update-check", &controllers.ApiV1Controller{}, "GET:ClientUpdateCheck"),
		beego.NSRouter("/clients/:id/update-status", &controllers.ApiV1Controller{}, "GET:ClientUpdateStatus"),
		beego.NSRouter("/clients/:id/instances", &controllers.ApiV1Controller{}, "GET:ClientInstances"),
		beego.NSRouter("/clients/:id/instances/disconnect", &controllers.ApiV1Controller{}, "POST:ClientInstanceDisconnect"),

		// Tunnels.
		beego.NSRouter("/tunnels", &controllers.ApiV1Controller{}, "GET:Tunnels;POST:TunnelsCreate"),
		beego.NSRouter("/tunnels/:id", &controllers.ApiV1Controller{}, "GET:TunnelGet;PATCH:TunnelUpdate;PUT:TunnelUpdate;DELETE:TunnelDelete"),
		beego.NSRouter("/tunnels/:id/start", &controllers.ApiV1Controller{}, "POST:TunnelStart"),
		beego.NSRouter("/tunnels/:id/stop", &controllers.ApiV1Controller{}, "POST:TunnelStop"),
		beego.NSRouter("/tunnels/:id/copy", &controllers.ApiV1Controller{}, "POST:TunnelCopy"),

		// Domain reverse proxy rules.
		beego.NSRouter("/hosts", &controllers.ApiV1Controller{}, "GET:Hosts;POST:HostsCreate"),
		beego.NSRouter("/platform-domains", &controllers.ApiV1Controller{}, "GET:PlatformDomains"),
		beego.NSRouter("/hosts/:id", &controllers.ApiV1Controller{}, "GET:HostGet;PATCH:HostUpdate;PUT:HostUpdate;DELETE:HostDelete"),
		beego.NSRouter("/hosts/:id/start", &controllers.ApiV1Controller{}, "POST:HostStart"),
		beego.NSRouter("/hosts/:id/stop", &controllers.ApiV1Controller{}, "POST:HostStop"),
		beego.NSRouter("/hosts/check", &controllers.ApiV1Controller{}, "POST:HostCheck"),
		beego.NSRouter("/hosts/diagnose", &controllers.ApiV1Controller{}, "POST:HostDiagnose"),

		// Dashboard users.
		beego.NSRouter("/users/register", &controllers.ApiV1Controller{}, "POST:UsersRegister"),
		beego.NSRouter("/users", &controllers.ApiV1Controller{}, "GET:Users;POST:UsersCreate"),
		beego.NSRouter("/users/:id", &controllers.ApiV1Controller{}, "GET:UserGet;PATCH:UserUpdate;PUT:UserUpdate;DELETE:UserDelete"),
		beego.NSRouter("/users/:id/status", &controllers.ApiV1Controller{}, "POST:UserStatus"),
		beego.NSRouter("/users/:id/password", &controllers.ApiV1Controller{}, "POST:UserPassword"),
		beego.NSRouter("/users/:id/token", &controllers.ApiV1Controller{}, "POST:UserToken"),
		beego.NSRouter("/users/:id/token/revoke", &controllers.ApiV1Controller{}, "POST:UserTokenRevoke"),
		beego.NSRouter("/users/:id/token/status", &controllers.ApiV1Controller{}, "GET:UserTokenStatus"),

		// Global configuration and operational endpoints.
		beego.NSRouter("/global/config", &controllers.ApiV1Controller{}, "GET:GlobalConfig;POST:GlobalConfigSave"),
		beego.NSRouter("/global/config/restart", &controllers.ApiV1Controller{}, "POST:GlobalRestart"),
		beego.NSRouter("/global/bridge-certificate", &controllers.ApiV1Controller{}, "GET:BridgeCertificate;POST:BridgeCertificateSave"),
		beego.NSRouter("/global/bridge-certificate/check", &controllers.ApiV1Controller{}, "POST:BridgeCertificateCheck"),
		beego.NSRouter("/global/geo", &controllers.ApiV1Controller{}, "GET:GeoStatus"),
		beego.NSRouter("/global/geo/update", &controllers.ApiV1Controller{}, "POST:GeoUpdate"),
		beego.NSRouter("/global/banlist", &controllers.ApiV1Controller{}, "GET,POST:BanList"),
		beego.NSRouter("/global/unban", &controllers.ApiV1Controller{}, "POST:BanUnban"),
		beego.NSRouter("/global/unbanall", &controllers.ApiV1Controller{}, "POST:BanUnbanAll"),
		beego.NSRouter("/global/banclean", &controllers.ApiV1Controller{}, "POST:BanClean"),
		beego.NSRouter("/global/ip-register", &controllers.ApiV1Controller{}, "GET,POST:IPRegisterList"),
		beego.NSRouter("/global/ip-register/revoke", &controllers.ApiV1Controller{}, "POST:IPRegisterRevoke"),
		beego.NSRouter("/global/ip-register/clean", &controllers.ApiV1Controller{}, "POST:IPRegisterClean"),
		beego.NSRouter("/global/ip-register/clear", &controllers.ApiV1Controller{}, "POST:IPRegisterClear"),

		// Control-plane audit journal.
		beego.NSRouter("/audit", &controllers.ApiV1Controller{}, "GET,POST:Audit"),
		beego.NSRouter("/audit/connections", &controllers.ApiV1Controller{}, "GET,POST:AuditConnections"),
	}
}
