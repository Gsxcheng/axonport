//go:build !windows && !darwin

package dial

func system(string) string { return "" }
