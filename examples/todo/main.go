// Command todo is a to-do list in a table. A field and an Add button at the top add a
// task; each row of the DataTable has a checkbox that marks the task done, its title, and an
// Edit and a Delete button. Edit opens a dialog with the title in a text field, and Delete
// removes the row. The list is kept with package prefs (the settings of the app, where Flutter's
// shared_preferences keeps them), so it is there when the app starts again; the first start shows
// three tasks to begin with. It uses package material, imported as m, and package prefs.
//
// Run it with: go run ./examples/todo
//
// On Windows: go run ./cmd/glutter-windows run ./examples/todo (under Wine on Linux, headless with
// -headless; GLUTTER_BACKEND is win32 there). Nothing of this example is missing on Windows.
//
// Environment: GLUTTER_BACKEND=x11|wayland (Linux) or win32 (Windows), GLUTTER_SCREENSHOT=<file.png>,
// GLUTTER_SCREENSHOT_AFTER=<duration>.
package main

import (
	"context"
	"encoding/json"
	"log"
	"log/slog"
	"math"
	"strconv"
	"strings"

	m "github.com/rm4n0s/glutter/material"
	"github.com/rm4n0s/glutter/prefs"
)

// tasksKey is the setting that keeps the list: one JSON object a task.
const tasksKey = "tasks"

// storedTask is a task as the setting keeps it.
type storedTask struct {
	Title string `json:"title"`
	Done  bool   `json:"done"`
}

func main() {
	err := m.RunApp(NewTodoApp(), m.RunAppOpts{
		AppID:  "dev.glutter.todo",
		Window: m.WindowConfig{Title: "To-do", Size: m.Size{Width: 560, Height: 520}},
	})
	if err != nil {
		log.Fatal(err)
	}
}

// Task is one row of the table.
type Task struct {
	ID    int
	Title string
	Done  bool
}

// TodoApp is the Material app around the page.
type TodoApp struct{ m.StatelessWidget }

// NewTodoApp creates the app.
func NewTodoApp() *TodoApp { return &TodoApp{} }

// Build builds the app.
func (a *TodoApp) Build(m.BuildContext) m.Widget {
	return m.NewMaterialApp(m.MaterialAppOpts{
		Title:                      "To-do",
		Theme:                      m.NewThemeData(m.ThemeDataOpts{ColorSchemeSeed: m.Some(m.Colors.Indigo.Primary)}),
		DebugShowCheckedModeBanner: m.Some(false),
		Home:                       NewTodoPage(),
	})
}

// TodoPage holds the list of tasks.
type TodoPage struct{ m.StatefulWidget }

// NewTodoPage creates the page, with three tasks to start with.
func NewTodoPage(opts ...m.WidgetOpts) *TodoPage {
	return &TodoPage{StatefulWidget: m.NewStatefulWidgetBase(opts...)}
}

// CreateState creates the state.
func (p *TodoPage) CreateState() m.State { return &todoPageState{} }

type todoPageState struct {
	m.StateOf[*TodoPage]
	tasks  []*Task
	nextID int
	field  *m.TextEditingController
	// changed says that the user changed the list before the saved one was read: the saved one is then not shown.
	changed bool
}

func (s *todoPageState) InitState() {
	s.field = m.NewTextEditingController()
	for _, title := range []string{"Buy milk", "Write the report", "Call the bank"} {
		s.tasks = append(s.tasks, &Task{ID: s.nextID, Title: title})
		s.nextID++
	}
	s.load()
}

// load reads the saved list and shows it in the place of the first one.
func (s *todoPageState) load() {
	p := prefs.Async(s.Context())
	var saved []string
	var found bool
	s.GoErr(func(ctx context.Context) error {
		var err error
		saved, found, err = p.GetStringList(ctx, tasksKey)
		return err
	}, func(err error) {
		if err != nil {
			slog.Warn("the saved tasks could not be read", "err", err)
			return
		}
		if !found || s.changed {
			return
		}
		s.SetState(func() {
			s.tasks = s.tasks[:0]
			for _, item := range saved {
				var st storedTask
				if json.Unmarshal([]byte(item), &st) != nil {
					continue
				}
				s.tasks = append(s.tasks, &Task{ID: s.nextID, Title: st.Title, Done: st.Done})
				s.nextID++
			}
		})
	})
}

// save writes the list, after each change of it.
func (s *todoPageState) save() {
	s.changed = true
	items := make([]string, 0, len(s.tasks))
	for _, t := range s.tasks {
		b, err := json.Marshal(storedTask{Title: t.Title, Done: t.Done})
		if err != nil {
			continue
		}
		items = append(items, string(b))
	}
	p := prefs.Async(s.Context())
	s.GoErr(func(ctx context.Context) error { return p.SetStringList(ctx, tasksKey, items) }, func(err error) {
		if err != nil {
			slog.Warn("the tasks could not be saved", "err", err)
		}
	})
}

func (s *todoPageState) Dispose() { s.field.Dispose() }

// add appends a task with the text of the field, unless it is blank.
func (s *todoPageState) add() {
	title := strings.TrimSpace(s.field.Text())
	if title == "" {
		return
	}
	s.SetState(func() {
		s.tasks = append(s.tasks, &Task{ID: s.nextID, Title: title})
		s.nextID++
		s.field.SetText("")
	})
	s.save()
}

// remove deletes the task.
func (s *todoPageState) remove(t *Task) {
	s.SetState(func() {
		for i, other := range s.tasks {
			if other == t {
				s.tasks = append(s.tasks[:i], s.tasks[i+1:]...)
				return
			}
		}
	})
	s.save()
}

// edit opens the dialog for the task and renames it with the answer: a blank or cancelled
// answer leaves the title as it is. The dialog's result comes from a channel, which a
// goroutine of the state waits on.
func (s *todoPageState) edit(t *Task) {
	result := m.ShowDialog[string](s.Context(), func(bc m.BuildContext) m.Widget { return NewEditDialog(t.Title) })
	s.Go(func(ctx context.Context) {
		select {
		case title, ok := <-result:
			if !ok {
				return
			}
			title = strings.TrimSpace(title)
			if title == "" {
				return
			}
			s.SetState(func() {
				t.Title = title
				s.save()
			})
		case <-ctx.Done():
		}
	})
}

func (s *todoPageState) Build(bc m.BuildContext) m.Widget {
	columns := []m.DataColumn{
		m.NewDataColumn(m.NewText("Done")),
		m.NewDataColumn(m.NewText("Task")),
		m.NewDataColumn(m.NewText("Actions")),
	}
	rows := make([]m.DataRow, len(s.tasks))
	for i, t := range s.tasks {
		rows[i] = m.NewDataRow([]m.DataCell{
			m.NewDataCell(m.NewCheckbox(m.Some(t.Done), func(v m.Opt[bool]) {
				s.SetState(func() { t.Done = v.OrElse(false) })
				s.save()
			})),
			m.NewDataCell(m.NewText(t.Title, m.TextOpts{Style: titleStyle(bc, t)})),
			m.NewDataCell(m.NewRow([]m.Widget{
				m.NewIconButton(func() { s.edit(t) }, m.NewIcon(m.Icons.Edit()), m.IconButtonOpts{Tooltip: "Edit"}),
				m.NewIconButton(func() { s.remove(t) }, m.NewIcon(m.Icons.Delete()), m.IconButtonOpts{Tooltip: "Delete"}),
			})),
		}, m.DataRowOpts{Key: m.NewValueKey(t.ID)})
	}
	remaining := 0
	for _, t := range s.tasks {
		if !t.Done {
			remaining++
		}
	}
	return m.NewScaffold(m.ScaffoldOpts{
		AppBar: m.NewAppBar(m.AppBarOpts{Title: m.NewText("To-do: " + strconv.Itoa(remaining) + " left")}),
		Body: m.NewPadding(m.NewEdgeInsetsAll(16), m.NewColumn([]m.Widget{
			m.NewRow([]m.Widget{
				m.NewExpanded(m.NewTextField(m.TextFieldOpts{
					Controller:  s.field,
					Decoration:  &m.InputDecoration{LabelText: m.Some("New task")},
					OnSubmitted: func(string) { s.add() },
				})),
				m.NewSizedBox(nil, m.SizedBoxOpts{Width: m.Some(12.0)}),
				m.NewFilledButton(s.add, m.NewText("Add")),
			}),
			m.NewSizedBox(nil, m.SizedBoxOpts{Height: m.Some(16.0)}),
			m.NewExpanded(m.NewSingleChildScrollView(
				m.NewSizedBox(m.NewDataTable(columns, rows), m.SizedBoxOpts{Width: m.Some(math.Inf(1))}))),
		})),
	})
}

// titleStyle crosses out the title of a task that is done.
func titleStyle(bc m.BuildContext, t *Task) *m.TextStyle {
	style := m.ThemeOf(bc).TextTheme.BodyLarge
	if !t.Done {
		return style
	}
	return style.CopyWith(m.TextStyleCopy{Decoration: m.Some(m.TextDecorationLineThrough)})
}

// EditDialog asks for the new title of a task and pops with it.
type EditDialog struct {
	m.StatefulWidget
	title string
}

// NewEditDialog creates the dialog, with the current title in the field.
func NewEditDialog(title string, opts ...m.WidgetOpts) *EditDialog {
	return &EditDialog{StatefulWidget: m.NewStatefulWidgetBase(opts...), title: title}
}

// Title is the title that the field starts with.
func (d *EditDialog) Title() string { return d.title }

// CreateState creates the state.
func (d *EditDialog) CreateState() m.State { return &editDialogState{} }

type editDialogState struct {
	m.StateOf[*EditDialog]
	field *m.TextEditingController
}

func (s *editDialogState) InitState() { s.field = m.NewTextEditingController(s.Widget().Title()) }

func (s *editDialogState) Dispose() { s.field.Dispose() }

func (s *editDialogState) Build(bc m.BuildContext) m.Widget {
	save := func() { m.NavigatorPop(bc, s.field.Text()) }
	return m.NewAlertDialog(m.AlertDialogOpts{
		Title: m.NewText("Edit task"),
		Content: m.NewTextField(m.TextFieldOpts{
			Controller:  s.field,
			Autofocus:   true,
			OnSubmitted: func(string) { save() },
		}),
		Actions: []m.Widget{
			m.NewTextButton(func() { m.NavigatorPop(bc) }, m.NewText("Cancel")),
			m.NewTextButton(save, m.NewText("Save")),
		},
	})
}
