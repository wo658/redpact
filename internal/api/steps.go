package api

import (
	"github.com/wo658/redpact/internal/config"
	"github.com/wo658/redpact/internal/evidence"
	"github.com/wo658/redpact/internal/report"
)

// The commands a next names.
const (
	TestCommand   = "redpact test"
	FullCommand   = "redpact test --full"
	SubmitCommand = "redpact result --summary-file <file>"
)

// The manual sections a next names; GuideSections lists them all.
const (
	GuideWorkflow      = "Workflow"
	GuideTestOutput    = "redpact test output"
	GuideWorkReport    = "Work report"
	GuideErrors        = "Error codes"
	GuideSetupSettings = "setup: A repository's settings"
	GuideSetupProject  = "setup: A project"
	GuideSetupDiagram  = "setup: Drawing the architecture"
	GuideSetupErrors   = "setup: Error codes"
)

// GuideSections are the sections a next can name; a test holds each to a
// heading of the manual.
var GuideSections = []string{
	GuideWorkflow, GuideTestOutput, GuideWorkReport, GuideErrors,
	GuideSetupSettings, GuideSetupProject, GuideSetupDiagram, GuideSetupErrors,
}

// reportSettings is what an answer with next says of style: the settings
// when next submits a report, nil otherwise.
func reportSettings(next *Next, style config.Report) *ReportSettings {
	if next == nil || next.Command != SubmitCommand {
		return nil
	}
	return reportSettingsOf(style)
}

// reportSettingsOf is style as an answer tells it.
func reportSettingsOf(style config.Report) *ReportSettings {
	s := style.Over(config.Report{})
	return &ReportSettings{Language: s.Language, Format: s.Format, Style: s.Style}
}

var (
	runTests  = &Next{Command: FullCommand, Guide: GuideWorkReport}
	submit    = &Next{Command: SubmitCommand, Guide: GuideWorkReport}
	waitHere  = &Next{Guide: GuideWorkReport}
	errorNext = &Next{Guide: GuideErrors}
)

// reportNext is what the report's state asks of the agent. A delivery
// comes first, then open change requests: nothing else matters until they
// are met.
func reportNext(v report.View) *Next {
	asked := false
	for _, c := range v.ChangeRequests {
		asked = asked || c.Open
	}
	if next := deliveryNext(v.State, v.Delivery, asked); next != nil {
		return next
	}
	if asked {
		return runTests
	}
	ready := v.Facts.Verdict != nil && v.Facts.Verdict.State == evidence.StateReady
	switch {
	case !ready && (v.State == evidence.ReportStateDraft || v.Summary == nil || v.Summary.Stale):
		return runTests
	case v.State == evidence.ReportStateDraft || v.Summary == nil || v.Summary.Stale:
		return submit
	case !ready:
		// A person reviews the report and sees this verdict.
		return runTests
	}
	return waitHere
}

// deliveryNext is what a delivery asks of the agent, or nil when the
// report is in no merge state or the failed merge leaves it to the rest
// of the report. Merging and pushing are a person's decision, so no next
// asks for them.
func deliveryNext(state evidence.ReportState, d evidence.Delivery, asked bool) *Next {
	switch state {
	case evidence.ReportStateMerging, evidence.ReportStateMerged, evidence.ReportStatePROpen:
		return waitHere
	case evidence.ReportStateMergeFailed:
	default:
		return nil
	}
	switch d.Reason {
	case evidence.DeliveryReasonConflict, evidence.DeliveryReasonTestsFailed,
		evidence.DeliveryReasonAgentFailed, evidence.DeliveryReasonAgentOverreach,
		evidence.DeliveryReasonUncommitted, evidence.DeliveryReasonBaseNotMerged:
		return runTests
	case evidence.DeliveryReasonStale:
		// What moved on is in the report: requests, summary or verdict.
		return nil
	}
	if asked {
		return runTests
	}
	return waitHere
}
