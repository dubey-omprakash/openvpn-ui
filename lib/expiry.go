package lib

import (
	"fmt"
	"html"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/beego/beego/v2/client/orm"
	"github.com/beego/beego/v2/core/logs"
	"github.com/dubey-omprakash/openvpn-ui/models"
)

// DefaultReminderDays is used when the reminder days setting is empty.
const DefaultReminderDays = "30,7"

// ParseReminderDays parses a list such as "30, 7, 1" (comma, semicolon or space separated)
// into ascending, de-duplicated day counts between 1 and 3650.
func ParseReminderDays(s string) ([]int, error) {
	if strings.TrimSpace(s) == "" {
		s = DefaultReminderDays
	}
	seen := map[int]bool{}
	var days []int
	for _, part := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ';' || r == ' ' }) {
		n, err := strconv.Atoi(part)
		if err != nil || n < 1 || n > 3650 {
			return nil, fmt.Errorf("%q is not a number of days between 1 and 3650", part)
		}
		if !seen[n] {
			seen[n] = true
			days = append(days, n)
		}
	}
	if len(days) == 0 {
		return nil, fmt.Errorf("enter at least one number of days")
	}
	sort.Ints(days)
	return days, nil
}

type dueReminder struct {
	cert      *Cert
	daysLeft  int
	threshold int
}

// CheckExpiryReminders looks for valid certificates that are inside one of the configured
// reminder windows and emails one digest to the reminder recipients (or, when none are set,
// to the BCC list). Each (certificate, window) pair is sent only once, unless force is true,
// which ignores and does not update that record (used by the "check now" button).
// It returns the number of certificates mentioned in the email that was sent.
func CheckExpiryReminders(force bool) (int, error) {
	settings, err := loadSMTPSettings()
	if err != nil {
		return 0, err
	}
	if !settings.SMTPEnabled {
		return 0, fmt.Errorf("email alerts are disabled")
	}
	if !force && !settings.SMTPReminderEnabled {
		return 0, nil
	}

	recipients, err := ParseAddressList(settings.SMTPReminderTo)
	if err != nil {
		return 0, fmt.Errorf("reminder recipients: %w", err)
	}
	if len(recipients) == 0 {
		recipients, _ = ParseAddressList(settings.SMTPBcc)
	}
	if len(recipients) == 0 {
		return 0, fmt.Errorf("no reminder recipients: set 'Send reminders to' or the BCC address")
	}

	days, err := ParseReminderDays(settings.SMTPReminderDays)
	if err != nil {
		return 0, err
	}

	certs, err := ReadCerts(settings.OVConfigPath + "/pki/index.txt")
	if err != nil {
		return 0, fmt.Errorf("cannot read certificate list: %w", err)
	}

	o := orm.NewOrm()
	var due []dueReminder
	for _, c := range certs {
		if c.EntryType != "V" || c.Revocation != "" || c.IsExpired || c.Superseded || c.ExpirationT.IsZero() {
			continue // revoked, already expired, or the old half of a renewed pair
		}
		left := int(math.Ceil(time.Until(c.ExpirationT).Hours() / 24))
		threshold := 0
		for _, d := range days { // ascending: the tightest window that applies
			if left <= d {
				threshold = d
				break
			}
		}
		if threshold == 0 {
			continue
		}
		if !force {
			n, _ := o.QueryTable(new(models.ExpiryReminder)).Filter("Serial", c.Serial).Filter("Threshold", threshold).Count()
			if n > 0 {
				continue
			}
		}
		due = append(due, dueReminder{cert: c, daysLeft: left, threshold: threshold})
	}
	if len(due) == 0 {
		return 0, nil
	}
	sort.Slice(due, func(i, j int) bool { return due[i].daysLeft < due[j].daysLeft })

	site := settings.EmailSiteName
	if site == "" {
		site = "OpenVPN UI"
	}
	subject := fmt.Sprintf("[%s] %d VPN certificate(s) expire soon", site, len(due))
	if len(due) == 1 {
		subject = fmt.Sprintf("[%s] VPN certificate expires in %d day(s): %s", site, due[0].daysLeft, certLabel(due[0].cert))
	}

	var text strings.Builder
	var rows strings.Builder
	text.WriteString("The following VPN certificates are about to expire:\n\n")
	for _, d := range due {
		label := certLabel(d.cert)
		exp := d.cert.ExpirationT.UTC().Format("2006-01-02 15:04 UTC")
		text.WriteString(fmt.Sprintf("  - %s: expires %s (in %d day(s)), serial %s\n", label, exp, d.daysLeft, d.cert.Serial))
		rows.WriteString(fmt.Sprintf("<tr><td>%s</td><td>%s</td><td>%d</td><td>%s</td></tr>\n",
			html.EscapeString(label), html.EscapeString(exp), d.daysLeft, html.EscapeString(d.cert.Serial)))
	}
	text.WriteString("\nTo renew: open " + site + " -> Certificates -> Renew, then send the new profile to the user.\n")
	htmlBody := "<p>The following VPN certificates are about to expire:</p>" +
		"<table border=\"1\" cellpadding=\"6\" cellspacing=\"0\"><tr><th>Certificate</th><th>Expires</th><th>Days left</th><th>Serial</th></tr>" +
		rows.String() + "</table>" +
		"<p>To renew: open " + html.EscapeString(site) + " &rarr; Certificates &rarr; Renew, then send the new profile to the user.</p>"

	// Only the reminder recipients get this mail; it carries no keys or profiles.
	msg := EmailMessage{To: recipients, Subject: subject, BodyText: text.String(), BodyHTML: htmlBody}
	if err := sendWithoutBcc(msg); err != nil {
		return 0, err
	}

	if !force {
		for _, d := range due {
			rec := models.ExpiryReminder{Serial: d.cert.Serial, Threshold: d.threshold}
			if _, err := o.Insert(&rec); err != nil {
				logs.Warning("Expiry reminder: could not record %s/%d: %v", d.cert.Serial, d.threshold, err)
			}
		}
	}
	logs.Info("Expiry reminder sent for %d certificate(s) to %v", len(due), recipients)
	return len(due), nil
}

func certLabel(c *Cert) string {
	if c.Details != nil {
		if c.Details.Name != "" {
			return c.Details.Name
		}
		if c.Details.CN != "" {
			return c.Details.CN
		}
	}
	return c.Serial
}

// StartExpiryReminderScheduler checks for expiring certificates shortly after start-up and then
// every six hours. It never stops the application: panics and errors are only logged.
func StartExpiryReminderScheduler() {
	go func() {
		time.Sleep(2 * time.Minute)
		for {
			func() {
				defer func() {
					if r := recover(); r != nil {
						logs.Error("Expiry reminder: recovered from panic: %v", r)
					}
				}()
				if _, err := CheckExpiryReminders(false); err != nil {
					logs.Warning("Expiry reminder check: %v", err)
				}
			}()
			time.Sleep(6 * time.Hour)
		}
	}()
}
