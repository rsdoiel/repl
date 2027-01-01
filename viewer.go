package repl

import tea "charm.land/bubbletea/v2"

/** Viewer is a rectangle of the screen with its own key bindings, which apply
 * when it has the focus.
 * The Repl's output and input are viewers. A later version will wrap a
 * tea.Model as one.
 *
 * Example:
 *   var v repl.Viewer // SetSize, then Update and View
 */
type Viewer interface {
	// SetSize gives the viewer its width and height in cells.
	SetSize(width, height int)
	// SetFocus says whether the viewer gets the keys.
	SetFocus(focused bool)
	// Update handles a paste, the wheel, or a typed character no key binding
	// took.
	Update(msg tea.Msg) tea.Cmd
	// View draws at most the size given, rows separated by newlines.
	View() string
	// Cursor is where the terminal cursor goes, relative to the viewer, or nil.
	Cursor() *tea.Cursor
}
