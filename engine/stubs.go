package engine

func Derive(input string) Result {
	return Result{Type: "derive", Input: input, Status: "refused", Message: "not yet", Steps: []Step{}, Assume: []string{}}
}
