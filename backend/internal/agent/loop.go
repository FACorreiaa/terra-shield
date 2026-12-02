package agent

import (
	"context"
	"errors"
	"strings"

	"shield/internal/agent/llm"
	"shield/internal/agent/tools"
)

// lastStepNote is added after the tool results of the step before the
// last one, so the model answers with what it has.
const lastStepNote = "Tool limit reached: answer now with what you have, without calling more tools."

var (
	// errSteps: the model kept calling tools after the last-step note.
	errSteps = errors.New("agent: step limit")
	// errClient: an event could not reach the client.
	errClient = errors.New("agent: client gone")
	// errEmpty: the model finished without a word.
	errEmpty = errors.New("agent: empty answer")
)

// loopResult is what a turn produced, complete or not. Usage counts every
// step sent, whatever happened after: the budget pays for all of them.
type loopResult struct {
	Text     string // every text delta of the turn
	Usage    llm.Usage
	Streamed bool // text reached the client
	// lastContext is the input size of the last step: the conversation's
	// size for the growth cap.
	lastContext int64
}

// runLoop runs one turn: model steps and tool calls, one at a time and in
// order, until the model answers or maxSteps model calls are spent. Every
// event goes through emit on this goroutine.
func runLoop(ctx context.Context, sess llm.Session, reg *tools.Registry, turn *tools.Turn, maxSteps int, emit Emit) (loopResult, error) {
	var res loopResult
	var text strings.Builder
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var clientErr error
	onText := func(delta string) {
		if delta == "" || clientErr != nil {
			return
		}
		if err := emit(textEvent(delta)); err != nil {
			clientErr = err
			cancel()
			return
		}
		text.WriteString(delta)
		res.Streamed = true
	}
	specs := reg.Specs()

	for step := 0; step < maxSteps; step++ {
		out, err := sess.Step(ctx, specs, onText)
		res.Usage.Add(out.Usage)
		if n := out.Usage.InputTokens + out.Usage.CacheReadTokens + out.Usage.CacheWriteTokens; n > 0 {
			res.lastContext = n
		}
		res.Text = text.String()
		if clientErr != nil {
			return res, errors.Join(errClient, clientErr)
		}
		if err != nil {
			return res, err
		}
		if out.Stop != llm.StopToolUse || len(out.Calls) == 0 {
			if strings.TrimSpace(res.Text) == "" {
				return res, errEmpty
			}
			return res, nil
		}
		if step == maxSteps-1 {
			return res, errSteps
		}

		results := make([]llm.ToolResult, 0, len(out.Calls))
		for _, call := range out.Calls {
			if err := emit(toolEvent(call.Name, "started")); err != nil {
				return res, errors.Join(errClient, err)
			}
			r := reg.Run(ctx, turn, call)
			if err := turn.Err(); err != nil {
				return res, errors.Join(errClient, err)
			}
			if err := ctx.Err(); err != nil {
				return res, err
			}
			status := "done"
			if r.IsError {
				status = "error"
			}
			if err := emit(toolEvent(call.Name, status)); err != nil {
				return res, errors.Join(errClient, err)
			}
			results = append(results, r)
		}
		note := ""
		if step == maxSteps-2 {
			note = lastStepNote
		}
		sess.AddToolResults(results, note)
	}
	return res, errSteps // maxSteps < 1
}
