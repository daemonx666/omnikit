package desktop

// Service exposes Desktop to the front end.
type Service struct{ D *Desktop }

// NewService returns the bound service.
func NewService(d *Desktop) *Service { return &Service{D: d} }

// DesktopShortcuts reports every global shortcut action and whether it is registered.
func (s *Service) DesktopShortcuts() []ShortcutStatus { return s.D.Status() }

// DesktopTrigger runs an action ("palette", "screenshot", ...) as if its shortcut was pressed.
func (s *Service) DesktopTrigger(action string) error { return s.D.Trigger(action) }

// DesktopShowMain brings the main window forward and opens route ("" keeps the current page).
// If toolId is set, text is handed to that tool when it opens.
func (s *Service) DesktopShowMain(route, toolID, text string) {
	var in *Handoff
	if toolID != "" {
		in = &Handoff{ToolID: toolID, Text: text}
	}
	s.D.ShowMain(route, in)
}

// DesktopHideFloat hides the floating window name.
func (s *Service) DesktopHideFloat(name string) { s.D.HideFloat(name) }

// DesktopFloatData returns the data last sent to the floating window name.
func (s *Service) DesktopFloatData(name string) any { return s.D.FloatData(name) }

// DesktopSetLocale sets the language of the menu bar / tray menu ("zh-CN" or "en").
func (s *Service) DesktopSetLocale(locale string) { s.D.SetLocale(locale) }
