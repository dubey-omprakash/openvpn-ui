package models

import "time"

// ExpiryReminder records that the "certificate expires soon" reminder for one certificate
// serial and one threshold (days before expiry) has already been sent, so that the
// scheduler does not send the same reminder again.
type ExpiryReminder struct {
	Id        int64
	Serial    string    `orm:"size(64)"`
	Threshold int       `orm:"default(0)"`
	SentAt    time.Time `orm:"auto_now_add;type(datetime)"`
}

// TableUnique makes (Serial, Threshold) unique.
func (e *ExpiryReminder) TableUnique() [][]string {
	return [][]string{{"Serial", "Threshold"}}
}
