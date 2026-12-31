//go:build goip_write

package parityrun

import (
	"fmt"
	"strings"
)

const tryWord = "try"

// stepForm is one Setup keyword: its usage, the word counts it takes, the
// keyword included (most 0 means no limit), and how it runs.
type stepForm struct {
	usage       string
	least, most int
	run         func(r *Runner, ns string, words []string) (int, error)
}

// helperStep is a form that xtcp2-nlcap runs as `<sub> <ns> <subdir> WORDS`.
func helperStep(sub, usage string, least, most int) stepForm {
	return stepForm{usage, least, most, func(r *Runner, ns string, w []string) (int, error) {
		return r.rc(fmt.Sprintf("%s %s %s %s %s", nlcap, sub, ns, subdir, strings.Join(w[1:], " ")))
	}}
}

// stepForms are the Setup steps that are not an ip command. `try` is not
// here: step peels it off first.
//
// peer makes a namespace from the root and, given an ID, that nsid in the
// row's namespace. modules loads kernel-wide, so table order keeps such rows
// after those it would change. tunhold's and mrt's helpers live on until the
// namespace's next ns-add or ns-del.
var stepForms = map[string]stepForm{
	"sysctl": helperStep("sysctl", "sysctl KEY VALUE", 3, 3),
	"netnsid": {"netnsid ID", 2, 2, func(r *Runner, ns string, w []string) (int, error) {
		return r.topo(ns, "netns", "set", ns, w[1])
	}},
	"peer":   {"peer NAME ?ID?", 2, 3, runPeer},
	"tcp":    helperStep("tcp", "tcp SERVER CLIENT", 3, 3),
	"frames": helperStep("frames", "frames DEV COUNT BYTES", 4, 4),
	"hmac":   helperStep("hmac", "hmac KEYID ALGO SECRET", 4, 4),
	"modules": {"modules NAME...", 2, 0, func(r *Runner, _ string, w []string) (int, error) {
		return r.rc(fmt.Sprintf("%s modules %s %s", nlcap, subdir, strings.Join(w[1:], " ")))
	}},
	"tunhold": helperStep("tunhold", "tunhold DEV FLAGS ?xns?", 3, 4),
	"tunhold-stop": {"tunhold-stop", 1, 1, func(r *Runner, _ string, _ []string) (int, error) {
		return r.rc(nlcap + " tunhold-stop")
	}},
	"mrt": helperStep("mrt", "mrt 4|6 TABLE DEVS ?MFC...?", 4, 0),
	"smcroute": {"smcroute CONF-LINE", 1, 0, func(r *Runner, ns string, w []string) (int, error) {
		return r.rc(fmt.Sprintf("%s mroute-start %s %s '%s'", nlcap, ns, subdir, strings.Join(w[1:], " ")))
	}},
}

func runPeer(r *Runner, ns string, w []string) (int, error) {
	// No peer by that name yet is the usual case, not a failure.
	if _, err := r.rc("ip netns del " + w[1]); err != nil {
		return NoExit, err
	}
	rc, err := r.rc("ip netns add " + w[1])
	if err != nil || rc != 0 || len(w) == 2 {
		return rc, err
	}
	return r.topo(ns, "netns", "set", w[1], w[2])
}

// check says what is wrong with a step's word count, or "".
func (f stepForm) check(words []string) string {
	if len(words) < f.least || (f.most > 0 && len(words) > f.most) {
		return fmt.Sprintf("a %s step is {%s}: %s", words[0], f.usage, strings.Join(words, " "))
	}
	return ""
}

// step runs one Setup step in ns; 0 when it applied.
//
// `try STEP` tolerates STEP's failure, as a kselftest's `[cmd, [1, 2, 255]]`
// does, and records its exit status so the report can name a row whose sides
// ran different setups. A STEP with no exit status is refused instead: it may
// still have been at work when it was stopped.
func (r *Runner) step(ns, step string) (int, error) {
	words := strings.Fields(step)
	if len(words) == 0 {
		r.logf("setup: an empty step")
		return 1, nil
	}
	if words[0] != tryWord {
		return r.plainStep(ns, words, true)
	}
	inner := words[1:]
	if len(inner) == 0 || inner[0] == tryWord {
		r.logf("setup: a try step is {try STEP}, STEP not a try: %s", step)
		return 1, nil
	}
	rc, err := r.plainStep(ns, inner, false)
	if err != nil {
		return rc, err
	}
	if rc < 0 {
		r.logf("setup: a try step reported no exit code: %s", strings.Join(inner, " "))
		return 1, nil
	}
	r.tried = append(r.tried, rc)
	if rc != 0 {
		r.logf("setup: tolerated rc %d: %s", rc, strings.Join(inner, " "))
	}
	return 0, nil
}

// plainStep runs a step that is not a try. listed says whether a refused ip
// step goes on the report's list, which a tolerated one does not.
func (r *Runner) plainStep(ns string, words []string, listed bool) (int, error) {
	form, ok := stepForms[words[0]]
	if !ok {
		if listed {
			return r.topo(ns, words...)
		}
		return r.rc(topoCommand(ns, words))
	}
	if bad := form.check(words); bad != "" {
		r.logf("setup: %s", bad)
		return 1, nil
	}
	return form.run(r, ns, words)
}

func topoCommand(ns string, words []string) string {
	return fmt.Sprintf("%s topo %s %s %s", nlcap, ns, subdir, strings.Join(words, " "))
}

// topo runs one ip step and lists it as refused when it fails.
func (r *Runner) topo(ns string, words ...string) (int, error) {
	rc, err := r.rc(topoCommand(ns, words))
	if err == nil && rc != 0 {
		refused := fmt.Sprintf("ip -n %s %s", ns, strings.Join(words, " "))
		r.res.Refused = append(r.res.Refused, refused)
		r.logf("topology step refused: %s", refused)
	}
	return rc, err
}
