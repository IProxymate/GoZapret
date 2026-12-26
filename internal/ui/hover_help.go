package ui

import (
	"strings"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
)

type helpButton struct {
	widget.Button
	message string
	tip     *widget.Card
	layer   *fyne.Container
}

type stackLayout = fyne.Layout

// Mark the stack so help buttons never clear an unrelated layout.
type hintStack struct {
	stackLayout
	layer *fyne.Container
}

// A separate layer keeps the button under the pointer while a hint is visible.
// Use the returned stack as the window content.
func withHints(content fyne.CanvasObject) fyne.CanvasObject {
	layer := container.NewWithoutLayout()
	return container.New(&hintStack{layout.NewStackLayout(), layer}, content, layer)
}

func hoverHelp(message string) fyne.CanvasObject {
	h := &helpButton{message: message}
	h.Text = "?"
	h.Importance = widget.LowImportance
	h.OnTapped = h.show
	h.ExtendBaseWidget(h)
	return h
}

func (h *helpButton) show() {
	if h.tip != nil && len(h.layer.Objects) > 0 && h.layer.Objects[0] == h.tip {
		return
	}
	driver := fyne.CurrentApp().Driver()
	c := driver.CanvasForObject(h)
	if c == nil {
		return
	}
	root, ok := c.Content().(*fyne.Container)
	if !ok {
		return
	}
	stack, ok := root.Layout.(*hintStack)
	if !ok {
		return
	}
	layer := stack.layer
	width := min(float32(335), layer.Size().Width-40)
	var lines []string
	line := ""
	for _, word := range strings.Fields(h.message) {
		next := strings.TrimSpace(line + " " + word)
		if line != "" && fyne.MeasureText(next, theme.TextSize(), fyne.TextStyle{}).Width > width {
			lines = append(lines, line)
			line = word
		} else {
			line = next
		}
	}
	label := widget.NewLabel(strings.Join(append(lines, line), "\n"))
	layer.RemoveAll()
	h.layer = layer
	h.tip = widget.NewCard("", "", label)
	h.tip.Resize(h.tip.MinSize())
	offset := h.Size().Height + 3
	pos := driver.AbsolutePositionForObject(h).Subtract(driver.AbsolutePositionForObject(layer))
	if pos.Y+offset+h.tip.Size().Height > layer.Size().Height {
		offset = -h.tip.Size().Height - 3
	}
	h.tip.Move(fyne.NewPos(max(0, min(pos.X, layer.Size().Width-h.tip.Size().Width)), max(0, pos.Y+offset)))
	layer.Add(h.tip)
}

func (h *helpButton) dismiss() {
	if h.tip != nil {
		h.layer.Remove(h.tip)
		h.layer = nil
		h.tip = nil
	}
}

func (h *helpButton) MouseIn(e *desktop.MouseEvent) { h.Button.MouseIn(e); h.show() }
func (h *helpButton) MouseOut()                     { h.Button.MouseOut(); h.dismiss() }
func (h *helpButton) FocusLost()                    { h.Button.FocusLost(); h.dismiss() }
func (h *helpButton) TypedKey(e *fyne.KeyEvent) {
	switch e.Name {
	case fyne.KeyEscape:
		h.dismiss()
	case fyne.KeyReturn, fyne.KeyEnter:
		if !h.Disabled() {
			h.OnTapped()
		}
	default:
		h.Button.TypedKey(e)
	}
}

func hintIcon(hint string, icon fyne.Resource, action func()) *helpButton {
	b := &helpButton{message: hint}
	b.Icon = icon
	b.Importance = widget.LowImportance
	b.OnTapped = func() { b.dismiss(); action() }
	b.ExtendBaseWidget(b)
	return b
}
