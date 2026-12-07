package dbus

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	godbus "github.com/godbus/dbus/v5"
	"github.com/rm4n0s/errors"
)

// TagConnectFailed is the tag of the error that Connect returns when there is no session
// bus, or the context ends before the bus answers. A caller that treats a missing bus like a
// missing service compares an error's Tag with it.
//
// Flutter: no counterpart
const TagConnectFailed = "DBusConnectFailed"

// SignalMatch selects the signals a Subscribe delivers. An empty field
// matches every value.
//
// Flutter: no counterpart
type SignalMatch struct {
	// Sender is the well-known or unique name of the sender.
	Sender string
	// Path is the object path the signal comes from.
	Path godbus.ObjectPath
	// Interface is the interface of the signal.
	Interface string
	// Member is the name of the signal.
	Member string
}

// Matches reports whether sig is selected by the path, interface and member
// of the match. The sender is not compared: a real bus filters by sender
// (which may be a well-known name that the signal does not carry), and the
// fake bus has one sender.
//
// Flutter: no counterpart
func (m SignalMatch) Matches(sig *godbus.Signal) bool {
	if m.Path != "" && m.Path != sig.Path {
		return false
	}
	switch {
	case m.Interface != "" && m.Member != "":
		return sig.Name == m.Interface+"."+m.Member
	case m.Interface != "":
		return strings.HasPrefix(sig.Name, m.Interface+".")
	case m.Member != "":
		return strings.HasSuffix(sig.Name, "."+m.Member)
	}
	return true
}

// Object is what a Bus serves on an object path: its methods, by the names that callers on the bus
// use. Each is a function, usually a method value of the object, with godbus's rules (Bus.Export).
// A table and not the object itself, because godbus's own Export finds the methods with
// reflect.Value.Method, and a program that can reach that keeps every exported method of every
// type in its binary: 13 of the 47 MB of the 2D benchmark's app (step 73.6).
//
// Flutter: no counterpart
type Object interface {
	// DBusMethods returns the methods that the bus serves, by name.
	DBusMethods() map[string]any
}

// Bus is the part of a D-Bus connection that the services use. The real
// implementation is Connect; the in-process fake of the tests is
// fakebus.Bus.
//
// Flutter: no counterpart
type Bus interface {
	// UniqueName is the unique name (":1.42") of this connection.
	UniqueName() string
	// Call calls a method and returns the values of the reply. The method is
	// the full name, such as "org.freedesktop.portal.Settings.ReadAll".
	Call(ctx context.Context, dest string, path godbus.ObjectPath, method string, args ...any) ([]any, error)
	// Subscribe delivers the signals that match until ctx is done, then closes
	// the channel. The subscription exists when Subscribe returns, so a signal
	// sent after that is not missed.
	Subscribe(ctx context.Context, match SignalMatch) (<-chan *godbus.Signal, error)
	// Export serves the methods of obj (Object.DBusMethods) as the methods of iface on
	// path, with the rules of godbus (a method returns a *godbus.Error as its last
	// value, and may take a godbus.Sender as its first argument). Exporting the same
	// path and interface again replaces the object.
	Export(obj Object, path godbus.ObjectPath, iface string) error
	// Unexport stops serving iface on path.
	Unexport(path godbus.ObjectPath, iface string)
	// EmitSignal sends the signal name (the full name, such as
	// "org.kde.StatusNotifierItem.NewIcon") from path.
	EmitSignal(path godbus.ObjectPath, name string, values ...any) error
	// RequestName takes the well-known name for this connection, without waiting
	// in the queue for it. It fails with DBusNameTaken when another connection owns it.
	RequestName(name string) error
	// ReleaseName gives the well-known name up.
	ReleaseName(name string) error
	// Close closes the connection.
	Close() error
}

// SessionBusPresent says whether a session bus can be reached without starting one:
// DBUS_SESSION_BUS_ADDRESS names it, or the socket of systemd's user bus is there. A
// connection without either would start a bus with dbus-launch, which an app must not do.
//
// Flutter: no counterpart
func SessionBusPresent(getenv func(string) string) bool {
	if getenv("DBUS_SESSION_BUS_ADDRESS") != "" {
		return true
	}
	dir := getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = "/run/user/" + strconv.Itoa(os.Getuid())
	}
	_, err := os.Stat(filepath.Join(dir, "bus"))
	return err == nil
}

// Connect opens the session bus. The connection is private to the caller;
// close it with Close. ctx bounds the wait for the connection, and nothing else: the
// connection does not end with it (godbus closes a connection when the context it was
// made with is done, which would end every connection as soon as the caller's
// timeout is cancelled).
//
// Flutter: no counterpart
func Connect(ctx context.Context) (Bus, error) {
	conn, err := dialWithoutContext(ctx, func(connCtx context.Context) (*godbus.Conn, error) {
		conn, err := godbus.ConnectSessionBus(godbus.WithContext(connCtx))
		if err != nil {
			return nil, errors.NewErr(TagConnectFailed, err)
		}
		return conn, nil
	})
	if err != nil {
		return nil, err
	}
	return &sessionBus{conn: conn}, nil
}

// dialWithoutContext runs dial on a goroutine and waits for it for as long as ctx lasts.
// The connection is made with a context that never ends (see Connect).
func dialWithoutContext(ctx context.Context, dial func(connCtx context.Context) (*godbus.Conn, error)) (*godbus.Conn, error) {
	type result struct {
		conn *godbus.Conn
		err  error
	}
	done := make(chan result, 1)
	var conn *godbus.Conn
	// The dial is handed to its goroutine through errors.Async: the route of its error goes on with the functions that
	// asked for the connection (rm4n0s/errors R7, SPEC §14.4).
	connect := errors.Async(func() error {
		var err error
		conn, err = dial(context.WithoutCancel(ctx))
		return err
	})
	go func() {
		err := connect()
		done <- result{conn, err}
	}()
	select {
	case r := <-done:
		return r.conn, r.err
	case <-ctx.Done():
		// A connection that comes later is of no use to anybody: close it.
		go func() {
			if r := <-done; r.conn != nil {
				_ = r.conn.Close()
			}
		}()
		return nil, errors.NewErr(TagConnectFailed, ctx.Err())
	}
}

// NewBus wraps an open connection, for example one to a private test bus.
//
// Flutter: no counterpart
func NewBus(conn *godbus.Conn) Bus { return &sessionBus{conn: conn} }

// sessionBus is the Bus on a godbus connection.
type sessionBus struct {
	conn *godbus.Conn
}

func (c *sessionBus) UniqueName() string {
	names := c.conn.Names()
	if len(names) == 0 {
		return ""
	}
	return names[0]
}

func (c *sessionBus) Call(ctx context.Context, dest string, path godbus.ObjectPath, method string, args ...any) ([]any, error) {
	call := c.conn.Object(dest, path).CallWithContext(ctx, method, 0, args...)
	if call.Err != nil {
		return nil, errors.NewErr(tagDBusCallFailed, call.Err).
			SetMetadata("dest", dest, "path", string(path), "method", method)
	}
	return call.Body, nil
}

func (c *sessionBus) Export(obj Object, path godbus.ObjectPath, iface string) error {
	methods := obj.DBusMethods()
	if methods == nil {
		methods = map[string]any{} // nil would take the interface off the bus
	}
	if err := c.conn.ExportMethodTable(methods, path, iface); err != nil {
		return errors.NewErr(tagDBusExportFailed, err).
			SetMetadata("path", string(path), "interface", iface)
	}
	return nil
}

func (c *sessionBus) Unexport(path godbus.ObjectPath, iface string) {
	// Exporting nil removes the interface; the only error is for a bad path or name,
	// which Export already refused.
	_ = c.conn.ExportMethodTable(nil, path, iface)
}

func (c *sessionBus) EmitSignal(path godbus.ObjectPath, name string, values ...any) error {
	if err := c.conn.Emit(path, name, values...); err != nil {
		return errors.NewErr(tagDBusEmitFailed, err).
			SetMetadata("path", string(path), "signal", name)
	}
	return nil
}

func (c *sessionBus) RequestName(name string) error {
	reply, err := c.conn.RequestName(name, godbus.NameFlagDoNotQueue)
	if err != nil {
		return errors.NewErr(tagDBusRequestNameFailed, err).SetMetadata("name", name)
	}
	if reply != godbus.RequestNameReplyPrimaryOwner {
		return errors.New(tagDBusNameTaken, "another connection owns the name", "name", name)
	}
	return nil
}

func (c *sessionBus) ReleaseName(name string) error {
	if _, err := c.conn.ReleaseName(name); err != nil {
		return errors.NewErr(tagDBusReleaseNameFailed, err).SetMetadata("name", name)
	}
	return nil
}

func (c *sessionBus) Subscribe(ctx context.Context, match SignalMatch) (<-chan *godbus.Signal, error) {
	opts := []godbus.MatchOption{godbus.WithMatchObjectPath(match.Path)}
	if match.Path == "" {
		opts = nil
	}
	if match.Sender != "" {
		opts = append(opts, godbus.WithMatchSender(match.Sender))
	}
	if match.Interface != "" {
		opts = append(opts, godbus.WithMatchInterface(match.Interface))
	}
	if match.Member != "" {
		opts = append(opts, godbus.WithMatchMember(match.Member))
	}
	raw := make(chan *godbus.Signal, 64)
	c.conn.Signal(raw)
	if err := c.conn.AddMatchSignalContext(ctx, opts...); err != nil {
		c.conn.RemoveSignal(raw)
		return nil, errors.NewErr(tagDBusSubscribeFailed, err).
			SetMetadata("interface", match.Interface, "member", match.Member)
	}
	out := make(chan *godbus.Signal, 16)
	go c.forward(ctx, match, opts, raw, out)
	return out, nil
}

// forward passes the signals of raw that match to out, and cleans up when ctx
// is done. godbus blocks while a signal channel is full, so raw is drained
// while it is being removed.
func (c *sessionBus) forward(ctx context.Context, match SignalMatch, opts []godbus.MatchOption, raw chan *godbus.Signal, out chan<- *godbus.Signal) {
	defer close(out)
	for {
		select {
		case <-ctx.Done():
			c.unsubscribe(opts, raw)
			return
		case sig, ok := <-raw:
			if !ok {
				// godbus closes the signal channels when the connection is closed.
				return
			}
			if !match.Matches(sig) {
				continue
			}
			select {
			case out <- sig:
			case <-ctx.Done():
				c.unsubscribe(opts, raw)
				return
			}
		}
	}
}

func (c *sessionBus) unsubscribe(opts []godbus.MatchOption, raw chan *godbus.Signal) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		c.conn.RemoveSignal(raw)
		// The match rule is removed on a best-effort basis: the connection may
		// already be closed, and the bus drops the rule with it.
		_ = c.conn.RemoveMatchSignal(opts...)
	}()
	drain := raw // the goroutine above uses raw
	for {
		select {
		case _, ok := <-drain:
			if !ok {
				drain = nil // closed with the connection: nothing left to drain
			}
		case <-done:
			return
		}
	}
}

func (c *sessionBus) Close() error {
	if err := c.conn.Close(); err != nil {
		return errors.NewErr(tagDBusCloseFailed, err)
	}
	return nil
}

// ConnectAddress opens a bus at an address, such as the private bus of the IBus
// daemon ("unix:path=/run/user/1000/ibus/dbus-xyz,guid=..."). The connection
// is private to the caller; close it with Close. As with Connect, ctx bounds the wait for
// the connection (the dial, the authentication and the Hello), and nothing else: the
// connection does not end with it, so that a caller can still use it, to destroy what it
// made there, after its own context ended. It fails with DBusAddressDialFailed,
// DBusAddressAuthFailed or DBusAddressHelloFailed, and with DBusConnectFailed when ctx
// ends first.
//
// Flutter: no counterpart
func ConnectAddress(ctx context.Context, address string) (Bus, error) {
	conn, err := dialWithoutContext(ctx, func(connCtx context.Context) (*godbus.Conn, error) {
		conn, err := godbus.Dial(address, godbus.WithContext(connCtx))
		if err != nil {
			return nil, errors.NewErr(tagDBusAddressDialFailed, err).SetMetadata("address", address)
		}
		if err := conn.Auth(nil); err != nil {
			_ = conn.Close() // the authentication error is the one to report
			return nil, errors.NewErr(tagDBusAddressAuthFailed, err).SetMetadata("address", address)
		}
		if err := conn.Hello(); err != nil {
			_ = conn.Close() // the hello error is the one to report
			return nil, errors.NewErr(tagDBusAddressHelloFailed, err).SetMetadata("address", address)
		}
		return conn, nil
	})
	if err != nil {
		if appErr, ok := errors.FromError(err); ok && appErr.Tag == TagConnectFailed {
			_ = appErr.SetMetadata("address", address) // adds to the error in place
		}
		return nil, err
	}
	return &sessionBus{conn: conn}, nil
}

// The tags of the errors that this file makes (rm4n0s/errors, R5).
const (
	tagDBusAddressAuthFailed  = "DBusAddressAuthFailed"
	tagDBusAddressDialFailed  = "DBusAddressDialFailed"
	tagDBusAddressHelloFailed = "DBusAddressHelloFailed"
	tagDBusCallFailed         = "DBusCallFailed"
	tagDBusCloseFailed        = "DBusCloseFailed"
	tagDBusEmitFailed         = "DBusEmitFailed"
	tagDBusExportFailed       = "DBusExportFailed"
	tagDBusNameTaken          = "DBusNameTaken"
	tagDBusReleaseNameFailed  = "DBusReleaseNameFailed"
	tagDBusRequestNameFailed  = "DBusRequestNameFailed"
	tagDBusSubscribeFailed    = "DBusSubscribeFailed"
)
