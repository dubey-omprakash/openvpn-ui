package controllers

import (
	"html/template"
	"strconv"
	"strings"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/server/web"
	"github.com/dubey-omprakash/openvpn-ui/lib"
	"github.com/dubey-omprakash/openvpn-ui/models"
	"github.com/dubey-omprakash/openvpn-ui/secret"
	"github.com/dubey-omprakash/openvpn-ui/state"
)

type SettingsController struct {
	BaseController
}

func (c *SettingsController) NestPrepare() {
	if !c.IsLogin {
		c.Ctx.Redirect(302, c.LoginPath())
		return
	}
	c.Data["breadcrumbs"] = &BreadCrumbs{
		Title: "OpenVPN UI Settings",
	}
}

func (c *SettingsController) Get() {
	c.TplName = "settings.html"
	c.Data["xsrfdata"] = template.HTML(c.XSRFFormHTML())
	settings := models.Settings{Profile: "default"}
	_ = settings.Read("Profile")
	c.Data["Settings"] = &settings
	c.Data["SMTPSecretKeySet"] = secret.Enabled()
}

func (c *SettingsController) Post() {
	c.TplName = "settings.html"

	flash := web.NewFlash()
	settings := models.Settings{Profile: "default"}
	_ = settings.Read("Profile")
	if err := c.ParseForm(&settings); err != nil {
		logs.Warning(err)
		flash.Error(err.Error())
		flash.Store(&c.Controller)
		return
	}

	// Checkbox fields are omitted entirely from the POST body when unchecked,
	// so ParseForm cannot distinguish "left unchecked" from "field absent" --
	// set them explicitly from the raw form values instead.
	settings.SMTPEnabled = c.GetString("SMTPEnabled") == "on"
	settings.SMTPUseTLS = c.GetString("SMTPUseTLS") == "on"
	settings.SMTPSkipVerify = c.GetString("SMTPSkipVerify") == "on"
	settings.SMTPNotifyOnCertCreate = c.GetString("SMTPNotifyOnCertCreate") == "on"
	settings.SMTPNotifyOnCertRevoke = c.GetString("SMTPNotifyOnCertRevoke") == "on"
	settings.SMTPNotifyOnCertRenew = c.GetString("SMTPNotifyOnCertRenew") == "on"
	settings.SMTPNotifyOnUserCreate = c.GetString("SMTPNotifyOnUserCreate") == "on"

	// If the password field was left blank (e.g. the operator only changed
	// the host), keep the previously stored password instead of wiping it.
	if c.GetString("SMTPPassword") == "" {
		existing := models.Settings{Profile: "default"}
		if err := existing.Read("Profile"); err == nil {
			settings.SMTPPassword = existing.SMTPPassword
		}
	} else {
		// A new password was typed: store it encrypted when OPENVPN_UI_SECRET_KEY is set.
		enc, err := secret.Encrypt(c.GetString("SMTPPassword"))
		if err != nil {
			flash.Error("Could not encrypt the SMTP password: " + err.Error())
			flash.Store(&c.Controller)
			return
		}
		settings.SMTPPassword = enc
	}
	c.Data["SMTPSecretKeySet"] = secret.Enabled()

	// Beego's ParseForm skips empty form values, so a field the operator cleared would
	// silently keep its old database value. Assign the text fields explicitly so that
	// clearing a field (for example the SMTP username) really clears it.
	settings.SMTPHost = strings.TrimSpace(c.GetString("SMTPHost"))
	settings.SMTPUsername = strings.TrimSpace(c.GetString("SMTPUsername"))
	settings.SMTPFromEmail = strings.TrimSpace(c.GetString("SMTPFromEmail"))
	settings.SMTPFromName = strings.TrimSpace(c.GetString("SMTPFromName"))
	if settings.SMTPFromEmail != "" {
		if err := lib.ValidateEmail(settings.SMTPFromEmail); err != nil {
			flash.Error("From Email: " + err.Error())
			flash.Store(&c.Controller)
			c.Data["Settings"] = &settings
			return
		}
	}
	bccList, bccErr := lib.ParseAddressList(c.GetString("SMTPBcc"))
	if bccErr != nil {
		flash.Error("BCC: " + bccErr.Error())
		flash.Store(&c.Controller)
		c.Data["Settings"] = &settings
		return
	}
	settings.SMTPBcc = strings.Join(bccList, ", ")

	settings.SMTPReminderEnabled = c.GetString("SMTPReminderEnabled") == "on"
	reminderDays, daysErr := lib.ParseReminderDays(c.GetString("SMTPReminderDays"))
	if daysErr != nil {
		flash.Error("Reminder days: " + daysErr.Error())
		flash.Store(&c.Controller)
		c.Data["Settings"] = &settings
		return
	}
	dayStrs := make([]string, len(reminderDays))
	for i, d := range reminderDays {
		dayStrs[i] = strconv.Itoa(d)
	}
	settings.SMTPReminderDays = strings.Join(dayStrs, ",")
	reminderTo, toErr := lib.ParseAddressList(c.GetString("SMTPReminderTo"))
	if toErr != nil {
		flash.Error("Reminder recipients: " + toErr.Error())
		flash.Store(&c.Controller)
		c.Data["Settings"] = &settings
		return
	}
	settings.SMTPReminderTo = strings.Join(reminderTo, ", ")
	settings.EmailSiteName = strings.TrimSpace(c.GetString("EmailSiteName"))
	settings.EmailCertSubject = strings.TrimSpace(c.GetString("EmailCertSubject"))
	settings.EmailCertBody = c.GetString("EmailCertBody")
	settings.EmailRenewSubject = strings.TrimSpace(c.GetString("EmailRenewSubject"))
	settings.EmailRenewBody = c.GetString("EmailRenewBody")
	settings.EmailRevokeSubject = strings.TrimSpace(c.GetString("EmailRevokeSubject"))
	settings.EmailRevokeBody = c.GetString("EmailRevokeBody")
	settings.EmailUserSubject = strings.TrimSpace(c.GetString("EmailUserSubject"))
	settings.EmailUserBody = c.GetString("EmailUserBody")

	c.Data["Settings"] = &settings

	o := orm.NewOrm()
	if _, err := o.Update(&settings); err != nil {
		flash.Error(err.Error())
	} else {
		flash.Success("Settings has been updated")
		state.GlobalCfg = settings
	}
	flash.Store(&c.Controller)
}

// ReminderCheck runs the expiry reminder check right now (button on the settings page).
// It ignores the "already sent" record, so it can be used to test the e-mail.
func (c *SettingsController) ReminderCheck() {
	if !c.IsLogin {
		c.Ctx.Redirect(302, c.LoginPath())
		return
	}
	flash := web.NewFlash()
	n, err := lib.CheckExpiryReminders(true)
	switch {
	case err != nil:
		flash.Error("Expiry reminder: " + err.Error())
	case n == 0:
		flash.Success("No certificate is inside a reminder window right now, so no e-mail was sent.")
	default:
		flash.Success("Expiry reminder e-mail sent for " + strconv.Itoa(n) + " certificate(s).")
	}
	flash.Store(&c.Controller)
	c.Redirect("/settings", 302)
}
