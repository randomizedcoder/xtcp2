package goip

import "errors"

// How a failed command ends matters in a batch: do_batch reports one that
// returns nonzero and -force goes on past it, but one that calls exit() ends
// the process, -force or not. The status does not tell them apart.

// outcomeError marks how ip ends for err, where err's sentinel does not say.
type outcomeError struct {
	err      error
	exits    bool
	minusOne bool
}

func (e *outcomeError) Error() string { return e.err.Error() }
func (e *outcomeError) Unwrap() error { return e.err }

// exits marks err, unless nil, as one ip calls exit() for.
func exits(err error) error { return markOutcome(err, true) }

// returns marks err, unless nil, as one ip's command returns.
func returns(err error) error { return markOutcome(err, false) }

// exitsMinusOne marks err as one ip calls exit(-1) for, status 255.
func exitsMinusOne(err error) error {
	return &outcomeError{err: err, exits: true, minusOne: true}
}

// exitedMinusOne reports whether err carries exitsMinusOne's mark.
func exitedMinusOne(err error) bool {
	var o *outcomeError
	return errors.As(err, &o) && o.minusOne
}

func markOutcome(err error, exits bool) error {
	if err == nil {
		return nil
	}
	return &outcomeError{err: err, exits: exits}
}

// exitingErrors are the sentinels ip ends with exit(); returningErrors are
// the ones its commands return. TestOutcomeSentinels keeps them complete.
var (
	exitingErrors = []error{
		// usage(), invarg, duparg, missarg and incomplete_command: exit(-1).
		errHelpShown, ErrAddrLabelUsage, ErrNtableUsage, ErrNetconfUsage, ErrTokenUsage, ErrNetnsUsage,
		ErrTCPMetricsUsage, ErrSrUsage, ErrIoamUsage, ErrMptcpUsage, ErrFouUsage, ErrIlaUsage, ErrL2tpUsage,
		ErrMacsecUsage, ErrXfrmUsage, ErrVrfUsage, ErrMaddrUsage, ErrStatsUsage, ErrTunnelUsage, ErrMrouteUsage,
		ErrRuleUsage, ErrRouteGetUsage, ErrLinkUsage, ErrMruleFamily, ErrRouteNexthops, ErrMonitorAbort, ErrDumpFile,
		// A dump or socket failing: exit(1).
		ErrDumpTerminated, ErrSaveTerminated, ErrNeighFlushTerminated, ErrTCPMetricsDumpTerminated, ErrGenlResolve,
		ErrSrReply, ErrSrDumpTerminated, ErrIoamDumpTerminated, ErrIoamMonitor, ErrL2tpDumpTerminated,
		ErrMacsecDumpTerminated, ErrXfrmRefused, ErrXfrmDumpTerminated, ErrMonitorSetup,
	}
	returningErrors = []error{
		ErrInvalidArgument, ErrFlushIncomplete, ErrAddrLabelFlushTerminated, ErrAddrLabelDumpTerminated,
		ErrNexthopFlushTerminated, ErrRuleDumpTerminated, ErrRuleInval, ErrRouteDumpFile, ErrStatsInval, ErrStatsShow,
		ErrMptcpReply, ErrMptcpDumpTerminated, ErrMptcpSubscribe, ErrMptcpListen, ErrFouRefused, ErrFouDumpTerminated,
		ErrIlaShowArgs, ErrIlaDumpTerminated, ErrMacsecRefused, ErrTunnelRefused, ErrVrfInvalid, ErrMonitorFile,
	}
	// goipErrors are goip's own refusals, which ip has no counterpart for.
	// A -force batch goes on past them.
	goipErrors = []error{ErrNotImplemented, ErrWriteNotApplied, ErrWriteNotCompiled}
)

// exitsProcess reports whether ip ends the process for err. A mark wins over
// a sentinel, and an exiting sentinel over the ErrInvalidArgument it wraps.
// A kernel refusal with neither is one the command returns.
func exitsProcess(err error) bool {
	if isGoipRefusal(err) {
		return false
	}
	var o *outcomeError
	if errors.As(err, &o) {
		return o.exits
	}
	return matchesError(err, exitingErrors)
}

// isGoipRefusal reports a failure that is goip's own and not ip's: a form it
// does not do, or a write with nowhere to go.
func isGoipRefusal(err error) bool {
	return matchesError(err, goipErrors)
}

// matchesError reports whether err is any of targets.
func matchesError(err error, targets []error) bool {
	for _, target := range targets {
		if errors.Is(err, target) {
			return true
		}
	}
	return false
}
