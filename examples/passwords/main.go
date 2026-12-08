// Command passwords is a list of the user's accounts: a service, a username and a password each, kept with package securestorage in
// the system's secret store (the Secret Service of the Linux desktop, Credential Manager on Windows, the Android Keystore). The user
// adds an account with the + button, shows or hides its password (hidden until asked, and read from the store only then), edits it
// and deletes it. Where the system has no store (a page on the web, a Linux session without a Secret Service) the page says so, and
// nothing is kept anywhere else. It uses package material, imported as m, and package securestorage.
//
// Run it with: go run ./examples/passwords
//
// On Windows: go run ./cmd/glutter-windows run ./examples/passwords (the accounts show in Control Panel's Credential Manager as
// dev.glutter.passwords/<service>/<username>). On Linux they show in Seahorse ("Passwords and Keys").
//
// Environment: GLUTTER_BACKEND=x11|wayland (Linux) or win32 (Windows), GLUTTER_SCREENSHOT=<file.png>,
// GLUTTER_SCREENSHOT_AFTER=<duration>.
package main

import (
	"context"
	"log"
	"log/slog"
	"strings"

	"github.com/rm4n0s/errors"
	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/securestorage"
)

func main() {
	err := m.RunApp(NewPasswordsApp(), m.RunAppOpts{
		AppID:  "dev.glutter.passwords",
		Window: m.WindowConfig{Title: "Passwords", Size: m.Size{Width: 480, Height: 560}},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// PasswordsApp is the Material app around the page.
type PasswordsApp struct{ m.StatelessWidget }

// NewPasswordsApp creates the app.
func NewPasswordsApp() *PasswordsApp { return &PasswordsApp{} }

// Build builds the app.
func (a *PasswordsApp) Build(m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "Passwords",
		Theme:                      m.NewThemeData(m.ThemeDataOpts{ColorSchemeSeed: m.Some(m.Colors.Teal.Primary)}),
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       NewPasswordsPage(),
	})
}

// PasswordsPage is the list of accounts.
type PasswordsPage struct{ m.StatefulWidget }

// NewPasswordsPage creates the page.
func NewPasswordsPage(opts ...m.WidgetOpts) *PasswordsPage {
	return &PasswordsPage{StatefulWidget: m.NewStatefulWidgetBase(opts...)}
}

// CreateState creates the state.
func (p *PasswordsPage) CreateState() m.State { return &passwordsState{} }

// status is what the page shows.
type status int

const (
	statusLoading     status = iota
	statusReady              // the list
	statusUnavailable        // the system has no secret store
	statusLocked             // the user left the store locked
	statusFailed             // another failure
)

// account names an account: its service and username.
type account struct{ service, username string }

type passwordsState struct {
	m.StateOf[*PasswordsPage]
	status   status
	message  string
	accounts []securestorage.Credential // without their passwords
	shown    map[account]string         // the passwords the user asked to see
}

func (s *passwordsState) InitState() {
	s.shown = map[account]string{}
	s.load()
}

// fail shows the error of a call of the store.
func (s *passwordsState) fail(err error) {
	slog.Warn("the secret store failed", "err", err)
	st, msg := statusFailed, "The secret store failed."
	if appErr, ok := errors.FromError(err); ok {
		switch appErr.Tag {
		case securestorage.TagSecureStorageUnavailable:
			st, msg = statusUnavailable, appErr.Message
		case securestorage.TagSecureStorageLocked:
			st, msg = statusLocked, "The secret store is locked."
		}
	}
	s.SetState(func() { s.status, s.message = st, msg })
}

// load reads the list of accounts, without their passwords.
func (s *passwordsState) load() {
	store := securestorage.Of(s.Context())
	var accounts []securestorage.Credential
	s.GoErr(func(ctx context.Context) error {
		var err error
		accounts, err = store.Credentials(ctx, "")
		return err
	}, func(err error) {
		if err != nil {
			s.fail(err)
			return
		}
		s.SetState(func() { s.status, s.accounts = statusReady, accounts })
	})
}

// toggle shows the password of the account, read from the store, or hides it.
func (s *passwordsState) toggle(c securestorage.Credential) {
	key := account{c.Service, c.Username}
	if _, ok := s.shown[key]; ok {
		s.SetState(func() { delete(s.shown, key) })
		return
	}
	store := securestorage.Of(s.Context())
	var full securestorage.Credential
	var found bool
	s.GoErr(func(ctx context.Context) error {
		var err error
		full, found, err = store.ReadCredential(ctx, c.Service, c.Username)
		return err
	}, func(err error) {
		if err != nil {
			s.fail(err)
			return
		}
		if !found { // another program deleted it
			s.load()
			return
		}
		s.SetState(func() { s.shown[key] = full.Password })
	})
}

// add asks for a new account and saves it.
func (s *passwordsState) add() { s.askAndSave(securestorage.Credential{}, false) }

// edit reads the account's password, asks for the changes and saves them.
func (s *passwordsState) edit(c securestorage.Credential) {
	store := securestorage.Of(s.Context())
	var full securestorage.Credential
	s.GoErr(func(ctx context.Context) error {
		var err error
		full, _, err = store.ReadCredential(ctx, c.Service, c.Username)
		return err
	}, func(err error) {
		if err != nil {
			s.fail(err)
			return
		}
		s.askAndSave(full, true)
	})
}

// askAndSave opens the dialog with the account and saves the answer; an edit that changes the service or the username deletes the
// old account after the new one is saved.
func (s *passwordsState) askAndSave(old securestorage.Credential, editing bool) {
	result := m.ShowDialog[securestorage.Credential](s.Context(), func(bc m.BuildContext) m.Widget {
		return NewAccountDialog(old, editing)
	})
	store := securestorage.Of(s.Context())
	s.GoErr(func(ctx context.Context) error {
		var c securestorage.Credential
		select {
		case answer, ok := <-result:
			if !ok {
				return nil // cancelled
			}
			c = answer
		case <-ctx.Done():
			return nil
		}
		c.Service, c.Username = strings.TrimSpace(c.Service), strings.TrimSpace(c.Username)
		if c.Service == "" || c.Username == "" {
			return nil
		}
		if err := store.SaveCredential(ctx, c); err != nil {
			return err
		}
		if editing && (c.Service != old.Service || c.Username != old.Username) {
			return store.DeleteCredential(ctx, old.Service, old.Username)
		}
		return nil
	}, func(err error) {
		if err != nil {
			s.fail(err)
			return
		}
		s.SetState(func() { delete(s.shown, account{old.Service, old.Username}) })
		s.load()
	})
}

// remove deletes the account.
func (s *passwordsState) remove(c securestorage.Credential) {
	store := securestorage.Of(s.Context())
	s.GoErr(func(ctx context.Context) error { return store.DeleteCredential(ctx, c.Service, c.Username) }, func(err error) {
		if err != nil {
			s.fail(err)
			return
		}
		s.SetState(func() { delete(s.shown, account{c.Service, c.Username}) })
		s.load()
	})
}

func (s *passwordsState) Build(bc m.BuildContext) m.Widget {
	var body m.Widget
	switch s.status {
	case statusLoading:
		body = m.NewCenter(m.NewCircularProgressIndicator())
	case statusReady:
		body = s.list(bc)
	default:
		body = s.notice(bc)
	}
	opts := m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText("Passwords")}),
		Body:   body,
	}
	if s.status == statusReady {
		opts.FloatingActionButton = m.NewFloatingActionButton(s.add, m.NewIcon(m.Icons.Add()), m.FloatingActionButtonOpts{Tooltip: "Add an account"})
	}
	return m.NewScaffold(opts)
}

// list is the accounts, each with its buttons.
func (s *passwordsState) list(bc m.BuildContext) m.Widget {
	if len(s.accounts) == 0 {
		return m.NewCenter(m.NewText("No accounts yet. Add one with the + button.", m.TextOpts{Style: m.ThemeOf(bc).TextTheme.BodyLarge}))
	}
	tiles := make([]m.Widget, 0, len(s.accounts))
	for _, c := range s.accounts {
		pw, shown := s.shown[account{c.Service, c.Username}]
		secret := "••••••••"
		if shown {
			secret = pw
		}
		eye, eyeTip := m.Icons.Visibility(), "Show the password"
		if shown {
			eye, eyeTip = m.Icons.VisibilityOff(), "Hide the password"
		}
		initial := strings.ToUpper(string([]rune(c.Service)[:1]))
		tiles = append(tiles, m.NewListTile(m.ListTileOpts{
			Key:         m.NewValueKey(c.Service + "\x00" + c.Username),
			Leading:     m.NewCircleAvatar(m.CircleAvatarOpts{Child: m.NewText(initial)}),
			Title:       m.NewText(c.Service),
			Subtitle:    m.NewText(c.Username + "\n" + secret),
			IsThreeLine: m.Some(true),
			Trailing: m.NewRow([]m.Widget{
				m.NewIconButton(func() { s.toggle(c) }, m.NewIcon(eye), m.IconButtonOpts{Tooltip: eyeTip}),
				m.NewIconButton(func() { s.edit(c) }, m.NewIcon(m.Icons.Edit()), m.IconButtonOpts{Tooltip: "Edit"}),
				m.NewIconButton(func() { s.remove(c) }, m.NewIcon(m.Icons.Delete()), m.IconButtonOpts{Tooltip: "Delete"}),
			}, m.RowOpts{MainAxisSize: m.MainAxisSizeMin}),
		}))
	}
	return m.NewListView(tiles)
}

// notice says why there is no list: no store, a locked one, or a failure; the last two can be tried again.
func (s *passwordsState) notice(bc m.BuildContext) m.Widget {
	theme := m.ThemeOf(bc)
	title := "No secret store"
	switch s.status {
	case statusLocked:
		title = "Locked"
	case statusFailed:
		title = "Something went wrong"
	}
	children := []m.Widget{
		m.NewIcon(m.Icons.LockOutline(), m.IconOpts{Size: m.Some(48.0), Color: m.Some(theme.ColorScheme.Primary())}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(12.0)}),
		m.NewText(title, m.TextOpts{Style: theme.TextTheme.TitleLarge}),
		m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)}),
		m.NewText(s.message, m.TextOpts{TextAlign: m.TextAlignCenter}),
	}
	if s.status != statusUnavailable {
		children = append(children, m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(16.0)}),
			m.NewFilledButton(func() {
				s.SetState(func() { s.status = statusLoading })
				s.load()
			}, m.NewText("Try again")))
	}
	return m.NewCenter(m.NewPadding(m.NewEdgeInsetsAll(24), m.NewColumn(children, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin})))
}

// AccountDialog asks for an account's service, username and password, and pops with them.
type AccountDialog struct {
	m.StatefulWidget
	account securestorage.Credential
	editing bool
}

// NewAccountDialog creates the dialog, with the account's fields filled in (empty for a new account).
func NewAccountDialog(account securestorage.Credential, editing bool, opts ...m.WidgetOpts) *AccountDialog {
	return &AccountDialog{StatefulWidget: m.NewStatefulWidgetBase(opts...), account: account, editing: editing}
}

// CreateState creates the state.
func (d *AccountDialog) CreateState() m.State { return &accountDialogState{} }

type accountDialogState struct {
	m.StateOf[*AccountDialog]
	service, username, password *m.TextEditingController
	obscure                     bool
}

func (s *accountDialogState) InitState() {
	a := s.Widget().account
	s.service = m.NewTextEditingController(a.Service)
	s.username = m.NewTextEditingController(a.Username)
	s.password = m.NewTextEditingController(a.Password)
	s.obscure = true
}

func (s *accountDialogState) Dispose() {
	s.service.Dispose()
	s.username.Dispose()
	s.password.Dispose()
}

func (s *accountDialogState) Build(bc m.BuildContext) m.Widget {
	save := func() {
		m.NavigatorPop(bc, securestorage.Credential{Service: s.service.Text(), Username: s.username.Text(), Password: s.password.Text()})
	}
	title := "Add an account"
	if s.Widget().editing {
		title = "Edit the account"
	}
	eye := m.Icons.Visibility()
	if !s.obscure {
		eye = m.Icons.VisibilityOff()
	}
	gap := m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(8.0)})
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title: m.NewText(title),
		Content: m.NewColumn([]m.Widget{
			m.NewTextField(m.TextFieldOpts{
				Controller: s.service, Autofocus: true,
				Decoration: &m.InputDecoration{LabelText: m.Some("Service")},
			}),
			gap,
			m.NewTextField(m.TextFieldOpts{Controller: s.username, Decoration: &m.InputDecoration{LabelText: m.Some("Username")}}),
			gap,
			m.NewTextField(m.TextFieldOpts{
				Controller:  s.password,
				ObscureText: s.obscure,
				Decoration: &m.InputDecoration{
					LabelText: m.Some("Password"),
					SuffixIcon: m.NewIconButton(func() { s.SetState(func() { s.obscure = !s.obscure }) }, m.NewIcon(eye),
						m.IconButtonOpts{Tooltip: "Show the password"}),
				},
				OnSubmitted: func(string) { save() },
			}),
		}, m.ColumnOpts{MainAxisSize: m.MainAxisSizeMin}),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc) }, m.NewText("Cancel")),
			m.NewTextButton(save, m.NewText("Save")),
		},
	})
}
