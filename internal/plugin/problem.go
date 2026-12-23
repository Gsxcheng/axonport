package plugin

// Problem is an error worded for the person at the page, in both languages.
type Problem struct{ Say Text }

func (p *Problem) Error() string { return p.Say["en"] }

func problem(zh, en string) error { return NewProblem(zh, en) }

// NewProblem makes an error that the page shows in its own language.
func NewProblem(zh, en string) error { return &Problem{Text{"zh": zh, "en": en}} }
