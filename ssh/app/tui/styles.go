package tui

import (
	"image/color"

	"charm.land/lipgloss/v2"
)

// Styles holds every Lip Gloss style the TUI uses. Each SSH session gets its
// own Styles, built for that terminal's background: Bubble Tea reports the
// background color with a tea.BackgroundColorMsg, and also downsamples colors
// to what the session's terminal supports, so the palette below can use full
// hex colors.
type Styles struct {
	// App wraps the whole screen.
	App lipgloss.Style
	// Title is the "Grub Run" heading.
	Title lipgloss.Style
	// Heading titles a screen within the app.
	Heading lipgloss.Style
	// Text is regular body text.
	Text lipgloss.Style
	// Muted is secondary text: hints, labels, placeholders.
	Muted lipgloss.Style
	// Accent highlights values the user should notice, like a run ID.
	Accent lipgloss.Style
	// Error shows failures.
	Error lipgloss.Style
	// Success confirms an action worked.
	Success lipgloss.Style
	// Box frames a block of content, like run details.
	Box lipgloss.Style
	// Label is the left-hand column of a key/value line.
	Label lipgloss.Style
	// MenuItem and MenuSelected render menu choices.
	MenuItem     lipgloss.Style
	MenuSelected lipgloss.Style
	// Help is the key hint line at the bottom of a screen.
	Help lipgloss.Style

	// Colors used outside these styles, e.g. by Huh themes and tables.
	Primary color.Color
	Subtle  color.Color
	Border  color.Color
}

// NewStyles returns the styles for a terminal with a dark (isDark) or light
// background.
func NewStyles(isDark bool) Styles {
	ld := lipgloss.LightDark(isDark)

	primary := ld(lipgloss.Color("#C2410C"), lipgloss.Color("#FB923C")) // orange
	accent := ld(lipgloss.Color("#B45309"), lipgloss.Color("#FCD34D"))  // amber
	text := ld(lipgloss.Color("#1C1917"), lipgloss.Color("#F5F5F4"))
	subtle := ld(lipgloss.Color("#78716C"), lipgloss.Color("#A8A29E"))
	border := ld(lipgloss.Color("#D6D3D1"), lipgloss.Color("#57534E"))
	red := ld(lipgloss.Color("#B91C1C"), lipgloss.Color("#F87171"))
	green := ld(lipgloss.Color("#15803D"), lipgloss.Color("#4ADE80"))

	return Styles{
		App:          lipgloss.NewStyle().Padding(1, 2),
		Title:        lipgloss.NewStyle().Bold(true).Foreground(primary),
		Heading:      lipgloss.NewStyle().Bold(true).Foreground(text),
		Text:         lipgloss.NewStyle().Foreground(text),
		Muted:        lipgloss.NewStyle().Foreground(subtle),
		Accent:       lipgloss.NewStyle().Bold(true).Foreground(accent),
		Error:        lipgloss.NewStyle().Foreground(red),
		Success:      lipgloss.NewStyle().Foreground(green),
		Box:          lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(border).Padding(0, 1),
		Label:        lipgloss.NewStyle().Foreground(subtle).Width(10),
		MenuItem:     lipgloss.NewStyle().Foreground(text).PaddingLeft(2),
		MenuSelected: lipgloss.NewStyle().Bold(true).Foreground(primary).PaddingLeft(0),
		Help:         lipgloss.NewStyle().Foreground(subtle),

		Primary: primary,
		Subtle:  subtle,
		Border:  border,
	}
}
