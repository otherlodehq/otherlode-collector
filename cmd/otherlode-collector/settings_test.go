package main

import (
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestSettings_AreTheOnesTheCodeReadsAndTheDocsList(t *testing.T) {
	name := regexp.MustCompile(`OTHERLODE_COLLECTOR_[A-Z0-9_]+`)
	for _, file := range []string{"main.go", "../../docs/site/configuration.md"} {
		text, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		found := name.FindAllString(string(text), -1)
		slices.Sort(found)
		found = slices.Compact(found)
		if !slices.Equal(found, settings) {
			t.Errorf("%s names\n%s\nwant\n%s", file, strings.Join(found, "\n"), strings.Join(settings, "\n"))
		}
	}
}

func TestUnknownSettings(t *testing.T) {
	known := make([]string, 0, len(settings))
	for _, name := range settings {
		known = append(known, name+"=x")
	}
	for _, tt := range []struct {
		name string
		env  []string
		want []string
	}{
		{"every setting", known, nil},
		{"misspelled", []string{"OTHERLODE_COLLECTOR_FORWARD_TOKEN=k", "OTHERLODE_COLLECTOR_ADRR=:1"},
			[]string{"OTHERLODE_COLLECTOR_ADRR", "OTHERLODE_COLLECTOR_FORWARD_TOKEN"}},
		{"lower case", []string{"otherlode_collector_addr=:1"}, []string{"otherlode_collector_addr"}},
		{"a value with an equals sign", []string{"OTHERLODE_COLLECTOR_ADRR=a=b"}, []string{"OTHERLODE_COLLECTOR_ADRR"}},
		{"empty", []string{"OTHERLODE_COLLECTOR_ADRR=", "OTHERLODE_COLLECTOR_REDACT_LITERALS="}, nil},
		{"another program's", []string{"PATH=/bin", "OTHERLODE_SERVICE_NAME=shop", "REDACT_ALL=1"}, nil},
		{"Kubernetes service links", []string{
			"OTHERLODE_COLLECTOR_SERVICE_HOST=10.0.0.1",
			"OTHERLODE_COLLECTOR_SERVICE_PORT=4319",
			"OTHERLODE_COLLECTOR_SERVICE_PORT_HTTP=4319",
			"OTHERLODE_COLLECTOR_PORT=tcp://10.0.0.1:4319",
			"OTHERLODE_COLLECTOR_PORT_4319_TCP=tcp://10.0.0.1:4319",
			"OTHERLODE_COLLECTOR_PORT_4319_TCP_PROTO=tcp",
			"OTHERLODE_COLLECTOR_PORT_4319_TCP_PORT=4319",
			"OTHERLODE_COLLECTOR_PORT_4319_TCP_ADDR=10.0.0.1",
			"OTHERLODE_COLLECTOR_REDACTING_SERVICE_HOST=10.0.0.2",
			"OTHERLODE_COLLECTOR_REDACTING_PORT=tcp://10.0.0.2:4319",
		}, nil},
		{"a port that is not a service link", []string{"OTHERLODE_COLLECTOR_PORT=4319"}, []string{"OTHERLODE_COLLECTOR_PORT"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := unknownSettings(tt.env)
			if err != nil || !slices.Equal(got, tt.want) {
				t.Errorf("unknownSettings = %q, %v, want %q", got, err, tt.want)
			}
		})
	}
}

func TestUnknownSettings_MisspelledRedaction_StartupRefused(t *testing.T) {
	for _, name := range []string{
		"OTHERLODE_COLLECTOR_REDACT_LITERALS",
		"OTHERLODE_COLLECTOR_REDACT_BLOCKED_VALUES_FILE",
		"OTHERLODE_COLLECTOR_REDACTION_ALL_LITERALS",
		"OTHERLODE_REDACT_ALL_LITERALS",
		"otherlode_collector_redact_all_literals",
	} {
		_, err := unknownSettings([]string{name + "=sensitive"})
		if err == nil || !strings.HasPrefix(err.Error(), name+" ") || strings.Contains(err.Error(), "sensitive") {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
