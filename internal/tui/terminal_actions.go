package tui

type TerminalAction struct {
	Name    string
	Args    []string
	Options map[string]string
	Meta    map[string]string
}
