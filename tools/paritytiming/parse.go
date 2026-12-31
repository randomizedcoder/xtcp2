package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// noTime is a guest time the driver never read: the command timed out.
const noTime int64 = -1

// command is one command typed into the guest's console.
type command struct {
	hostStart, hostEnd   int64
	guestStart, guestEnd int64
	rc                   int
	text                 string
}

// mark is a change of stage in the driver; the row fields are set only for
// the stage "row".
type mark struct {
	at         int64
	stage      string
	slug, kind string
	setup      int
}

// stamp is one phase's end, by the guest's clock.
type stamp struct {
	at    int64
	phase string
}

// runLog is a whole timing log. cutOff says the last line had no newline and
// was dropped.
type runLog struct {
	commands []command
	marks    []mark
	stamps   []stamp
	cutOff   bool
}

const stageRow = "row"

var (
	errFields = errors.New("wrong number of fields")
	errKind   = errors.New("unknown line kind")
	errNumber = errors.New("bad number")
)

// parse reads a timing log. A last line without its newline may be cut short
// anywhere, so it is dropped; any other line it can't read is an error.
func parse(text string) (*runLog, error) {
	lg := &runLog{}
	lines := strings.Split(text, "\n")
	last := len(lines) - 1
	lg.cutOff = lines[last] != ""
	for i, line := range lines[:last] {
		if err := lg.add(strings.Split(line, "\t")); err != nil {
			return nil, fmt.Errorf("line %d: %w: %q", i+1, err, line)
		}
	}
	return lg, nil
}

func (lg *runLog) add(f []string) error {
	switch f[0] {
	case "cmd":
		return lg.addCommand(f)
	case "mark":
		return lg.addMark(f)
	case "s":
		if len(f) != 3 {
			return errFields
		}
		at, err := micros(f[1])
		if err != nil {
			return err
		}
		lg.stamps = append(lg.stamps, stamp{at: at, phase: f[2]})
		return nil
	}
	return errKind
}

func (lg *runLog) addCommand(f []string) error {
	if len(f) != 8 {
		return errFields
	}
	var c command
	for _, t := range []struct {
		to       *int64
		text     string
		optional bool
	}{
		{&c.hostStart, f[2], false},
		{&c.hostEnd, f[3], false},
		{&c.guestStart, f[4], true},
		{&c.guestEnd, f[5], true},
	} {
		if t.optional && t.text == "-" {
			*t.to = noTime
			continue
		}
		v, err := micros(t.text)
		if err != nil {
			return err
		}
		*t.to = v
	}
	rc, err := strconv.Atoi(f[6])
	if err != nil {
		return errNumber
	}
	c.rc = rc
	c.text = f[7]
	lg.commands = append(lg.commands, c)
	return nil
}

func (lg *runLog) addMark(f []string) error {
	if len(f) < 3 {
		return errFields
	}
	at, err := micros(f[1])
	if err != nil {
		return err
	}
	m := mark{at: at, stage: f[2]}
	want := 3
	if m.stage == stageRow {
		want = 6
	}
	if len(f) != want {
		return errFields
	}
	if m.stage == stageRow {
		m.slug, m.kind = f[3], f[4]
		if m.setup, err = strconv.Atoi(f[5]); err != nil || m.setup < 0 {
			return errNumber
		}
	}
	lg.marks = append(lg.marks, m)
	return nil
}

func micros(s string) (int64, error) {
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil || v < 0 {
		return 0, errNumber
	}
	return v, nil
}
