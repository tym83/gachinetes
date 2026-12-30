// Gachi-labs is the engine of the browser labs: the tape, the referee, the
// belts, the budgets and Aniki, as the programs of Gachinetes have them,
// behind one function that takes and returns JSON.
package main

import (
	"encoding/json"
	"fmt"
)

// request is what a page asks.
type request struct {
	Lab     string            `json:"lab"`
	Op      string            `json:"op"`
	Command string            `json:"command,omitempty"`
	Files   map[string]string `json:"files,omitempty"`
	File    string            `json:"file,omitempty"`
}

// reply is a command's output.
type reply struct {
	Output  string `json:"output"`
	Failed  bool   `json:"failed"`
	Missing string `json:"missing"`
}

// shown hands an error of the project's packages to the learner word for word,
// as the commands print it. Its text is part of the exercise.
func shown(err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w", err)
}

type labs struct{ rewind *rewindLab }

func (l *labs) answer(in string) (string, error) {
	var r request
	if err := json.Unmarshal([]byte(in), &r); err != nil {
		return "", fmt.Errorf("read the request: %w", err)
	}
	var out any
	var err error
	switch r.Lab {
	case "rewind":
		if l.rewind == nil || r.Op == "reset" {
			l.rewind = newRewindLab()
		}
		a := reply{}
		if r.Op == "run" {
			text, failure := l.rewind.run(r.Command, r.Files)
			a.Output, a.Failed = text, failure != nil
			if failure != nil {
				a.Output += failure.Error()
			}
		}
		a.Missing = l.rewind.check()
		out = a
	case "bout":
		out, err = bout(r.File)
	case "belt":
		out, err = belt(r.File)
	case "bucks":
		out, err = threeHundred(r.File)
	case "aniki":
		out, err = mentor(r.File)
	default:
		err = fmt.Errorf("there is no lab %q", r.Lab)
	}
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(out)
	if err != nil {
		return "", fmt.Errorf("write the answer: %w", err)
	}
	return string(raw), nil
}
