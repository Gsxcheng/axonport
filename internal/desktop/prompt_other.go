//go:build !windows

package desktop

// Prompt asks the user in a window of its own.
func Prompt(Question, <-chan struct{}) (string, error) { return "", ErrNoPrompt }

func Chinese() bool { return true }
