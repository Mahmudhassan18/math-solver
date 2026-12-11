package engine

func Solve(input string) Result {
	return Result{Type: "solve", Input: input, Status: "refused", Message: "not yet", Steps: []Step{}, Assume: []string{}}
}
func Derive(input string) Result {
	return Result{Type: "derive", Input: input, Status: "refused", Message: "not yet", Steps: []Step{}, Assume: []string{}}
}
