package agent

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"shield/internal/agent/llm"
	"shield/internal/agent/tools"
)

// lastStepNote is added after the tool results of the step before the
// last one, so the model answers with what it has.
const lastStepNote = "Tool limit reached: answer now with what you have, without calling more tools, events_highlight included."

// emptyNote asks once more after a reply with nothing in it. The API
// sometimes ends a turn empty, an answer written next to a lookup the
// likeliest, and its documented last resort is a user message asking to
// go on. Neutral words, so the answer does not talk about its silence.
const emptyNote = "Please answer the question now."

var (
	// errSteps: the model kept calling tools after the last-step note.
	errSteps = errors.New("agent: step limit")
	// errClient: an event could not reach the client.
	errClient = errors.New("agent: client gone")
	// errEmpty: the model finished without a word.
	errEmpty = errors.New("agent: empty answer")
)

// maxCallsPerStep bounds the tool calls of one model reply: the step limit
// alone would let one reply run any number of queries.
const maxCallsPerStep = 8

// loopResult is what a turn produced, complete or not. Usage counts every
// step sent, whatever happened after: the budget pays for all of them.
type loopResult struct {
	Text     string // every text delta of the turn
	Usage    llm.Usage
	Streamed bool // text reached the client
	// Asked: an empty reply was followed by emptyNote.
	Asked bool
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
	acting := false // the last step only drove the client's map and filters
	asked := false  // emptyNote was sent this turn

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
			// A model may end on its actions: "zoom to Lisbon" needs no
			// words, and an answer can come with its highlight. Ending in
			// silence after a lookup is no answer, whatever came before it.
			if strings.TrimSpace(out.Text) == "" && (!acting || !turn.Acted() && strings.TrimSpace(res.Text) == "") {
				if asked || step == maxSteps-1 {
					return res, errEmpty
				}
				asked, res.Asked = true, true
				// Text before the silence may be the answer itself: the
				// client drops it, so the answer to come is not doubled.
				if strings.TrimSpace(res.Text) != "" {
					if err := emit(resetEvent()); err != nil {
						return res, errors.Join(errClient, err)
					}
					text.Reset()
					res.Text, res.Streamed = "", false
				}
				ask := emptyNote
				if step == maxSteps-2 {
					ask += " " + lastStepNote
				}
				sess.AddUser(ask)
				continue
			}
			return res, nil
		}
		if step == maxSteps-1 {
			return res, errSteps
		}

		acting = true
		results := make([]llm.ToolResult, 0, len(out.Calls))
		for i, call := range out.Calls {
			acting = acting && reg.IsAction(call.Name)
			if i >= maxCallsPerStep {
				results = append(results, tools.Refuse(call, fmt.Sprintf("not run: at most %d tool calls at a time", maxCallsPerStep)))
				continue
			}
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
