package viewmodel

import toolpkg "lingzhu/internal/workspace/tool"

// ShellTimedOut reports whether a shell result timed out.
func ShellTimedOut(output string) bool { return toolpkg.ShellTimedOut(output) }

// ShellExit reads a shell result's exit code.
func ShellExit(output string) (int, bool) { return toolpkg.ShellExit(output) }

// DiffStats reads a diff's path and changed line counts.
func DiffStats(diff string) (string, int, int) { return toolpkg.DiffStats(diff) }
