package controllers

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/beego/beego/v2/core/logs"
	"github.com/beego/beego/v2/core/validation"
	"github.com/beego/beego/v2/server/web"
	clientconfig "github.com/d3vilh/openvpn-server-config/client/client-config"
	"github.com/dubey-omprakash/openvpn-ui/lib"
	"github.com/dubey-omprakash/openvpn-ui/models"
	"github.com/dubey-omprakash/openvpn-ui/state"
)

type NewCertParams struct {
	Name       string `form:"Name" valid:"Required;"`
	Staticip   string `form:"staticip"`
	Passphrase string `form:"passphrase"`
	ExpireDays string `form:"EasyRSACertExpire"`
	Email      string `form:"EasyRSAReqEmail"`
	Country    string `form:"EasyRSAReqCountry"`
	Province   string `form:"EasyRSAReqProvince"`
	City       string `form:"EasyRSAReqCity"`
	Org        string `form:"EasyRSAReqOrg"`
	OrgUnit    string `form:"EasyRSAReqOu"`
	TFAName    string `form:"TFAName"`
	TFAIssuer  string `form:"TFAIssuer"`
}

type CertificatesController struct {
	BaseController
	ConfigDir string
}

func (c *CertificatesController) NestPrepare() {
	if !c.IsLogin {
		c.Ctx.Redirect(302, c.LoginPath())
		return
	}
	c.Data["breadcrumbs"] = &BreadCrumbs{
		Title: "Certificates",
	}
}

// @router /certificates/:key [get]
func (c *CertificatesController) Download() {
	name := c.GetString(":key")
	filename := fmt.Sprintf("%s.ovpn", name)

	c.Ctx.Output.Header("Content-Type", "application/octet-stream")
	c.Ctx.Output.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"%s\"", filename))

	keysPath := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/issued")

	cfgPath, err := c.saveClientConfig(keysPath, name)
	if err != nil {
		logs.Error(err)
		return
	}
	data, err := os.ReadFile(cfgPath)
	if err != nil {
		logs.Error(err)
		return
	}
	if _, err = c.Controller.Ctx.ResponseWriter.Write(data); err != nil {
		logs.Error(err)
	}
}

// @router /certificates [get]
func (c *CertificatesController) Get() {
	c.TplName = "certificates.html"
	c.showCerts()
	cfg := models.EasyRSAConfig{Profile: "default"}
	_ = cfg.Read("Profile")
	c.Data["EasyRSA"] = &cfg

	cfg1 := models.OVClientConfig{Profile: "default"}
	_ = cfg1.Read("Profile")
	c.Data["SettingsC"] = &cfg1
}

func (c *CertificatesController) DisplayImage() {
	imageName := c.Ctx.Input.Param(":imageName")
	logs.Info("Image name: %s", imageName)
	imagePath := filepath.Join(state.GlobalCfg.OVConfigPath, "clients/", imageName+".png")
	// destPath := filepath.Join(state.GlobalCfg.OVConfigPath, "clients", name+".ovpn")
	//imagePath := "./openvpn/clients/" + imageName + ".png"
	logs.Info("Image path: %s", imagePath)

	// Check if the image file exists
	data, err := os.ReadFile(imagePath)
	if err != nil {
		c.Ctx.Output.SetStatus(404)
		c.Ctx.WriteString("Image not found")
		logs.Error("Error reading image file: %v", err)
		return
	}

	// Set the content type header to indicate it's an image
	c.Ctx.Output.Header("Content-Type", "image/png")

	// Write the image data directly to the response body
	c.Ctx.Output.Body(data)
}

func (c *CertificatesController) showCerts() {
	path := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/index.txt")
	certs, err := lib.ReadCerts(path)
	if err != nil {
		logs.Error(err)
	}
	lib.Dump(certs)
	c.Data["certificates"] = &certs
	cfg := models.EasyRSAConfig{Profile: "default"}
	_ = cfg.Read("Profile")
	c.Data["EasyRSA"] = &cfg
	cfg1 := models.OVClientConfig{Profile: "default"}
	_ = cfg1.Read("Profile")
	c.Data["SettingsC"] = &cfg1
}

// @router /certificates [post]
func (c *CertificatesController) Post() {
	c.TplName = "certificates.html"
	flash := web.NewFlash()

	cParams := NewCertParams{}
	if err := c.ParseForm(&cParams); err != nil {
		logs.Error(err)
		flash.Error(err.Error())
		flash.Store(&c.Controller)
	} else if emailErr := lib.ValidateEmail(cParams.Email); cParams.Email != "" && emailErr != nil {
		// a wrong client e-mail is rejected before anything is created; the message may suggest a fix
		flash.Error("Client Email: " + emailErr.Error())
		flash.Store(&c.Controller)
	} else {
		if vMap := validateCertParams(cParams); vMap != nil {
			c.Data["validation"] = vMap
		} else {
			logs.Info("Controller: Creating certificate with parameters: Name=%s, Staticip=%s, ExpireDays=%s, Email=%s, Country=%s, Province=%s, City=%s, Org=%s, OrgUnit=%s, TFAName=%s, TFAIssuer=%s", cParams.Name, cParams.Staticip, cParams.ExpireDays, cParams.Email, cParams.Country, cParams.Province, strconv.Quote(cParams.City), strconv.Quote(cParams.Org), strconv.Quote(cParams.OrgUnit), cParams.TFAName, cParams.TFAIssuer)
			if err := lib.CreateCertificate(cParams.Name, cParams.Staticip, cParams.Passphrase, cParams.ExpireDays, cParams.Email, cParams.Country, cParams.Province, cParams.City, cParams.Org, cParams.OrgUnit, cParams.TFAName, cParams.TFAIssuer); err != nil {
				logs.Error(err)
				flash.Error(err.Error())
				flash.Store(&c.Controller)
			} else {
				flash.Success("Success! Certificate for the name \"" + cParams.Name + "\" has been created")
				flash.Store(&c.Controller)
				c.sendCertificateEmail(cParams)
			}
		}
	}
	cfg := models.EasyRSAConfig{Profile: "default"}
	_ = cfg.Read("Profile")
	c.Data["EasyRSA"] = &cfg

	c.showCerts()
}

// @router /certificates/revoke/:key [get]
func (c *CertificatesController) Revoke() {
	c.TplName = "certificates.html"
	flash := web.NewFlash()
	name := c.GetString(":key")
	serial := c.GetString(":serial")
	tfaname := c.GetString(":tfaname")

	// Capture the certificate owner's email before revocation so we can
	// still notify them afterwards.
	ownerEmail := c.lookupCertEmail(name)

	if err := lib.RevokeCertificate(name, serial, tfaname); err != nil {
		logs.Error(err)
		//flash.Error(err.Error())
		//flash.Store(&c.Controller)
	} else {
		flash.Success("Success! Certificate for the name \"" + name + "\" and serial  \"" + serial + "\" has been revoked")
		flash.Store(&c.Controller)

		if err := lib.SendAlertEmail(lib.AlertCertificateRevoked, lib.AlertData{
			RecipientEmail: ownerEmail,
			ClientName:     name,
			Serial:         serial,
			ActorLogin:     c.Userinfo.Login,
		}); err != nil {
			logs.Warn("Certificates: failed to send revoke alert email for %s: %v", name, err)
		}
	}
	c.showCerts()
}

// SendEmail (route registered explicitly in routers/router.go)
// SendEmail e-mails the .ovpn profile (and 2FA QR, if any) of a valid
// certificate to the e-mail address registered on it, through the SMTP
// settings of the application. Answers JSON for the Send Email button.
func (c *CertificatesController) SendEmail() {
	reply := func(ok bool, msg string) {
		c.Data["json"] = map[string]interface{}{"ok": ok, "message": msg}
		_ = c.ServeJSON()
	}
	name := c.GetString(":key")
	if name == "" || strings.ContainsAny(name, "/\\") || strings.Contains(name, "..") {
		reply(false, "Invalid certificate name")
		return
	}
	if !lib.SMTPEnabled() {
		reply(false, "E-mail sending is not enabled in Settings")
		return
	}

	info, found, err := findValidCert(name)
	if err != nil {
		reply(false, "Unable to read the certificate list")
		return
	}
	if !found {
		reply(false, "No valid certificate found for "+name)
		return
	}
	email, serial, staticIP, daysLeft := info.Email, info.Serial, info.StaticIP, info.DaysLeft
	if email == "" {
		reply(false, "No e-mail address is registered on this certificate")
		return
	}
	if err := lib.ValidateEmail(email); err != nil {
		reply(false, "Registered e-mail is invalid: "+err.Error())
		return
	}

	keysPath := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/issued")
	ovpnPath, err := c.saveClientConfig(keysPath, name)
	if err != nil {
		logs.Warn("Certificates: could not build .ovpn for %s: %v", name, err)
		reply(false, "Could not build the .ovpn profile")
		return
	}
	ovpnData, err := os.ReadFile(ovpnPath)
	if err != nil {
		reply(false, "Could not read the .ovpn profile")
		return
	}

	if err := lib.SendAlertEmail(lib.AlertCertificateCreated, lib.AlertData{
		RecipientEmail: email,
		ClientName:     name,
		Serial:         serial,
		StaticIP:       staticIP,
		ExpireDays:     daysLeft,
		ActorLogin:     c.Userinfo.Login,
		OVPNProfile:    ovpnData,
		OVPNFilename:   name + ".ovpn",
		QRCodePNG:      lib.ReadQRCode(state.GlobalCfg.OVConfigPath, name),
		QRFilename:     name + "-2fa-qr.png",
		Force:          true,
	}); err != nil {
		logs.Warn("Certificates: send-email for %s failed: %v", name, err)
		reply(false, "Sending failed: "+err.Error())
		return
	}
	reply(true, "Profile sent to "+email)
}

// validCertInfo describes the valid certificate of a client, as found in the PKI index.
type validCertInfo struct {
	Email      string
	Serial     string
	StaticIP   string
	DaysLeft   string
	ExpireDate string
}

// findValidCert returns the newest valid (not revoked) certificate for the
// given client name. After a renewal there are two valid entries; the last
// one in index.txt is the renewed certificate. The e-mail address is taken
// from the last entry that has one.
func findValidCert(name string) (validCertInfo, bool, error) {
	var info validCertInfo
	certs, err := lib.ReadCerts(filepath.Join(state.GlobalCfg.OVConfigPath, "pki/index.txt"))
	if err != nil {
		return info, false, err
	}
	found := false
	for _, v := range certs {
		if v.Details == nil || v.EntryType != "V" || (v.Details.Name != name && v.Details.CN != name) {
			continue
		}
		found = true
		info.Serial = v.Serial
		info.StaticIP = ""
		if ip := strings.TrimSpace(v.Details.LocalIP); ip != "" && ip != "dynamic.pool" {
			info.StaticIP = ip
		}
		info.DaysLeft = strconv.Itoa(int(time.Until(v.ExpirationT).Hours() / 24))
		info.ExpireDate = v.ExpirationT.Format("2006-01-02")
		if v.Details.Email != "" {
			info.Email = v.Details.Email
		}
	}
	return info, found, nil
}

// sendRenewalEmail e-mails the renewed .ovpn profile (and the 2FA QR code, if
// any) to the address registered on the certificate. It is called after a
// successful renewal; any failure is only logged, because the renewal itself
// has already been done and must not be reported as failed.
func (c *CertificatesController) sendRenewalEmail(name string) {
	if !lib.SMTPEnabled() {
		return
	}
	info, found, err := findValidCert(name)
	if err != nil || !found {
		logs.Warn("Certificates: renewal e-mail for %s skipped, certificate not found in the index: %v", name, err)
		return
	}
	if info.Email == "" {
		logs.Info("Certificates: renewal e-mail for %s skipped, no e-mail address is registered on the certificate", name)
		return
	}
	// After "easyrsa renew" the new certificate is in pki/issued.
	keysPath := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/issued")
	ovpnPath, err := c.saveClientConfig(keysPath, name)
	if err != nil {
		logs.Warn("Certificates: could not build the renewed .ovpn for %s: %v", name, err)
		return
	}
	ovpnData, err := os.ReadFile(ovpnPath)
	if err != nil {
		logs.Warn("Certificates: could not read the renewed .ovpn for %s: %v", name, err)
		return
	}
	if err := lib.SendAlertEmail(lib.AlertCertificateRenewed, lib.AlertData{
		RecipientEmail: info.Email,
		ClientName:     name,
		Serial:         info.Serial,
		StaticIP:       info.StaticIP,
		ExpireDays:     info.DaysLeft,
		ExpireDate:     info.ExpireDate,
		ActorLogin:     c.Userinfo.Login,
		OVPNProfile:    ovpnData,
		OVPNFilename:   name + ".ovpn",
		QRCodePNG:      lib.ReadQRCode(state.GlobalCfg.OVConfigPath, name),
		QRFilename:     name + "-2fa-qr.png",
	}); err != nil {
		logs.Warn("Certificates: failed to send the renewal e-mail for %s: %v", name, err)
	}
}

// lookupCertEmail scans the PKI index for the given client name and returns
// the email address recorded on the certificate request, if any.
func (c *CertificatesController) lookupCertEmail(name string) string {
	path := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/index.txt")
	certs, err := lib.ReadCerts(path)
	if err != nil {
		logs.Warn("Certificates: unable to read cert index for email lookup: %v", err)
		return ""
	}
	for _, v := range certs {
		if v.Details != nil && (v.Details.Name == name || v.Details.CN == name) {
			return v.Details.Email
		}
	}
	return ""
}

// @router /certificates/restart [get]
func (c *CertificatesController) Restart() {
	lib.Restart()
	c.Redirect(c.URLFor("CertificatesController.Get"), 302)
	// return
}

// @router /certificates/burn/:key/:serial/:tfaname [get]
func (c *CertificatesController) Burn() {
	c.TplName = "certificates.html"
	flash := web.NewFlash()
	CN := c.GetString(":key")
	serial := c.GetString(":serial")
	tfaname := c.GetString(":tfaname")
	logs.Info("Controller: Burning certificate with parameters: CN=%s, serial=%s, tfaname=%s", CN, serial, tfaname)
	if err := lib.BurnCertificate(CN, serial, tfaname); err != nil {
		logs.Error(err)
		//flash.Error(err.Error())
		//flash.Store(&c.Controller)
	} else {
		flash.Success("Success! Certificate for the name \"" + CN + "\" and serial  \"" + serial + "\"  has been removed")
		flash.Store(&c.Controller)
	}
	c.showCerts()
}

// @router /certificates/revoke/:key [get]
func (c *CertificatesController) Renew() {
	c.TplName = "certificates.html"
	flash := web.NewFlash()
	name := c.GetString(":key")
	localip := c.GetString(":localip")
	serial := c.GetString(":serial")
	tfaname := c.GetString(":tfaname")
	if err := lib.RenewCertificate(name, localip, serial, tfaname); err != nil {
		logs.Error(err)
		//flash.Error(err.Error())
		//flash.Store(&c.Controller)
	} else {
		flash.Success("Success! Certificate for the name \"" + name + "\"  and IP \"" + localip + "\" and Serial \"" + serial + "\" has been renewed")
		flash.Store(&c.Controller)
		c.sendRenewalEmail(name)
	}
	c.showCerts()
}

func validateCertParams(cert NewCertParams) map[string]map[string]string {
	valid := validation.Validation{}
	b, err := valid.Valid(&cert)
	if err != nil {
		logs.Error(err)
		return nil
	}
	if !b {
		return lib.CreateValidationMap(valid)
	}
	return nil
}

func (c *CertificatesController) saveClientConfig(keysPath string, name string) (string, error) {
	cfg := clientconfig.New()
	keysPathCa := filepath.Join(state.GlobalCfg.OVConfigPath, "pki")

	ovClientConfig := &models.OVClientConfig{Profile: "default"}
	if err := ovClientConfig.Read("Profile"); err != nil {
		return "", err
	}
	cfg.ServerAddress = ovClientConfig.ServerAddress
	cfg.OpenVpnServerPort = ovClientConfig.OpenVpnServerPort
	cfg.AuthUserPass = ovClientConfig.AuthUserPass
	cfg.ResolveRetry = ovClientConfig.ResolveRetry
	cfg.OVClientUser = ovClientConfig.OVClientUser
	cfg.OVClientGroup = ovClientConfig.OVClientGroup
	cfg.PersistTun = ovClientConfig.PersistTun
	cfg.PersistKey = ovClientConfig.PersistKey
	cfg.RemoteCertTLS = ovClientConfig.RemoteCertTLS
	cfg.RedirectGateway = ovClientConfig.RedirectGateway
	cfg.Proto = ovClientConfig.Proto   // this will be set from client instead of server config
	cfg.Auth = ovClientConfig.Auth     // this will be set from client instead of server config
	cfg.Cipher = ovClientConfig.Cipher // this will be set from client instead of server config
	cfg.Device = ovClientConfig.Device
	cfg.AuthNoCache = ovClientConfig.AuthNoCache
	cfg.TlsClient = ovClientConfig.TlsClient
	cfg.Verbose = ovClientConfig.Verbose
	cfg.CustomConfOne = ovClientConfig.CustomConfOne
	cfg.CustomConfTwo = ovClientConfig.CustomConfTwo
	cfg.CustomConfThree = ovClientConfig.CustomConfThree

	ca, err := os.ReadFile(filepath.Join(keysPathCa, "ca.crt"))
	if err != nil {
		return "", err
	}
	cfg.Ca = string(ca)

	// Embed the TLS key only when the server config enables tls-crypt (issue #167).
	srvTLS := models.OVConfig{Profile: "default"}
	_ = srvTLS.Read("Profile")
	if strings.HasPrefix(strings.TrimSpace(srvTLS.TLSControlChannel), "tls-crypt") {
		ta, err := os.ReadFile(filepath.Join(keysPathCa, "ta.key"))
		if err != nil {
			return "", err
		}
		cfg.Ta = string(ta)
	}

	cert, err := os.ReadFile(filepath.Join(keysPath, name+".crt"))
	if err != nil {
		return "", err
	}
	cfg.Cert = string(cert)

	keysPathKey := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/private")
	key, err := os.ReadFile(filepath.Join(keysPathKey, name+".key"))
	if err != nil {
		return "", err
	}
	cfg.Key = string(key)

	serverConfig := models.OVConfig{Profile: "default"}
	_ = serverConfig.Read("Profile")
	cfg.Port = serverConfig.Port
	// cfg.Proto = serverConfig.Proto   //Now getting it from client config
	// cfg.Auth = serverConfig.Auth     //Now getting it from client config
	// cfg.Cipher = serverConfig.Cipher //Now getting it from client config

	destPath := filepath.Join(state.GlobalCfg.OVConfigPath, "clients", name+".ovpn")
	if err := SaveToFile(filepath.Join(c.ConfigDir, "openvpn-client-config.tpl"), cfg, destPath); err != nil {
		logs.Error(err)
		return "", err
	}

	return destPath, nil
}

// sendCertificateEmail builds the .ovpn client profile (same code path used
// by the Download handler) and, if a 2FA QR code was generated for this
// client, attaches both to an alert email sent to the address supplied on
// the certificate creation form. Any failure here is logged only -- it must
// never fail or roll back the certificate that was already created.
func (c *CertificatesController) sendCertificateEmail(cParams NewCertParams) {
	if cParams.Email == "" {
		return
	}

	keysPath := filepath.Join(state.GlobalCfg.OVConfigPath, "pki/issued")
	ovpnPath, err := c.saveClientConfig(keysPath, cParams.Name)
	if err != nil {
		logs.Warn("Certificates: could not generate .ovpn profile for email to %s: %v", cParams.Email, err)
		return
	}

	ovpnData, err := os.ReadFile(ovpnPath)
	if err != nil {
		logs.Warn("Certificates: could not read generated .ovpn profile %s: %v", ovpnPath, err)
	}

	qrData := lib.ReadQRCode(state.GlobalCfg.OVConfigPath, cParams.Name)

	if err := lib.SendAlertEmail(lib.AlertCertificateCreated, lib.AlertData{
		RecipientEmail: cParams.Email,
		ClientName:     cParams.Name,
		StaticIP:       cParams.Staticip,
		ExpireDays:     cParams.ExpireDays,
		ActorLogin:     c.Userinfo.Login,
		OVPNProfile:    ovpnData,
		OVPNFilename:   cParams.Name + ".ovpn",
		QRCodePNG:      qrData,
		QRFilename:     cParams.Name + "-2fa-qr.png",
	}); err != nil {
		logs.Warn("Certificates: failed to send creation alert email for %s: %v", cParams.Name, err)
	}
}

func GetText(tpl string, c clientconfig.Config) (string, error) {
	t := template.New("config")
	t, err := t.Parse(tpl)
	if err != nil {
		return "", err
	}
	buf := new(bytes.Buffer)
	err = t.Execute(buf, c)
	if err != nil {
		return "", err
	}
	return buf.String(), nil
}

func SaveToFile(tplPath string, c clientconfig.Config, destPath string) error {
	tpl, err := os.ReadFile(tplPath)
	if err != nil {
		return err
	}

	str, err := GetText(string(tpl), c)
	if err != nil {
		return err
	}

	return os.WriteFile(destPath, []byte(str), 0644)
}
