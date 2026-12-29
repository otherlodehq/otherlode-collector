package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
)

const settingPrefix = "OTHERLODE_COLLECTOR_"

var settings = []string{
	"OTHERLODE_COLLECTOR_ADDR",
	"OTHERLODE_COLLECTOR_AUTH_TOKEN",
	"OTHERLODE_COLLECTOR_AUTH_TOKEN_FILE",
	"OTHERLODE_COLLECTOR_CLIENT_IP_HEADER",
	"OTHERLODE_COLLECTOR_ENVIRONMENT",
	"OTHERLODE_COLLECTOR_ENVIRONMENT_ACTION",
	"OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN",
	"OTHERLODE_COLLECTOR_FORWARD_AUTH_TOKEN_FILE",
	"OTHERLODE_COLLECTOR_FORWARD_REQUEST_TIMEOUT",
	"OTHERLODE_COLLECTOR_FORWARD_URL",
	"OTHERLODE_COLLECTOR_INSECURE_NO_AUTH",
	"OTHERLODE_COLLECTOR_LOG_LEVEL",
	"OTHERLODE_COLLECTOR_MAX_CONCURRENT_DECODES",
	"OTHERLODE_COLLECTOR_MAX_CONCURRENT_FORWARDS",
	"OTHERLODE_COLLECTOR_RATE_LIMIT_BURST",
	"OTHERLODE_COLLECTOR_RATE_LIMIT_IPV6_PREFIX",
	"OTHERLODE_COLLECTOR_RATE_LIMIT_RPS",
	"OTHERLODE_COLLECTOR_REDACT_ALL_LITERALS",
	"OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES",
	"OTHERLODE_COLLECTOR_REDACT_SECRET",
	"OTHERLODE_COLLECTOR_REDACT_SECRET_FILE",
	"OTHERLODE_COLLECTOR_SERVICE_NAMESPACE",
	"OTHERLODE_COLLECTOR_SERVICE_NAMESPACE_ACTION",
}

// Kubernetes gives every container these variables for each Service, so a
// Service named otherlode-collector puts them under settingPrefix.
var (
	serviceLinkName  = regexp.MustCompile(`_SERVICE_HOST$|_SERVICE_PORT(_[A-Z0-9_]+)?$|_PORT_[0-9]+_(TCP|UDP|SCTP)(_(PROTO|PORT|ADDR))?$`)
	serviceLinkValue = regexp.MustCompile(`^(tcp|udp|sctp)://`)
)

func unknownSettings(environ []string) (unknown []string, err error) {
	for _, entry := range environ {
		name, value, _ := strings.Cut(entry, "=")
		upper := strings.ToUpper(name)
		if value == "" || !strings.HasPrefix(upper, "OTHERLODE_") || slices.Contains(settings, name) ||
			serviceLinkName.MatchString(name) || strings.HasSuffix(name, "_PORT") && serviceLinkValue.MatchString(value) {
			continue
		}
		if strings.Contains(upper, "REDACT") {
			return nil, fmt.Errorf("%s is not a setting of the collector; "+
				"refusing to start, since a misspelled redaction setting would leave redaction off or incomplete", name)
		}
		if strings.HasPrefix(upper, settingPrefix) {
			unknown = append(unknown, name)
		}
	}
	slices.Sort(unknown)
	return unknown, nil
}
