package main

import (
	"context"
	"fmt"
	"reflect"
	"regexp"
	"sort"
	"strings"

	abstractions "github.com/microsoft/kiota-abstractions-go"
	"github.com/microsoft/kiota-abstractions-go/serialization"
	jsonserialization "github.com/microsoft/kiota-serialization-json-go"
	"github.com/salable/go-sdk"
)

const missingID = "00000000-0000-0000-0000-000000000000"

var idPattern = regexp.MustCompile(`"id"\s*:\s*"([^"]+)"`)

type suite struct {
	ctx    context.Context
	mode   string
	client *salable.Salable
	report *report
	ids    map[string]string
}

type operation struct {
	name     string
	builder  reflect.Value
	parent   reflect.Value
	item     bool
	parentPath string
	verb     string
}

func runSuite(ctx context.Context, mode string, client *salable.Salable) *report {
	s := &suite{
		ctx:    ctx,
		mode:   mode,
		client: client,
		report: &report{mode: mode},
		ids:    map[string]string{},
	}
	ops := s.discover(reflect.ValueOf(client.Api))
	sort.Slice(ops, func(i, j int) bool {
		if ops[i].verb == "GET" && ops[j].verb != "GET" {
			return true
		}
		if ops[i].verb != "GET" && ops[j].verb == "GET" {
			return false
		}
		if ops[i].item != ops[j].item {
			return !ops[i].item
		}
		return ops[i].name < ops[j].name
	})
	for _, op := range ops {
		s.step(op.name, func() (any, error) { return s.call(op) })
	}
	return s.report
}

func (s *suite) discover(root reflect.Value) []operation {
	var ops []operation
	seenBuilder := map[string]bool{}
	seenOp := map[string]bool{}
	var walk func(v, parent reflect.Value, item bool, parentPath string)
	walk = func(v, parent reflect.Value, item bool, parentPath string) {
		if v.Kind() != reflect.Pointer || v.IsNil() {
			return
		}
		key := v.Type().String() + " " + urlTemplate(v)
		if seenBuilder[key] {
			return
		}
		seenBuilder[key] = true
		t := v.Type()
		for i := 0; i < t.NumMethod(); i++ {
			method := t.Method(i)
			if isNavigation(method) {
				child := v.Method(i).Call(nil)[0]
				walk(child, v, false, "")
				continue
			}
			if method.Name == "ById" && method.Type.NumIn() == 2 && method.Type.In(1).Kind() == reflect.String && method.Type.NumOut() == 1 {
				child := v.Method(i).Call([]reflect.Value{reflect.ValueOf(missingID)})[0]
				walk(child, v, true, pathOnly(urlTemplate(v)))
			}
		}
		for _, verb := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
			if _, ok := t.MethodByName(verbName(verb)); !ok {
				continue
			}
			name := verb + " " + pathOnly(urlTemplate(v))
			if seenOp[name] {
				continue
			}
			seenOp[name] = true
			ops = append(ops, operation{
				name: name, builder: v, parent: parent, item: item, parentPath: parentPath, verb: verb,
			})
		}
	}
	walk(root, reflect.Value{}, false, "")
	return ops
}

func isNavigation(method reflect.Method) bool {
	if method.Name == "WithUrl" || method.Name == "ById" || strings.Contains(method.Name, "RequestInformation") {
		return false
	}
	mt := method.Type
	if mt.NumIn() != 1 || mt.NumOut() != 1 {
		return false
	}
	out := mt.Out(0)
	return out.Kind() == reflect.Pointer && strings.HasSuffix(out.Elem().Name(), "RequestBuilder")
}

func (s *suite) call(op operation) (any, error) {
	builder := op.builder
	if op.item && op.parent.IsValid() {
		id := missingID
		if op.verb == "GET" {
			id = s.idFor(op.parentPath)
		}
		byID := op.parent.MethodByName("ById")
		if byID.IsValid() {
			builder = byID.Call([]reflect.Value{reflect.ValueOf(id)})[0]
		}
	}
	method := builder.MethodByName(verbName(op.verb))
	template := urlTemplate(builder)
	if op.verb == "GET" && strings.Contains(template, "/subscriptions/{id}") {
		if id := s.ids["/api/subscriptions"]; id != "" {
			params := builder.Elem().FieldByName("PathParameters")
			if params.IsValid() && params.Kind() == reflect.Map {
				key := reflect.ValueOf("id")
				previous := params.MapIndex(key)
				params.SetMapIndex(key, reflect.ValueOf(id))
				defer func() {
					if previous.IsValid() {
						params.SetMapIndex(key, previous)
					}
				}()
			}
		}
	}
	args := make([]reflect.Value, 0, method.Type().NumIn())
	args = append(args, reflect.ValueOf(s.ctx))
	for i := 1; i < method.Type().NumIn(); i++ {
		argType := method.Type().In(i)
		if strings.Contains(template, "/subscriptions/{id}/invoices") {
			if id := s.ids["/api/subscriptions"]; id != "" {
				args = append(args, invoiceConfig(argType, id))
				continue
			}
		}
		args = append(args, s.argument(argType))
	}
	out := method.Call(args)
	var value any
	var err error
	if len(out) == 1 {
		if e, ok := out[0].Interface().(error); ok {
			err = e
		}
	} else if len(out) >= 2 {
		if present(out[0]) {
			value = out[0].Interface()
		}
		if e, ok := out[1].Interface().(error); ok {
			err = e
		}
	}
	return value, err
}

func invoiceConfig(argType reflect.Type, id string) reflect.Value {
	if argType.Kind() != reflect.Pointer {
		return reflect.Zero(argType)
	}
	cfg := reflect.New(argType.Elem())
	queryField := cfg.Elem().FieldByName("QueryParameters")
	if !queryField.IsValid() || queryField.Kind() != reflect.Pointer {
		return cfg
	}
	query := reflect.New(queryField.Type().Elem())
	idField := query.Elem().FieldByName("Id")
	if idField.IsValid() && idField.Kind() == reflect.Pointer && idField.Type().Elem().Kind() == reflect.String {
		idField.Set(reflect.ValueOf(&id))
	}
	queryField.Set(query)
	return cfg
}

func (s *suite) idFor(parentPath string) string {
	if id := s.ids[parentPath]; id != "" {
		return id
	}
	best := ""
	for path, id := range s.ids {
		if id == "" || !strings.HasPrefix(parentPath, path) {
			continue
		}
		if len(path) > len(best) {
			best = path
		}
	}
	if best != "" {
		return s.ids[best]
	}
	return missingID
}

func (s *suite) argument(t reflect.Type) reflect.Value {
	if t.Kind() == reflect.Slice {
		return reflect.MakeSlice(t, 0, 0)
	}
	if t.Kind() == reflect.Interface && strings.Contains(t.String(), "MultipartBody") {
		body := abstractions.NewMultipartBody()
		_ = body.AddOrReplacePart("file", "application/yaml", "name: beta-sdk\n")
		return reflect.ValueOf(body)
	}
	if t.Kind() == reflect.Interface {
		for _, sample := range modelValues() {
			sampleValue := reflect.ValueOf(sample)
			if sampleValue.Type().Implements(t) {
				fresh := reflect.New(sampleValue.Type().Elem())
				s.decorate(fresh)
				return fresh
			}
		}
	}
	return reflect.Zero(t)
}

func (s *suite) decorate(value reflect.Value) {
	name := "beta-sdk-" + s.mode
	callString(value, "SetName", name)
	callString(value, "SetUrl", "https://example.com/salable-beta-sdk")
	callString(value, "SetGranteeId", name+"-grantee")
	callString(value, "SetOwner", "beta-sdk-owner")
	callString(value, "SetValue", name+"-owner")
	callString(value, "SetEmail", "beta-sdk@example.com")
	callString(value, "SetId", missingID)
	callString(value, "SetProductId", s.ids["/api/products"])
	if method := value.MethodByName("SetIsActive"); method.IsValid() && method.Type().NumIn() == 1 {
		argType := method.Type().In(0)
		if argType.Kind() == reflect.Pointer && argType.Elem().Kind() == reflect.Bool {
			active := true
			method.Call([]reflect.Value{reflect.ValueOf(&active)})
		}
	}
}

func callString(value reflect.Value, name, text string) {
	method := value.MethodByName(name)
	if !method.IsValid() || method.Type().NumIn() != 1 || text == "" {
		return
	}
	argType := method.Type().In(0)
	if argType.Kind() == reflect.Pointer && argType.Elem().Kind() == reflect.String {
		method.Call([]reflect.Value{reflect.ValueOf(&text)})
	}
}

func (s *suite) step(name string, fn func() (any, error)) {
	defer func() {
		if recovered := recover(); recovered != nil {
			s.report.add(name, nil, errString(fmt.Sprint(recovered)))
		}
	}()
	value, err := fn()
	s.report.add(name, value, err)
	if err == nil {
		if id := firstID(value); id != "" {
			if path, ok := strings.CutPrefix(name, "GET "); ok {
				s.ids[path] = id
			}
		}
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func present(v reflect.Value) bool {
	if !v.IsValid() || !v.CanInterface() {
		return false
	}
	switch v.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan:
		return !v.IsNil()
	default:
		return true
	}
}

func verbName(verb string) string {
	switch verb {
	case "GET":
		return "Get"
	case "POST":
		return "Post"
	case "PUT":
		return "Put"
	case "PATCH":
		return "Patch"
	default:
		return "Delete"
	}
}

func urlTemplate(v reflect.Value) string {
	field := v.Elem().FieldByName("UrlTemplate")
	if field.IsValid() && field.Kind() == reflect.String {
		return field.String()
	}
	return v.Type().String()
}

func pathOnly(template string) string {
	template = strings.TrimPrefix(template, "{+baseurl}")
	if i := strings.Index(template, "{?"); i >= 0 {
		template = template[:i]
	}
	return template
}

func firstID(value any) string {
	parsable, ok := value.(serialization.Parsable)
	if !ok || parsable == nil {
		return ""
	}
	writer, err := jsonserialization.NewJsonSerializationWriterFactory().GetSerializationWriter("application/json")
	if err != nil {
		return ""
	}
	if err := parsable.Serialize(writer); err != nil {
		return ""
	}
	content, err := writer.GetSerializedContent()
	if err != nil {
		return ""
	}
	match := idPattern.FindStringSubmatch(string(content))
	if len(match) < 2 {
		return ""
	}
	return match[1]
}
