//go:build !windows

package dial

func system(string) string { return "" }
