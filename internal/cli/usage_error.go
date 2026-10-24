package cli

import "regexp"

// helpHint follows every usage error instead of the whole help.
const helpHint = "See 'k4s --help' for usage."

// The flag package's own error lines. It writes every flag with one dash,
// "-theme", which next to a help that says --theme reads as a typo.
var (
	undefinedFlag = regexp.MustCompile(`^flag provided but not defined: -(.+)$`)
	invalidValue  = regexp.MustCompile(`^invalid value (".*") for flag -([^:]+): (.*)$`)
	invalidSwitch = regexp.MustCompile(`^invalid boolean value (".*") for -([^:]+): `)
	missingValue  = regexp.MustCompile(`^flag needs an argument: -(.+)$`)
)

// usageError is what Parse prints for err, a parse error of the flag
// package: "k4s: " and the error with each flag named as the help names
// it, then helpHint.
func usageError(err error) string {
	return "k4s: " + reword(err.Error()) + "\n" + helpHint + "\n"
}

// reword is a flag package error line in k4s's words; a line it does not
// know stays as it is.
func reword(msg string) string {
	if m := undefinedFlag.FindStringSubmatch(msg); m != nil {
		return "unknown flag " + dashed(m[1])
	}
	if m := invalidValue.FindStringSubmatch(msg); m != nil {
		return "invalid value " + m[1] + " for " + dashed(m[2]) + ": " + m[3]
	}
	if m := invalidSwitch.FindStringSubmatch(msg); m != nil {
		return "invalid value " + m[1] + " for " + dashed(m[2]) + ": want true or false"
	}
	if m := missingValue.FindStringSubmatch(msg); m != nil {
		return dashed(m[1]) + " needs a value"
	}
	return msg
}

// dashed is a flag name as the help writes it: one dash for a letter,
// two for a word.
func dashed(name string) string {
	if len(name) == 1 {
		return "-" + name
	}
	return "--" + name
}
