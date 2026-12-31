package tests

import (
	"strings"
	"testing"

	"grubrun/app"
)

func validRun() app.OrderRun {
	return app.OrderRun{Owner: "Ada", Email: "ada@example.com", Location: "Taqueria on 5th", MaxOrder: 5}
}

func TestOrderRunValidate(t *testing.T) {
	cases := []struct {
		name    string
		change  func(*app.OrderRun)
		wantErr string
	}{
		{"valid", func(*app.OrderRun) {}, ""},
		{"limits exactly", func(r *app.OrderRun) {
			r.Owner = strings.Repeat("é", app.MaxNameLength) // counted in characters, not bytes
			r.Location = strings.Repeat("x", app.MaxLocationLength)
			r.MaxOrder = app.MaxOrdersPerRun
		}, ""},
		{"blank name", func(r *app.OrderRun) { r.Owner = "   " }, "name is required"},
		{"long name", func(r *app.OrderRun) { r.Owner = strings.Repeat("x", app.MaxNameLength+1) }, "name must be at most"},
		{"missing email", func(r *app.OrderRun) { r.Email = "" }, "email is required"},
		{"long email", func(r *app.OrderRun) { r.Email = strings.Repeat("a", app.MaxEmailLength) + "@example.com" }, "email must be at most"},
		{"bad email", func(r *app.OrderRun) { r.Email = "ada@localhost" }, "not a valid address"},
		{"named email", func(r *app.OrderRun) { r.Email = "Ada <ada@example.com>" }, "not a valid address"},
		{"blank location", func(r *app.OrderRun) { r.Location = "" }, "location is required"},
		{"long location", func(r *app.OrderRun) { r.Location = strings.Repeat("x", app.MaxLocationLength+1) }, "location must be at most"},
		{"max zero", func(r *app.OrderRun) { r.MaxOrder = 0 }, "max must be from 1"},
		{"max too high", func(r *app.OrderRun) { r.MaxOrder = app.MaxOrdersPerRun + 1 }, "max must be from 1"},
		{"ttl minimum", func(r *app.OrderRun) { r.TTLMinutes = app.MinTTLMinutes }, ""},
		{"ttl any length", func(r *app.OrderRun) { r.TTLMinutes = 137 }, ""},
		{"ttl maximum", func(r *app.OrderRun) { r.TTLMinutes = app.MaxTTLMinutes }, ""},
		{"ttl too long", func(r *app.OrderRun) { r.TTLMinutes = app.MaxTTLMinutes + 1 }, "ttlMinutes must be from 1 to 1440"},
		{"ttl negative", func(r *app.OrderRun) { r.TTLMinutes = -60 }, "ttlMinutes must be from 1 to 1440"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			run := validRun()
			c.change(&run)
			err := run.Validate()
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("expected error containing %q, got %v", c.wantErr, err)
			}
		})
	}
}

func TestOrderRunValidateTrimsFields(t *testing.T) {
	run := app.OrderRun{Owner: "  Ada ", Email: " ada@example.com ", Location: " Tacos ", MaxOrder: 2}
	if err := run.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if run.Owner != "Ada" || run.Email != "ada@example.com" || run.Location != "Tacos" {
		t.Fatalf("fields not trimmed: %+v", run)
	}
}

func TestOrderRunValidateDefaultsTTL(t *testing.T) {
	run := validRun()
	if err := run.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if run.TTLMinutes != app.DefaultTTLMinutes {
		t.Fatalf("expected TTL to default to %d, got %d", app.DefaultTTLMinutes, run.TTLMinutes)
	}
}

func TestOrderValidate(t *testing.T) {
	cases := []struct {
		name    string
		order   app.Order
		wantErr string
	}{
		{"valid", app.Order{Owner: "Bob", Order: "2 al pastor"}, ""},
		{"blank name", app.Order{Owner: " ", Order: "Tacos"}, "name is required"},
		{"long name", app.Order{Owner: strings.Repeat("x", app.MaxNameLength+1), Order: "Tacos"}, "name must be at most"},
		{"blank order", app.Order{Owner: "Bob", Order: ""}, "order is required"},
		{"long order", app.Order{Owner: "Bob", Order: strings.Repeat("x", app.MaxOrderLength+1)}, "order must be at most"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := c.order.Validate()
			if c.wantErr == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), c.wantErr) {
				t.Fatalf("expected error containing %q, got %v", c.wantErr, err)
			}
		})
	}
}
