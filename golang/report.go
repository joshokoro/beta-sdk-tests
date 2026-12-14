package main

import (
	"errors"
	"fmt"
	"strings"

	abstractions "github.com/microsoft/kiota-abstractions-go"
	"github.com/salable/go-sdk/sdk/models"
)

type outcome struct {
	name   string
	status int
	detail string
	kind   string // ok, reached, fail
}

type report struct {
	mode             string
	apiVersion       string
	observedVersions []string
	results          []outcome
}

func (r *report) add(name string, value any, err error) {
	item := outcome{name: name}
	if err == nil {
		item.kind = "ok"
		item.status = 200
		r.results = append(r.results, item)
		return
	}
	item.status = statusCode(err)
	item.detail = err.Error()
	// A typed HTTP error means the SDK built the request and decoded the body.
	// 401 on a single route is the key's permission, and 5xx is the server.
	// Status 0 is a transport or deserialization failure.
	if item.status == 0 {
		item.kind = "fail"
	} else {
		item.kind = "reached"
	}
	r.results = append(r.results, item)
	_ = value
}

func statusCode(err error) int {
	var body *models.ErrorResponseBody
	if errors.As(err, &body) && body != nil {
		return body.ResponseStatusCode
	}
	var apiErr *abstractions.ApiError
	if errors.As(err, &apiErr) && apiErr != nil {
		return apiErr.ResponseStatusCode
	}
	return 0
}

func (r *report) print() {
	var ok, reached, fail int
	for _, item := range r.results {
		switch item.kind {
		case "ok":
			ok++
		case "reached":
			reached++
		default:
			fail++
			fmt.Printf("  FAIL  %-48s status=%d %s\n", item.name, item.status, oneLine(item.detail))
		}
		if item.status == 401 || item.status >= 500 {
			fmt.Printf("  NOTE  %-48s status=%d %s\n", item.name, item.status, oneLine(item.detail))
		}
	}
	fmt.Printf("  methods=%d ok=%d reached=%d fail=%d version-headers=%v\n",
		len(r.results), ok, reached, fail, r.observedVersions)
}

func (r *report) byName() map[string]outcome {
	out := make(map[string]outcome, len(r.results))
	for _, item := range r.results {
		out[item.name] = item
	}
	return out
}

func compare(reports []*report) error {
	if len(reports) != 3 {
		return fmt.Errorf("expected 3 modes, got %d", len(reports))
	}
	pinned, explicit, absent := reports[0], reports[1], reports[2]
	if pinned.mode != "pinned" || explicit.mode != "explicit-v1" || absent.mode != "no-version-header" {
		return fmt.Errorf("unexpected mode order")
	}
	if pinned.apiVersion != "v1" || explicit.apiVersion != "v1" {
		return fmt.Errorf("client APIVersion pinned=%q explicit=%q", pinned.apiVersion, explicit.apiVersion)
	}
	if len(pinned.results) != operationCount || len(explicit.results) != operationCount || len(absent.results) != operationCount {
		return fmt.Errorf("expected %d operations, got pinned=%d explicit=%d absent=%d",
			operationCount, len(pinned.results), len(explicit.results), len(absent.results))
	}
	var problems []string
	for _, item := range pinned.results {
		if item.kind == "fail" {
			problems = append(problems, fmt.Sprintf("pinned %s failed (%d) %s", item.name, item.status, oneLine(item.detail)))
		}
	}
	for _, item := range explicit.results {
		if item.kind == "fail" {
			problems = append(problems, fmt.Sprintf("explicit-v1 %s failed (%d) %s", item.name, item.status, oneLine(item.detail)))
		}
	}
	left := pinned.byName()
	right := explicit.byName()
	fmt.Println("\nPinned vs explicit v1 status differences:")
	diffs := 0
	for name, item := range left {
		other, ok := right[name]
		if !ok {
			problems = append(problems, "missing from explicit-v1: "+name)
			continue
		}
		if item.kind != other.kind {
			problems = append(problems, fmt.Sprintf("%s pinned=%d/%s explicit=%d/%s", name, item.status, item.kind, other.status, other.kind))
		}
		if item.status != other.status {
			diffs++
			fmt.Printf("  %-48s pinned=%d explicit=%d\n", name, item.status, other.status)
		}
	}
	if diffs == 0 {
		fmt.Println("  none")
	}
	absentOK := false
	for _, header := range absent.observedVersions {
		if header == "" {
			absentOK = true
		}
		if header != "" {
			problems = append(problems, "no-version-header mode still sent version="+header)
			break
		}
	}
	if !absentOK {
		problems = append(problems, "no-version-header mode did not record an empty version header")
	}
	sentV1 := false
	for _, header := range pinned.observedVersions {
		if header == "v1" {
			sentV1 = true
		}
	}
	if !sentV1 {
		problems = append(problems, fmt.Sprintf("pinned client did not send version v1, saw %v", pinned.observedVersions))
	}
	if len(problems) == 0 {
		fmt.Printf("\nno-version-header completed %d calls. Status differences vs pinned are informational.\n", len(absent.results))
		pinnedBy := pinned.byName()
		for _, item := range absent.results {
			other := pinnedBy[item.name]
			if item.status != other.status {
				fmt.Printf("  version-diff %-48s pinned=%d absent=%d\n", item.name, other.status, item.status)
			}
		}
		return nil
	}
	return errors.New(strings.Join(problems, "\n"))
}

func oneLine(value string) string {
	value = strings.ReplaceAll(value, "\n", " ")
	if len(value) > 180 {
		return value[:180]
	}
	return value
}
