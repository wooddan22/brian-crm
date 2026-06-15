package appui

import (
	"context"

	"salesdeal/client/internal/appshell"
)

// ShellApp is the app facade surface consumed by native shell bindings.
type ShellApp interface {
	LoadStartupView(ctx context.Context) (appshell.ViewModel, error)
}

// Presenter maps app facade state to the compact utility shell. It must not
// expose CRM dashboard, deal, customer, conversation, username/password, or
// Cognito login surfaces.
type Presenter struct {
	App ShellApp
}

// ShellViewModel is the native UI contract for the utility shell.
type ShellViewModel struct {
	Title          string
	Fields         []Field
	Actions        []appshell.Action
	Diagnostics    appshell.Diagnostics
	ForbiddenViews []string
}

// Field is an editable or read-only utility-shell field.
type Field struct {
	ID       string
	Label    string
	Value    string
	Secret   bool
	Editable bool
}

// Render returns the native shell view model for Wails bindings.
func (p Presenter) Render(ctx context.Context) (ShellViewModel, error) {
	return ShellViewModel{}, appshell.ErrNotImplemented
}
