package view

import (
	"path"
	"slices"
	"strings"

	"github.com/geoffmilleraz/fathom/pkg/lang"
)

// reasonNoPort is a port name that no object the reference reaches declares.
const reasonNoPort = "port-not-declared"

// k8sUnopened reports a file that may hold an object that was not read: a
// YAML or JSON file that was not opened, or a manifest written as JSON.
func k8sUnopened(file FileResult) bool {
	if file.Result.Dialect == "generic-json" {
		written := func(name string) bool {
			return slices.ContainsFunc(file.Result.Symbols, func(s lang.Symbol) bool { return s.Name == name })
		}
		return written("apiVersion") && written("kind")
	}
	switch file.Result.Skipped {
	case lang.SkipOversize, lang.SkipBusy, lang.SkipDeadline:
	default:
		if file.Err == "" {
			return false
		}
	}
	switch strings.ToLower(path.Ext(file.Path)) {
	case ".yaml", ".yml", ".json":
		return file.Result.Dialect == ""
	}
	return false
}

// k8sTargetPortLinks joins the named targetPort of a Service to the pods its
// selector matches that declare the name.
func k8sTargetPortLinks(row Link, owner k8sLinkObject, site k8sLinkSite, sites map[k8sSiteKey]k8sLinkSite, objects []k8sLinkObject, dropped []k8sDropped) []Link {
	var selectors []k8sLinkSite
	for id, other := range sites {
		if id.entity == row.From.Key && other.edge == "selects" {
			selectors = append(selectors, other)
		}
	}
	var selector k8sLinkSite
	switch {
	case site.reason != "":
		row.Reason = site.reason
	case owner.fields["group"] != "":
		row.Reason = "not-read"
	case len(selectors) == 0:
		row.Reason = "target-not-in-tree"
	case len(selectors) > 1:
		row.Reason = "ambiguous"
	default:
		selector = selectors[0]
		switch {
		case selector.reason != "":
			row.Reason = selector.reason
		case selector.empty():
			row.Reason = "target-not-in-tree"
		case !selector.valid():
			row.Reason = "unreadable"
		}
	}
	if row.Reason != "" {
		return []Link{row}
	}
	held := slices.ContainsFunc(dropped, func(d k8sDropped) bool {
		switch d.kind {
		case "", "Pod", "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "ReplicationController",
			"Job", "CronJob", "Rollout", "DeploymentConfig":
			return true
		}
		return false
	})
	return k8sPortRows(row, owner.fields["namespace"], site.target["port"], objects, held, func(candidate k8sLinkObject) (bool, bool) {
		if !candidate.coreKind("Pod") && !candidate.pod {
			return false, false
		}
		if candidate.fields["labelsUnavailable"] == "true" {
			return false, true
		}
		return selector.matches(candidate.labels), false
	})
}

// k8sBackendPortLinks joins the port name of an Ingress backend to the Service
// that declares it.
func k8sBackendPortLinks(row Link, owner k8sLinkObject, site k8sLinkSite, objects []k8sLinkObject, dropped []k8sDropped) []Link {
	name := site.target["name"]
	switch from := owner.fields["group"]; {
	case site.reason != "":
		row.Reason = site.reason
	case from != "networking.k8s.io" && from != "extensions":
		row.Reason = "not-read"
	}
	if row.Reason != "" {
		return []Link{row}
	}
	held := slices.ContainsFunc(dropped, func(d k8sDropped) bool { return d.couldName("Service", name) })
	return k8sPortRows(row, owner.fields["namespace"], site.target["port"], objects, held, func(candidate k8sLinkObject) (bool, bool) {
		return candidate.coreKind("Service") && candidate.fields["name"] == name, false
	})
}

// k8sPortRows reads the port name in every object that matches. When neither
// side writes a namespace every match is read and a link is a candidate. A
// name is missing only when a match was read and nothing may declare it.
func k8sPortRows(row Link, namespace, port string, objects []k8sLinkObject, held bool,
	match func(k8sLinkObject) (matches, unknown bool),
) []Link {
	row.Strategy = "port-name"
	var declaring []LinkEnd
	// read counts the matches that were read. unplaced, elsewhere and custom
	// are matches that may or may not be reached.
	var read int
	var unplaced, elsewhere, custom bool
	var gap string
	for _, candidate := range objects {
		matches, unknown := match(candidate)
		if !matches && !unknown {
			continue
		}
		at := candidate.fields["namespace"]
		if namespace != "" && at != "" && at != namespace {
			continue
		}
		declares := candidate.fields["ports."+port] == "true"
		switch {
		case unknown:
			gap = "needs-render"
		case namespace == "" && at != "":
			elsewhere = true
		case candidate.pod && !candidate.workload():
			custom = true
		case candidate.unreadable:
			gap = "unreadable"
		case !declares && candidate.fields["portsUnavailable"] == "true":
			gap = "needs-render"
		case namespace != "" && at == "":
			unplaced = true
			if declares {
				gap = "needs-render"
			}
		default:
			read++
			if declares {
				declaring = append(declaring, candidate.end)
			}
		}
	}
	if len(declaring) > 0 {
		row.Status = "linked"
		if namespace == "" {
			row.Status = "candidate"
		}
		var rows []Link
		for _, end := range declaring {
			row.To = &end
			rows = append(rows, row)
		}
		return rows
	}
	switch {
	case gap != "":
		row.Reason = gap
	case custom:
		row.Reason = "not-read"
	case elsewhere || read == 0 && unplaced:
		row.Reason = "needs-render"
	case read == 0 && !held:
		row.Reason = "target-not-in-tree"
	case held:
		row.Reason = "unreadable"
	default:
		row.Status, row.Reason, row.Target = "missing", reasonNoPort, &LinkEnd{Path: row.From.Path, Key: port}
	}
	return []Link{row}
}
