//go:build goip_write

// Package parityrun runs the parity table's rows inside the guest: for each
// row, its Setup and its ip, goip, ip captures through xtcp2-nlcap.
//
// It is the row loop of the parity harness (docs/netlink/goip-parity-workers.md).
// scripts/goip-parity.exp boots the guest, builds the shared topology, starts
// this, and runs `goip-parity compare` afterwards. It is apart from
// internal/goipparity because the comparator must stay unable to open a
// socket, and this starts programs that do.
package parityrun

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/randomizedcoder/xtcp2/internal/goipparity"
)

const (
	nlcap = "xtcp2-nlcap"
	// subdir is the capture set's directory under xtcp2-nlcap's.
	subdir = "parity"
	// rowNS is the namespace a row with a Setup, a write or a monitor gets,
	// made again for every side of a write or monitor row.
	rowNS = "goipw"
	// goipMonDir holds an `ip` that is goip, for the monitor helper.
	goipMonDir = "/run/goip-parity-mon"

	ipDirCommand   = "dirname $(readlink -f $(command -v ip))"
	goipMonCommand = "mkdir -p " + goipMonDir + " && ln -sf \"$(command -v goip)\" " + goipMonDir + "/ip"
)

// The time limits of a command, a wait for links to settle, and a monitor
// side, whose canary alone may take 15 s and each until-ERE 5 s.
const (
	commandLimit = 60 * time.Second
	settleLimit  = 35 * time.Second
	monitorLimit = 120 * time.Second
)

// The row kinds, as the timing log names them.
const (
	kindRead    = "read"
	kindWrite   = "write"
	kindMonitor = "monitor"
	kindMonfile = "monfile"
	kindSkipped = "skipped"
)

// errNoNamespace is a namespace the helper could not make: no later row could
// be trusted, so the run ends.
var errNoNamespace = errors.New("cannot make the row's namespace")

// Config is what the driver decides.
type Config struct {
	// ReadNS and Dev are the shared dump topology's namespace and device.
	ReadNS, Dev string
	// CaptureDir is where xtcp2-nlcap writes the captures.
	CaptureDir string
	// KeepGoing captures every row even after one misses its floor.
	KeepGoing bool
}

// Runner runs rows, one at a time.
type Runner struct {
	cfg    Config
	exec   Executor
	timing *Timing
	log    io.Writer
	logErr error
	res    Result
	tried  []int // the current side's try exit statuses
}

// New is a Runner that writes its transcript to log.
func New(cfg Config, ex Executor, timing *Timing, log io.Writer) *Runner {
	return &Runner{cfg: cfg, exec: ex, timing: timing, log: log}
}

// Run runs rows in order and returns what happened. It calls progress before
// each row. After a missed floor it stops, unless KeepGoing. An error means
// the run is worth nothing.
func (r *Runner) Run(rows []goipparity.Command, progress func(done int, slug string) error) (*Result, error) {
	for i := range rows {
		c := rows[i]
		if err := progress(i, c.Slug); err != nil {
			return nil, err
		}
		r.timing.row(c.Slug, rowKind(c), len(c.Setup))
		if err := r.row(c); err != nil {
			return nil, fmt.Errorf("row %s: %w", c.Slug, err)
		}
		r.res.Rows++
		if len(r.res.Missed) > 0 && !r.cfg.KeepGoing {
			r.logf("stopping after a missed floor; pass --keep-going to continue")
			r.res.Stopped = true
			break
		}
	}
	r.timing.mark("wait")
	return &r.res, errors.Join(r.logErr, r.timing.Err())
}

func rowKind(c goipparity.Command) string {
	switch {
	case c.Monitor:
		return kindMonitor
	case c.Monfile:
		return kindMonfile
	case !c.Implemented && !c.IPStandIn:
		return kindSkipped
	case c.Write && !c.IPStandIn:
		return kindWrite
	}
	return kindRead
}

func (r *Runner) row(c goipparity.Command) error {
	if !c.Implemented && !c.IPStandIn {
		r.res.Skipped = append(r.res.Skipped, fmt.Sprintf("%s (%s)", c.Slug, c.Name))
		r.logf("SKIP %s: goip does not implement `%s` yet", c.Slug, c.Name)
		return nil
	}
	switch rowKind(c) {
	case kindMonitor:
		return r.monitorRow(c)
	case kindMonfile:
		return r.monfileRow(c)
	case kindWrite:
		return r.writeRow(c)
	}
	return r.readRow(c)
}

// side is one capture of a triple: what it runs, and where that differs from
// its siblings.
type side struct {
	name, command string
	floor         int
}

// readRow captures ip, goip, ip in one namespace: the shared dump topology,
// or, with a Setup, one of its own that all three sides read.
func (r *Runner) readRow(c goipparity.Command) error {
	ns := r.cfg.ReadNS
	if len(c.Setup) > 0 {
		ns = rowNS
		ok, err := r.setup(c, "rd")
		if err != nil {
			return err
		}
		if !ok {
			r.res.SetupRefused = append(r.res.SetupRefused, c.Slug)
			return nil
		}
		if err := r.settle(); err != nil {
			return err
		}
	}
	subject := "goip"
	if c.IPStandIn {
		subject = "ip"
	}
	argv := strings.Join(c.Argv(r.cfg.Dev), " ")
	whole := true
	for _, s := range []side{
		{goipparity.SideIPA, "ip " + argv, c.Floor},
		{goipparity.SideGoip, subject + " " + argv, c.Floor},
		{goipparity.SideIPB, "ip " + argv, c.Floor},
	} {
		name := c.Slug + "." + s.name
		command := readCommand(c, s)
		ok, err := r.capture(name, fmt.Sprintf("%s capio --proto %s %s %s %s %d '%s' %s.out",
			nlcap, c.Protocol(), ns, subdir, name, s.floor, command, name), commandLimit)
		if err != nil {
			return err
		}
		whole = whole && ok
	}
	if !whole {
		r.logf("INCOMPLETE TRIPLE %s - the comparator will report it MISSING", c.Slug)
	}
	return nil
}

// readCommand is what one side of a read row runs. A batch row's lines go in
// on stdin, and its status and "Command failed" lines to stdout after
// "batch: ", where the comparator reads them. It holds no single quote: the
// helper gets it inside a pair.
func readCommand(c goipparity.Command, s side) string {
	if c.From != "" {
		return "ip netns exec " + c.From + " " + s.command
	}
	if c.Batch == nil {
		return s.command
	}
	quoted := make([]string, len(c.Batch))
	for i, line := range c.Batch {
		quoted[i] = `"` + strings.ReplaceAll(line, `\`, `\\`) + `"`
	}
	errFile := c.Slug + "." + s.name + ".berr"
	batch := fmt.Sprintf(`printf "%%s\n" %s | %s 2>%s; echo "batch: rc $?"; sed -n "s/^Command failed/batch: &/p" %s`,
		strings.Join(quoted, " "), s.command, errFile, errFile)
	if s.name != goipparity.SideGoip || c.IPStandIn {
		return batch
	}
	// Without a write destination, a dry run fails just like a parse
	// refusal. Start each attempt with an empty file and surface any
	// request in the batch's exact stdout comparison, even on failure.
	return `export GOIP_WRITE_OUT=` + c.WriteName() + `; : >"$GOIP_WRITE_OUT" || exit 1; ` + batch +
		`; if [ -s "$GOIP_WRITE_OUT" ]; then echo "batch: unexpected write"; fi`
}

// writeRow captures ip, goip, ip, each in a new namespace, so that ip_b does
// not meet what ip_a made and every side sees the same ifindexes. goip writes
// its request to GOIP_WRITE_OUT instead of sending it, so its floor is two
// lower: no write, no NLMSG_ERROR.
func (r *Runner) writeRow(c goipparity.Command) error {
	argv := strings.Join(c.Args, " ")
	pipe, session := "", ""
	if c.Stdin != nil {
		// With no terminal, getpass reads stdin.
		pipe, session = "echo "+*c.Stdin+" | ", "setsid -w "
	}
	ip := pipe + session + "ip " + argv
	goip := fmt.Sprintf("%sGOIP_WRITE_OUT=%s/%s %sgoip %s", pipe, r.cfg.CaptureDir, c.WriteName(), session, argv)
	return r.freshSides(c, []side{
		{goipparity.SideIPA, ip, c.Floor},
		{goipparity.SideGoip, goip, c.Floor - 2},
		{goipparity.SideIPB, ip, c.Floor},
	}, commandLimit, func(name string, s side) string {
		return fmt.Sprintf("%s write --proto %s %s %s %s %d '%s'",
			nlcap, c.Protocol(), rowNS, subdir, name, s.floor, s.command)
	})
}

// monitorRow runs the row's monitor three times through xtcp2-nl-ipmon. Only
// the monitor's own binary differs: the canary and the trigger write to the
// kernel, which goip does not, so every side runs them with the pinned ip.
func (r *Runner) monitorRow(c goipparity.Command) error {
	ipDir, err := r.ipDir(c.Slug)
	if err != nil || ipDir == "" {
		return err
	}
	rc, err := r.rc(goipMonCommand)
	if err != nil {
		return err
	}
	if rc != 0 {
		r.missed(c.Slug, "no goip on the guest PATH")
		return nil
	}
	mon := fmt.Sprintf(`xtcp2-nl-ipmon %s "%s" "%s"`, c.Canary, strings.Join(c.Args, " "), c.Trigger)
	for _, re := range c.Until {
		mon += ` "` + re + `"`
	}
	command := func(monDir string) string {
		return fmt.Sprintf("NLCAP_IP_BIN=%s NLCAP_MON_BIN=%s %s", ipDir, monDir, mon)
	}
	return r.freshSides(c, []side{
		{name: goipparity.SideIPA, command: command(ipDir)},
		{name: goipparity.SideGoip, command: command(goipMonDir)},
		{name: goipparity.SideIPB, command: command(ipDir)},
	}, monitorLimit, monCapture)
}

// monfileRow replays the row's recorded file three times. The replay runs in
// the capture directory, where the driver put the file.
func (r *Runner) monfileRow(c goipparity.Command) error {
	ipDir, err := r.ipDir(c.Slug)
	if err != nil || ipDir == "" {
		return err
	}
	file := c.Args[len(c.Args)-1]
	rc, err := r.rc("test -r " + r.cfg.CaptureDir + "/" + file)
	if err != nil {
		return err
	}
	if rc != 0 {
		r.missed(c.Slug, "the input "+file+" is not readable")
		return nil
	}
	ip := ipDir + "/ip -d monitor file " + file
	return r.freshSides(c, []side{
		{name: goipparity.SideIPA, command: ip},
		{name: goipparity.SideGoip, command: fmt.Sprintf("GOIP_IP730=%d goip -d monitor file %s", c.Knob, file)},
		{name: goipparity.SideIPB, command: ip},
	}, monitorLimit, monCapture)
}

func monCapture(name string, s side) string {
	return fmt.Sprintf("%s mon %s %s %s '%s'", nlcap, rowNS, subdir, name, s.command)
}

// ipDir is the pinned ip's directory, or "" after reporting that there is none.
func (r *Runner) ipDir(slug string) (string, error) {
	rc, out, err := r.run(ipDirCommand, commandLimit)
	if err != nil {
		return "", err
	}
	dir := strings.TrimSpace(out)
	if rc != 0 || dir == "" {
		r.missed(slug, "no ip on the guest PATH")
		return "", nil
	}
	return dir, nil
}

// freshSides captures each side in a new namespace with the row's Setup. A
// refused step skips that side, which the comparator reports as MISSING.
func (r *Runner) freshSides(c goipparity.Command, sides []side, limit time.Duration, capture func(name string, s side) string) error {
	for _, s := range sides {
		name := c.Slug + "." + s.name
		ok, err := r.setup(c, s.name)
		if err != nil {
			return err
		}
		if !ok {
			r.res.SetupRefused = append(r.res.SetupRefused, name)
			continue
		}
		if err := r.settle(); err != nil {
			return err
		}
		if _, err := r.capture(name, capture(name, s), limit); err != nil {
			return err
		}
	}
	return nil
}

// setup makes the row's namespace again and runs its Setup, and says whether
// every step applied.
func (r *Runner) setup(c goipparity.Command, sideName string) (bool, error) {
	rc, out, err := r.run(nlcap+" ns-add "+rowNS, commandLimit)
	if err != nil {
		return false, err
	}
	if rc != 0 {
		return false, fmt.Errorf("%w: rc=%d: %s", errNoNamespace, rc, out)
	}
	r.tried = nil
	for _, step := range c.Setup {
		rc, err := r.step(rowNS, step)
		if err != nil {
			return false, err
		}
		if rc != 0 {
			return false, nil
		}
	}
	if len(r.tried) > 0 {
		r.res.Tries = append(r.res.Tries, Try{Slug: c.Slug, Side: sideName, RCs: r.tried})
	}
	return true, nil
}

// settle waits until linkwatch has caught up with Setup. A link's IFF_RUNNING
// can change up to a second after it comes up, and a side captured inside
// that second differs from one captured after it. A timeout is not fatal: a
// link that never settles shows in the comparison.
func (r *Runner) settle() error {
	_, out, err := r.run(nlcap+" wait-linkwatch "+rowNS+" 5", settleLimit)
	r.logf("%s", strings.TrimSpace(out))
	return err
}

// capture runs one side's capture and says whether it was kept.
func (r *Runner) capture(name, command string, limit time.Duration) (bool, error) {
	rc, out, err := r.run(command, limit)
	if err != nil {
		return false, err
	}
	if rc != 0 {
		r.missed(name, out)
		return false, nil
	}
	r.logf("%s", strings.TrimSpace(out))
	return true, nil
}

func (r *Runner) missed(name, why string) {
	r.res.Missed = append(r.res.Missed, Missed{Name: subdir + "/" + name, Why: why})
	r.logf("MISSED FLOOR %s/%s: %s", subdir, name, why)
}

// rc runs a command for its exit status.
func (r *Runner) rc(command string) (int, error) {
	rc, _, err := r.run(command, commandLimit)
	return rc, err
}

func (r *Runner) run(command string, limit time.Duration) (int, string, error) {
	start := time.Now()
	rc, out, err := r.exec.Run(command, limit)
	r.timing.command(start, time.Now(), rc, command)
	if err == nil && rc == NoExit {
		r.logf("ERROR: timeout after %s: %s", limit, command)
	}
	return rc, out, err
}

// logf writes one transcript line. The first write error ends the run's worth
// and is returned by Run.
func (r *Runner) logf(format string, args ...any) {
	if _, err := fmt.Fprintf(r.log, format+"\n", args...); err != nil && r.logErr == nil {
		r.logErr = err
	}
}
