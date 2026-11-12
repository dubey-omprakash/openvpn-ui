package lib

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/beego/beego/v2/core/logs"
	"github.com/dubey-omprakash/openvpn-ui/state"
)

// Cert
// https://groups.google.com/d/msg/mailing.openssl.users/gMRbePiuwV0/wTASgPhuPzkJ
type Cert struct {
	EntryType   string
	Expiration  string
	ExpirationT time.Time
	IsExpiring  bool // expires within 30 days (or already expired)
	IsExpired   bool // expiry time has already passed
	Superseded  bool // old certificate of a renewed pair; still valid until it is revoked
	Renewed     bool // new certificate of a renewed pair
	Revocation  string
	RevocationT time.Time
	Serial      string
	FileName    string
	Details     *Details
}

type Details struct {
	Name             string
	CN               string
	Country          string
	State            string
	City             string
	Organisation     string
	OrganisationUnit string
	Email            string
	LocalIP          string
	TFAName          string
}

func ReadCerts(path string) ([]*Cert, error) {
	certs := make([]*Cert, 0)
	text, err := os.ReadFile(path)
	if err != nil {
		return certs, err
	}
	lines := strings.Split(trim(string(text)), "\n")
	for _, line := range lines {
		fields := strings.Split(trim(line), "\t")
		if len(fields) != 6 {
			return certs,
				fmt.Errorf("incorrect number of lines in line: \n%s\n. Expected %d, found %d",
					line, 6, len(fields))
		}
		expT, _ := time.Parse("060102150405Z", fields[1])
		expTA := time.Now().AddDate(0, 0, 30).After(expT) // If cer will expire in 30 days, raise this flag
		// index.txt keeps the flag 'V' after expiry (OpenSSL only rewrites it to 'E' on -updatedb),
		// so the expiry time itself decides whether the certificate is expired.
		isExpired := !expT.IsZero() && time.Now().After(expT)
		revT, _ := time.Parse("060102150405Z", fields[2])
		c := &Cert{
			EntryType:   fields[0],
			Expiration:  fields[1],
			ExpirationT: expT,
			IsExpiring:  expTA,
			IsExpired:   isExpired,
			Revocation:  fields[2],
			RevocationT: revT,
			Serial:      fields[3],
			FileName:    fields[4],
			Details:     parseDetails(fields[5]),
		}
		certs = append(certs, c)
	}

	// After "Renew" the same CN has two live entries: the first is the old certificate, the second the new one.
	// revoke.sh treats them this way too (first entry = old). Mark them so the UI can explain it.
	byCN := map[string][]*Cert{}
	for _, c := range certs {
		if c.Revocation == "" && c.Details != nil && c.Details.CN != "" {
			byCN[c.Details.CN] = append(byCN[c.Details.CN], c)
		}
	}
	for _, pair := range byCN {
		if len(pair) == 2 {
			pair[0].Superseded = true
			pair[1].Renewed = true
		}
	}

	return certs, nil
}

func parseDetails(d string) *Details {
	details := &Details{}
	lines := strings.Split(trim(d), "/")
	for _, line := range lines {
		if strings.Contains(line, "") {
			fields := strings.Split(trim(line), "=")
			switch fields[0] {
			case "name":
				details.Name = fields[1]
			case "CN":
				details.CN = fields[1]
			case "C":
				details.Country = fields[1]
			case "ST":
				details.State = fields[1]
			case "L":
				details.City = fields[1]
			case "O":
				details.Organisation = fields[1]
			case "OU":
				details.OrganisationUnit = fields[1]
			case "emailAddress":
				details.Email = fields[1]
			case "LocalIP":
				details.LocalIP = fields[1]
			case "2FAName":
				details.TFAName = fields[1]
			default:
				if line != "" && !strings.Contains(line, "name") && !strings.Contains(line, "LocalIP") {
					logs.Warn(fmt.Sprintf("Undefined entry: %s", line))
				}
			}
		}
	}
	return details
}

// safeNameRe limits certificate/client names to characters that are safe in file names and shell words.
var safeNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._@-]*$`)

// IsSafeName reports whether name can be used as a certificate common name.
func IsSafeName(name string) bool {
	return len(name) <= 64 && safeNameRe.MatchString(name)
}

// ShellQuote quotes s as one literal word for /bin/bash (single quotes, embedded quotes escaped).
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func trim(s string) string {
	return strings.Trim(strings.Trim(s, "\r\n"), "\n")
}

func CreateCertificate(name string, staticip string, passphrase string, expiredays string, email string, country string, province string, city string, org string, orgunit string, tfaname string, tfaissuer string) error {
	logs.Info("Lib: Creating certificate with parameters: name=%s, staticip=%s, expiredays=%s, email=%s, country=%s, province=%s, city=%s, org=%s, orgunit=%s, tfaname=%s, tfaissuer=%s", name, staticip, expiredays, email, country, province, city, org, orgunit, tfaname, tfaissuer)
	path := state.GlobalCfg.OVConfigPath + "/pki/index.txt"
	haveip := staticip != ""
	pass := passphrase != ""
	//logs.Info("Org set to: %v", org)
	existsError := errors.New("Error! There is already a valid or invalid certificate for the name \"" + name + "\"")
	certs, err := ReadCerts(path)
	if err != nil {
		logs.Error(err)
	}
	exists := false
	for _, v := range certs {
		if v.Details.Name == name {
			exists = true
			break
		}
	}
	// Everything below is passed to a shell: validate the strict fields and quote the rest.
	if !IsSafeName(name) {
		return errors.New("Error! The certificate name may contain only letters, digits, '.', '_', '-' and '@', and must start with a letter or digit")
	}
	if haveip && net.ParseIP(staticip) == nil {
		return errors.New("Error! Static IP is not a valid IP address")
	}
	if _, convErr := strconv.Atoi(expiredays); convErr != nil {
		return errors.New("Error! Expiration days must be a number")
	}
	name, passphrase, tfaname, tfaissuer = ShellQuote(name), ShellQuote(passphrase), ShellQuote(tfaname), ShellQuote(tfaissuer)
	email, country, province = ShellQuote(email), ShellQuote(country), ShellQuote(province)
	city, org, orgunit = ShellQuote(city), ShellQuote(org), ShellQuote(orgunit)
	Dump(certs)
	if !pass { // if no passphrase
		if !exists && !haveip { // if no exists and no ip
			logs.Info("No password and no ip")
			staticip = "dynamic.pool"
			cmd := exec.Command("/bin/bash", "-c",
				fmt.Sprintf(
					"cd /opt/scripts/ && "+
						"export KEY_NAME=%s &&"+
						"export TFA_NAME=%s &&"+
						"export TFA_ISSUER=%s &&"+
						"export EASYRSA_CERT_EXPIRE=%s &&"+
						"export EASYRSA_REQ_EMAIL=%s &&"+
						"export EASYRSA_REQ_COUNTRY=%s &&"+
						"export EASYRSA_REQ_PROVINCE=%s &&"+
						"export EASYRSA_REQ_CITY=%s &&"+
						"export EASYRSA_REQ_ORG=%s &&"+
						"export EASYRSA_REQ_OU=%s &&"+
						"./genclient.sh %s %s", name, tfaname, tfaissuer, expiredays, email, country, province, city, org, orgunit, name, staticip))
			cmd.Dir = state.GlobalCfg.OVConfigPath
			output, err := cmd.CombinedOutput()
			if err != nil {
				logs.Debug(string(output))
				logs.Error(err)
				return err
			}
			return nil
		}
		if !exists && haveip { // if no exists and have ip
			logs.Info("No password and but have ip")
			cmd := exec.Command("/bin/bash", "-c",
				fmt.Sprintf(
					"cd /opt/scripts/ && "+
						"export KEY_NAME=%s &&"+
						"export TFA_NAME=%s &&"+
						"export TFA_ISSUER=%s &&"+
						"export EASYRSA_CERT_EXPIRE=%s &&"+
						"export EASYRSA_REQ_EMAIL=%s &&"+
						"export EASYRSA_REQ_COUNTRY=%s &&"+
						"export EASYRSA_REQ_PROVINCE=%s &&"+
						"export EASYRSA_REQ_CITY=%s &&"+
						"export EASYRSA_REQ_ORG=%s &&"+
						"export EASYRSA_REQ_OU=%s &&"+
						"./genclient.sh %s %s &&"+
						"echo 'ifconfig-push %s 255.255.255.0' > /etc/openvpn/staticclients/%s", name, tfaname, tfaissuer, expiredays, email, country, province, city, org, orgunit, name, staticip, staticip, name))
			cmd.Dir = state.GlobalCfg.OVConfigPath
			output, err := cmd.CombinedOutput()
			if err != nil {
				logs.Debug(string(output))
				logs.Error(err)
				return err
			}
			return nil
		}
		return existsError
	} else { // if passphrase
		if !exists && !haveip { // if no exists and no ip
			logs.Info("Password and no IP")
			staticip = "dynamic.pool"
			cmd := exec.Command("/bin/bash", "-c",
				fmt.Sprintf(
					"cd /opt/scripts/ && "+
						"export KEY_NAME=%s &&"+
						"export TFA_NAME=%s &&"+
						"export TFA_ISSUER=%s &&"+
						"export EASYRSA_CERT_EXPIRE=%s &&"+
						"export EASYRSA_REQ_EMAIL=%s &&"+
						"export EASYRSA_REQ_COUNTRY=%s &&"+
						"export EASYRSA_REQ_PROVINCE=%s &&"+
						"export EASYRSA_REQ_CITY=%s &&"+
						"export EASYRSA_REQ_ORG=%s &&"+
						"export EASYRSA_REQ_OU=%s &&"+
						"./genclient.sh %s %s %s", name, tfaname, tfaissuer, expiredays, email, country, province, city, org, orgunit, name, staticip, passphrase))
			cmd.Dir = state.GlobalCfg.OVConfigPath
			output, err := cmd.CombinedOutput()
			if err != nil {
				logs.Debug(string(output))
				logs.Error(err)
				return err
			}
			return nil
		}
		if !exists && haveip { // if no exists and have ip
			logs.Info("Password and IP")
			cmd := exec.Command("/bin/bash", "-c",
				fmt.Sprintf(
					"cd /opt/scripts/ && "+
						"export KEY_NAME=%s &&"+
						"export TFA_NAME=%s &&"+
						"export TFA_ISSUER=%s &&"+
						"export EASYRSA_CERT_EXPIRE=%s &&"+
						"export EASYRSA_REQ_EMAIL=%s &&"+
						"export EASYRSA_REQ_COUNTRY=%s &&"+
						"export EASYRSA_REQ_PROVINCE=%s &&"+
						"export EASYRSA_REQ_CITY=%s &&"+
						"export EASYRSA_REQ_ORG=%s &&"+
						"export EASYRSA_REQ_OU=%s &&"+
						"./genclient.sh %s %s %s &&"+
						"echo 'ifconfig-push %s 255.255.255.0' > /etc/openvpn/staticclients/%s", name, tfaname, tfaissuer, expiredays, email, country, province, city, org, orgunit, name, staticip, passphrase, staticip, name))
			cmd.Dir = state.GlobalCfg.OVConfigPath
			output, err := cmd.CombinedOutput()
			if err != nil {
				logs.Debug(string(output))
				logs.Error(err)
				return err
			}
			return nil
		}
		return existsError
	}
}

func RevokeCertificate(name string, serial string, tfaname string) error {
	cmd := exec.Command("/bin/bash", "-c",
		fmt.Sprintf(
			"cd /opt/scripts/ && "+
				"export KEY_NAME=%s &&"+
				"export TFA_NAME=%s &&"+
				"./revoke.sh %s %s", ShellQuote(name), ShellQuote(tfaname), ShellQuote(name), ShellQuote(serial)))
	cmd.Dir = state.GlobalCfg.OVConfigPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		logs.Debug(string(output))
		logs.Error(err)
		return err
	}
	return nil
}

func Restart() error {
	cmd := exec.Command("/bin/bash", "-c",
		fmt.Sprintf(
			"cd /opt/scripts/ && "+
				"./restart.sh"))
	cmd.Dir = state.GlobalCfg.OVConfigPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		logs.Debug(string(output))
		logs.Error(err)
		return err
	}
	return nil
}

func BurnCertificate(CN string, serial string, tfaname string) error {
	logs.Info("Lib: Burning certificate with parameters: CN=%s, serial=%s, tfaname=%s", CN, serial, tfaname)
	cmd := exec.Command("/bin/bash", "-c",
		fmt.Sprintf(
			"cd /opt/scripts/ && "+
				"export TFA_NAME=%s &&"+
				"./rmcert.sh %s %s", ShellQuote(tfaname), ShellQuote(CN), ShellQuote(serial)))
	cmd.Dir = state.GlobalCfg.OVConfigPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		logs.Debug(string(output))
		logs.Error(err)
		return err
	}
	return nil
}

func RenewCertificate(name string, localip string, serial string, tfaname string) error {
	cmd := exec.Command("/bin/bash", "-c",
		fmt.Sprintf(
			"cd /opt/scripts/ && "+
				"export KEY_NAME=%s &&"+
				"export TFA_NAME=%s &&"+
				"./renew.sh %s %s %s", ShellQuote(name), ShellQuote(tfaname), ShellQuote(name), ShellQuote(localip), ShellQuote(serial)))
	cmd.Dir = state.GlobalCfg.OVConfigPath
	output, err := cmd.CombinedOutput()
	if err != nil {
		logs.Debug(string(output))
		logs.Error(err)
		return err
	}
	return nil
}
