package app

import (
	"errors"
	"fmt"
	"net/mail"
	"strings"
	"unicode/utf8"
)

// Field limits. They match the SSH client's forms (ssh/app/tui), and the
// server enforces them so no client can store more than that.
const (
	MaxNameLength     = 50
	MaxEmailLength    = 100
	MaxLocationLength = 80
	MaxOrderLength    = 200
	MaxOrdersPerRun   = 99
	DefaultTTLMinutes = 60
	// MinTTLMinutes and MaxTTLMinutes bound how long a run can stay open.
	// The cap keeps runs, which anyone can create, from living in memory
	// indefinitely.
	MinTTLMinutes = 1
	MaxTTLMinutes = 24 * 60
)

// ErrRunFull means a run already has as many orders as its max allows.
var ErrRunFull = errors.New("run is full")

// ErrRunClosed means a run's time to take orders has run out.
var ErrRunClosed = errors.New("run is closed")

// Validate trims the run's fields and checks them against the limits above.
func (r *OrderRun) Validate() error {
	r.Owner = strings.TrimSpace(r.Owner)
	r.Email = strings.TrimSpace(r.Email)
	r.Location = strings.TrimSpace(r.Location)

	if err := checkText("name", r.Owner, MaxNameLength); err != nil {
		return err
	}
	if err := checkText("email", r.Email, MaxEmailLength); err != nil {
		return err
	}
	if !validEmail(r.Email) {
		return errors.New("email is not a valid address")
	}
	if err := checkText("location", r.Location, MaxLocationLength); err != nil {
		return err
	}
	if r.MaxOrder < 1 || r.MaxOrder > MaxOrdersPerRun {
		return fmt.Errorf("max must be from 1 to %d", MaxOrdersPerRun)
	}
	if r.TTLMinutes == 0 {
		r.TTLMinutes = DefaultTTLMinutes
	}
	if r.TTLMinutes < MinTTLMinutes || r.TTLMinutes > MaxTTLMinutes {
		return fmt.Errorf("ttlMinutes must be from %d to %d", MinTTLMinutes, MaxTTLMinutes)
	}
	return nil
}

// Validate trims the order's fields and checks them against the limits above.
func (o *Order) Validate() error {
	o.Owner = strings.TrimSpace(o.Owner)
	o.Order = strings.TrimSpace(o.Order)

	if err := checkText("name", o.Owner, MaxNameLength); err != nil {
		return err
	}
	return checkText("order", o.Order, MaxOrderLength)
}

// checkText requires s to be non-empty and at most max characters long.
// Characters are counted as runes, like the SSH client's input limits.
func checkText(field, s string, max int) error {
	if s == "" {
		return fmt.Errorf("%s is required", field)
	}
	if utf8.RuneCountInString(s) > max {
		return fmt.Errorf("%s must be at most %d characters", field, max)
	}
	return nil
}

// validEmail accepts a bare address with a dot in the domain, such as
// ada@example.com, the same rule as the SSH client.
func validEmail(s string) bool {
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s {
		return false
	}
	return strings.Contains(s[strings.LastIndex(s, "@"):], ".")
}
