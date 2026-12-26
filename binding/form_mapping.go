// Copyright 2014 Manu Martinez-Almeida. All rights reserved.
// Use of this source code is governed by a MIT style
// license that can be found in the LICENSE file.

package binding

import (
	"encoding"
	"errors"
	"fmt"
	"maps"
	"mime/multipart"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin/codec/json"
	"github.com/gin-gonic/gin/internal/bytesconv"
)

var (
	errUnknownType = errors.New("unknown type")

	// ErrConvertMapStringSlice can not convert to map[string][]string
	ErrConvertMapStringSlice = errors.New("can not convert to map slices of strings")

	// ErrConvertToMapString can not convert to map[string]string
	ErrConvertToMapString = errors.New("can not convert to map of strings")
)

func mapURI(ptr any, m map[string][]string) error {
	return mapFormByTag(ptr, m, "uri")
}

func mapForm(ptr any, form map[string][]string) error {
	return mapFormByTag(ptr, form, "form")
}

// MapFormWithTag maps form values onto ptr, matching them by the given struct tag (e.g. "form" or "uri").
func MapFormWithTag(ptr any, form map[string][]string, tag string) error {
	return mapFormByTag(ptr, form, tag)
}

var emptyField = reflect.StructField{}

func mapFormByTag(ptr any, form map[string][]string, tag string) error {
	// Check if ptr is a map
	ptrVal := reflect.ValueOf(ptr)
	if ptrVal.Kind() == reflect.Pointer {
		ptrVal = ptrVal.Elem()
		if ptrVal.Kind() == reflect.Map &&
			ptrVal.Type().Key().Kind() == reflect.String {
			return setFormMap(ptrVal.Interface(), form)
		}
	} else if ptrVal.Kind() == reflect.Map &&
		ptrVal.Type().Key().Kind() == reflect.String {
		return setFormMap(ptr, form)
	}

	return mappingByPtr(ptr, formSource(form), tag)
}

// setter tries to set value on a walking by fields of a struct
type setter interface {
	TrySet(
		value reflect.Value,
		field reflect.StructField,
		key string,
		opt setOptions,
	) (isSet bool, err error)
}

type formSource map[string][]string

var _ setter = formSource(nil)

// TrySet tries to set a value by request's form source (like map[string][]string)
func (form formSource) TrySet(
	value reflect.Value,
	field reflect.StructField,
	tagValue string,
	opt setOptions,
) (isSet bool, err error) {
	return setByForm(value, field, form, tagValue, opt)
}

var (
	textUnmarshalerType = reflect.TypeFor[encoding.TextUnmarshaler]()
	bindUnmarshalerType = reflect.TypeFor[BindUnmarshaler]()
	formTimeType        = reflect.TypeFor[time.Time]()
	fileHeaderType      = reflect.TypeFor[multipart.FileHeader]()
	durationType        = reflect.TypeFor[time.Duration]()
	structPlanCache     sync.Map // map[structPlanKey]*structPlan
)

type structPlanKey struct {
	typ reflect.Type
	tag string
}

type timeFormatKind uint8

const (
	timeFmtLayout timeFormatKind = iota
	timeFmtUnix
	timeFmtUnixMilli
	timeFmtUnixMicro
	timeFmtUnixNano
)

type fieldPlan struct {
	fieldIdx   int
	kind       reflect.Kind
	baseKind   reflect.Kind // element kind after unwrapping one pointer level
	baseType   reflect.Type
	anonymous  bool
	tagValue   string
	opt        setOptions
	cfTag      string
	timeFormat string
	timeKind   timeFormatKind
	timeUTC    bool
	timeLoc    string
	isTime     bool
	isFileHdr  bool
	isDuration bool
	canCustom  bool // baseType or *baseType implements BindUnmarshaler or encoding.TextUnmarshaler
	field      reflect.StructField
	subPlan    *structPlan
}

type structPlan struct {
	fields   []fieldPlan
	hasCycle bool
}

func getStructPlan(t reflect.Type, tag string) *structPlan {
	key := structPlanKey{typ: t, tag: tag}
	if cached, ok := structPlanCache.Load(key); ok {
		return cached.(*structPlan)
	}
	plan := compileStructPlan(t, tag, nil)
	actual, _ := structPlanCache.LoadOrStore(key, plan)
	return actual.(*structPlan)
}

func compileStructPlan(t reflect.Type, tag string, parents []reflect.Type) *structPlan {
	if slices.Contains(parents, t) {
		return &structPlan{hasCycle: true}
	}
	parents = append(parents, t)

	numField := t.NumField()
	fields := make([]fieldPlan, 0, numField)
	hasCycle := false

	for i := range numField {
		sf := t.Field(i)
		if sf.PkgPath != "" && !sf.Anonymous { // unexported
			continue
		}
		rawTag := sf.Tag.Get(tag)
		if rawTag == "-" {
			continue
		}

		fp := fieldPlan{
			fieldIdx:  i,
			kind:      sf.Type.Kind(),
			baseType:  sf.Type,
			anonymous: sf.Anonymous,
		}
		if fp.kind == reflect.Pointer {
			fp.baseType = sf.Type.Elem()
		}
		fp.baseKind = fp.baseType.Kind()

		tagValue, opts := head(rawTag, ",")
		if tagValue == "" {
			tagValue = sf.Name
		}
		fp.tagValue = tagValue

		var opt string
		for len(opts) > 0 {
			opt, opts = head(opts, ",")
			if k, v := head(opt, "="); k == "default" {
				fp.opt.isDefaultExists = true
				fp.opt.defaultValue = v
			} else if k, v = head(opt, "="); k == "parser" {
				fp.opt.parser = v
			}
		}

		fp.cfTag = sf.Tag.Get("collection_format")
		ptrType := reflect.PointerTo(fp.baseType)
		hasBind := ptrType.Implements(bindUnmarshalerType)
		hasText := fp.opt.parser == "encoding.TextUnmarshaler" &&
			ptrType.Implements(textUnmarshalerType)
		fp.canCustom = hasBind || hasText

		// convert semicolon-separated default values to csv-separated values for processing in setByForm
		if fp.opt.isDefaultExists &&
			(fp.baseKind == reflect.Slice || fp.baseKind == reflect.Array) {
			isCustomPtr := fp.kind == reflect.Pointer && fp.canCustom
			if !isCustomPtr && (fp.cfTag == "" || fp.cfTag == "multi" || fp.cfTag == "csv") {
				fp.opt.defaultValue = strings.ReplaceAll(fp.opt.defaultValue, ";", ",")
			}
		}

		switch fp.baseType {
		case formTimeType:
			fp.isTime = true
			tf := sf.Tag.Get("time_format")
			if tf == "" {
				tf = time.RFC3339
			}
			fp.timeFormat = tf
			switch strings.ToLower(tf) {
			case "unix":
				fp.timeKind = timeFmtUnix
			case "unixmilli":
				fp.timeKind = timeFmtUnixMilli
			case "unixmicro":
				fp.timeKind = timeFmtUnixMicro
			case "unixnano":
				fp.timeKind = timeFmtUnixNano
			default:
				fp.timeKind = timeFmtLayout
				if isUTC, _ := strconv.ParseBool(sf.Tag.Get("time_utc")); isUTC {
					fp.timeUTC = true
				}
				fp.timeLoc = sf.Tag.Get("time_location")
			}
		case fileHeaderType:
			fp.isFileHdr = true
		case durationType:
			fp.isDuration = true
		}

		// Preserve the StructField for slice/array element tags (e.g. time_format).
		if fp.baseKind == reflect.Slice || fp.baseKind == reflect.Array {
			fp.field = sf
		}

		// Handle multi-level pointers via fallback to dynamic mapping.
		switch fp.baseKind {
		case reflect.Pointer:
			hasCycle = true
		case reflect.Struct:
			sub := compileStructPlan(fp.baseType, tag, parents)
			if sub.hasCycle {
				hasCycle = true
			}
			fp.subPlan = sub
		}

		fields = append(fields, fp)
	}

	return &structPlan{fields: fields, hasCycle: hasCycle}
}

func planHasMatch(plan *structPlan, form map[string][]string) bool {
	if plan == nil {
		return false
	}
	for i := range plan.fields {
		fp := &plan.fields[i]
		if fp.baseKind != reflect.Struct || !fp.anonymous {
			if _, ok := form[fp.tagValue]; ok || fp.opt.isDefaultExists {
				return true
			}
		}
		if fp.subPlan != nil && planHasMatch(fp.subPlan, form) {
			return true
		}
	}
	return false
}

func mappingFormByPlan(
	value reflect.Value,
	plan *structPlan,
	form map[string][]string,
) (bool, error) {
	var isSet bool
	for i := range plan.fields {
		fp := &plan.fields[i]
		fv := value.Field(fp.fieldIdx)

		if fp.kind == reflect.Pointer && fv.IsNil() {
			// Skip nil pointer allocation when neither the field nor any nested field matches.
			if fp.baseKind == reflect.Struct {
				_, direct := form[fp.tagValue]
				if (fp.anonymous || (!direct && !fp.opt.isDefaultExists)) &&
					!planHasMatch(fp.subPlan, form) {
					continue
				}
			} else {
				if _, ok := form[fp.tagValue]; !ok && !fp.opt.isDefaultExists {
					continue
				}
			}
			vPtr := reflect.New(fp.baseType)
			ok, err := mappingFormField(vPtr.Elem(), fp, form)
			if err != nil {
				return false, err
			}
			if ok {
				fv.Set(vPtr)
				isSet = true
			}
			continue
		}

		if fp.kind == reflect.Pointer {
			fv = fv.Elem()
		}
		ok, err := mappingFormField(fv, fp, form)
		if err != nil {
			return false, err
		}
		isSet = isSet || ok
	}
	return isSet, nil
}

func mappingFormField(value reflect.Value, fp *fieldPlan, form map[string][]string) (bool, error) {
	if fp.baseKind != reflect.Struct || !fp.anonymous {
		vs, ok := form[fp.tagValue]
		if ok || fp.opt.isDefaultExists {
			set, err := setByFormWithPlan(value, vs, ok, fp)
			if err != nil {
				return false, err
			}
			if set {
				return true, nil
			}
		}
	}
	if fp.subPlan != nil {
		return mappingFormByPlan(value, fp.subPlan, form)
	}
	return false, nil
}

func setByFormWithPlan(
	value reflect.Value,
	vs []string,
	ok bool,
	fp *fieldPlan,
) (bool, error) {
	switch fp.baseKind {
	case reflect.Slice:
		if len(vs) == 0 {
			if !fp.opt.isDefaultExists {
				return false, nil
			}
			vs = []string{fp.opt.defaultValue}
			if fp.cfTag == "" || fp.cfTag == "multi" {
				vs = strings.Split(fp.opt.defaultValue, ",")
			}
		}
		if fp.canCustom {
			if set, err := trySetUsingParser(vs[0], value, fp.opt.parser); set {
				return set, err
			} else if set, err = trySetCustom(vs[0], value); set {
				return set, err
			}
		}
		var err error
		if vs, err = trySplitTag(vs, fp.cfTag); err != nil {
			return false, err
		}
		return true, setSlice(vs, value, fp.field, fp.opt)
	case reflect.Array:
		if len(vs) == 0 {
			if !fp.opt.isDefaultExists {
				return false, nil
			}
			vs = []string{fp.opt.defaultValue}
			if fp.cfTag == "" || fp.cfTag == "multi" {
				vs = strings.Split(fp.opt.defaultValue, ",")
			}
		}
		if fp.canCustom {
			if set, err := trySetUsingParser(vs[0], value, fp.opt.parser); set {
				return set, err
			} else if set, err = trySetCustom(vs[0], value); set {
				return set, err
			}
		}
		var err error
		if vs, err = trySplitTag(vs, fp.cfTag); err != nil {
			return false, err
		}
		if len(vs) != value.Len() {
			return false, fmt.Errorf("%q is not valid value for %s", vs, value.Type().String())
		}
		return true, setArray(vs, value, fp.field, fp.opt)
	default:
		var val string
		if !ok || len(vs) == 0 || vs[0] == "" {
			val = fp.opt.defaultValue
		} else {
			val = vs[0]
		}
		if fp.canCustom {
			if set, err := trySetUsingParser(val, value, fp.opt.parser); set {
				return set, err
			} else if set, err = trySetCustom(val, value); set {
				return set, err
			}
		}
		return true, setWithProperTypePlan(val, value, fp)
	}
}

func setWithProperTypePlan(val string, value reflect.Value, fp *fieldPlan) error {
	if fp.baseKind != reflect.String {
		val = strings.TrimSpace(val)
	}

	switch fp.baseKind {
	case reflect.Int:
		return setIntField(val, 0, value)
	case reflect.Int8:
		return setIntField(val, 8, value)
	case reflect.Int16:
		return setIntField(val, 16, value)
	case reflect.Int32:
		return setIntField(val, 32, value)
	case reflect.Int64:
		if fp.isDuration {
			return setTimeDuration(val, value)
		}
		return setIntField(val, 64, value)
	case reflect.Uint:
		return setUintField(val, 0, value)
	case reflect.Uint8:
		return setUintField(val, 8, value)
	case reflect.Uint16:
		return setUintField(val, 16, value)
	case reflect.Uint32:
		return setUintField(val, 32, value)
	case reflect.Uint64:
		return setUintField(val, 64, value)
	case reflect.Bool:
		return setBoolField(val, value)
	case reflect.Float32:
		return setFloatField(val, 32, value)
	case reflect.Float64:
		return setFloatField(val, 64, value)
	case reflect.String:
		value.SetString(val)
		return nil
	case reflect.Struct:
		if fp.isTime {
			return setTimeFieldWithPlan(val, fp, value)
		}
		if fp.isFileHdr {
			return nil
		}
		return json.API.Unmarshal(bytesconv.StringToBytes(val), value.Addr().Interface())
	case reflect.Map:
		return json.API.Unmarshal(bytesconv.StringToBytes(val), value.Addr().Interface())
	default:
		return errUnknownType
	}
}

func setTimeValue(value reflect.Value, t time.Time) {
	if value.CanAddr() {
		if tp, ok := reflect.TypeAssert[*time.Time](value.Addr()); ok {
			*tp = t
			return
		}
	}
	value.Set(reflect.ValueOf(t))
}

func setTimeFieldWithPlan(val string, fp *fieldPlan, value reflect.Value) error {
	if val == "" {
		setTimeValue(value, time.Time{})
		return nil
	}

	if fp.timeKind != timeFmtLayout {
		tv, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			return err
		}
		var t time.Time
		switch fp.timeKind {
		case timeFmtUnix:
			t = time.Unix(tv, 0)
		case timeFmtUnixMilli:
			t = time.UnixMilli(tv)
		case timeFmtUnixMicro:
			t = time.UnixMicro(tv)
		default:
			t = time.Unix(0, tv)
		}
		setTimeValue(value, t)
		return nil
	}

	l := time.Local
	if fp.timeUTC {
		l = time.UTC
	}
	if fp.timeLoc != "" {
		loc, err := time.LoadLocation(fp.timeLoc)
		if err != nil {
			return err
		}
		l = loc
	}

	t, err := time.ParseInLocation(fp.timeFormat, val, l)
	if err != nil {
		return err
	}
	setTimeValue(value, t)
	return nil
}

func mappingByPtr(ptr any, setter setter, tag string) error {
	v := reflect.ValueOf(ptr)
	if form, ok := setter.(formSource); ok && v.Kind() == reflect.Pointer && !v.IsNil() {
		elem := v.Elem()
		if elem.Kind() == reflect.Struct {
			plan := getStructPlan(elem.Type(), tag)
			if !plan.hasCycle {
				_, err := mappingFormByPlan(elem, plan, form)
				return err
			}
		}
	}
	_, err := mapping(v, emptyField, setter, tag, nil)
	return err
}

// mapping sets value from setter, walking struct fields recursively.
// parents holds the struct types whose fields are being mapped on the
// current path; a struct type that is already there is not walked again,
// which stops self-referencing types from recursing forever.
func mapping(
	value reflect.Value,
	field reflect.StructField,
	setter setter,
	tag string,
	parents []reflect.Type,
) (bool, error) {
	if field.Tag.Get(tag) == "-" { // just ignoring this field
		return false, nil
	}

	vKind := value.Kind()

	if vKind == reflect.Pointer {
		var isNew bool
		vPtr := value
		if value.IsNil() {
			isNew = true
			vPtr = reflect.New(value.Type().Elem())
		}
		isSet, err := mapping(vPtr.Elem(), field, setter, tag, parents)
		if err != nil {
			return false, err
		}
		if isNew && isSet {
			value.Set(vPtr)
		}
		return isSet, nil
	}

	if vKind != reflect.Struct || !field.Anonymous {
		ok, err := tryToSetValue(value, field, setter, tag)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}

	if vKind == reflect.Struct {
		tValue := value.Type()
		if slices.Contains(parents, tValue) {
			return false, nil
		}
		parents = append(parents, tValue)

		var isSet bool
		for i := range value.NumField() {
			sf := tValue.Field(i)
			if sf.PkgPath != "" && !sf.Anonymous { // unexported
				continue
			}
			ok, err := mapping(value.Field(i), sf, setter, tag, parents)
			if err != nil {
				return false, err
			}
			isSet = isSet || ok
		}
		return isSet, nil
	}
	return false, nil
}

type setOptions struct {
	isDefaultExists bool
	defaultValue    string
	// parser specifies what interface to use for reading the request & default values (e.g. `encoding.TextUnmarshaler`)
	parser string
}

func tryToSetValue(
	value reflect.Value,
	field reflect.StructField,
	setter setter,
	tag string,
) (bool, error) {
	var tagValue string
	var setOpt setOptions

	tagValue = field.Tag.Get(tag)
	tagValue, opts := head(tagValue, ",")

	if tagValue == "" { // default value is FieldName
		tagValue = field.Name
	}
	if tagValue == "" { // when field is "emptyField" variable
		return false, nil
	}

	var opt string
	for len(opts) > 0 {
		opt, opts = head(opts, ",")

		if k, v := head(opt, "="); k == "default" {
			setOpt.isDefaultExists = true
			setOpt.defaultValue = v
		} else if k, v = head(opt, "="); k == "parser" {
			setOpt.parser = v
		}
	}

	// convert semicolon-separated default values to csv-separated values for processing in setByForm
	if setOpt.isDefaultExists && (value.Kind() == reflect.Slice || value.Kind() == reflect.Array) {
		cfTag := field.Tag.Get("collection_format")
		// a pointer to a type with its own unmarshaler receives the default value as written
		isCustomPtr := field.Type.Kind() == reflect.Pointer &&
			hasCustomUnmarshaler(value, setOpt.parser)
		if !isCustomPtr && (cfTag == "" || cfTag == "multi" || cfTag == "csv") {
			setOpt.defaultValue = strings.ReplaceAll(setOpt.defaultValue, ";", ",")
		}
	}

	return setter.TrySet(value, field, tagValue, setOpt)
}

// hasCustomUnmarshaler reports whether setByForm hands the raw value to the type's own unmarshaler.
func hasCustomUnmarshaler(value reflect.Value, parser string) bool {
	ptr := value.Addr().Interface()
	if parser == "encoding.TextUnmarshaler" {
		if _, ok := ptr.(encoding.TextUnmarshaler); ok {
			return true
		}
	}
	_, ok := ptr.(BindUnmarshaler)
	return ok
}

// BindUnmarshaler is the interface used to wrap the UnmarshalParam method.
type BindUnmarshaler interface {
	// UnmarshalParam decodes and assigns a value from a form or query param.
	UnmarshalParam(param string) error
}

// trySetCustom tries to set a custom type value
// If the value implements the BindUnmarshaler interface, it will be used to set the value, we will return `true`
// to skip the default value setting.
func trySetCustom(val string, value reflect.Value) (isSet bool, err error) {
	if v, ok := reflect.TypeAssert[BindUnmarshaler](value.Addr()); ok {
		return true, v.UnmarshalParam(val)
	}
	return false, nil
}

// trySetUsingParser tries to set a custom type value based on the presence of the "parser" tag on the field.
// If the parser tag does not exist or does not match any of the supported parsers, gin will skip over this.
func trySetUsingParser(val string, value reflect.Value, parser string) (isSet bool, err error) {
	if parser != "encoding.TextUnmarshaler" {
		return false, nil
	}
	v, ok := reflect.TypeAssert[encoding.TextUnmarshaler](value.Addr())
	if !ok {
		return false, nil
	}
	return true, v.UnmarshalText([]byte(val))
}

func trySplit(vs []string, field reflect.StructField) (newVs []string, err error) {
	return trySplitTag(vs, field.Tag.Get("collection_format"))
}

func trySplitTag(vs []string, cfTag string) (newVs []string, err error) {
	if cfTag == "" || cfTag == "multi" {
		return vs, nil
	}

	var sep string
	switch cfTag {
	case "csv":
		sep = ","
	case "ssv":
		sep = " "
	case "tsv":
		sep = "\t"
	case "pipes":
		sep = "|"
	default:
		return vs, fmt.Errorf(
			"%s is not supported in the collection_format. (multi, csv, ssv, tsv, pipes)",
			cfTag,
		)
	}

	totalLength := 0
	for _, v := range vs {
		totalLength += strings.Count(v, sep) + 1
	}
	newVs = make([]string, 0, totalLength)
	for _, v := range vs {
		newVs = slices.AppendSeq(newVs, strings.SplitSeq(v, sep))
	}

	return newVs, nil
}

func setByForm(
	value reflect.Value,
	field reflect.StructField,
	form map[string][]string,
	tagValue string,
	opt setOptions,
) (isSet bool, err error) {
	vs, ok := form[tagValue]
	if !ok && !opt.isDefaultExists {
		return false, nil
	}

	switch value.Kind() {
	case reflect.Slice:
		if len(vs) == 0 {
			if !opt.isDefaultExists {
				return false, nil
			}

			vs = []string{opt.defaultValue}
			// pre-process the default value for multi if present
			cfTag := field.Tag.Get("collection_format")
			if cfTag == "" || cfTag == "multi" {
				vs = strings.Split(opt.defaultValue, ",")
			}
		}

		if ok, err = trySetUsingParser(vs[0], value, opt.parser); ok {
			return ok, err
		} else if ok, err = trySetCustom(vs[0], value); ok {
			return ok, err
		}

		if vs, err = trySplit(vs, field); err != nil {
			return false, err
		}

		return true, setSlice(vs, value, field, opt)
	case reflect.Array:
		if len(vs) == 0 {
			if !opt.isDefaultExists {
				return false, nil
			}

			vs = []string{opt.defaultValue}
			// pre-process the default value for multi if present
			cfTag := field.Tag.Get("collection_format")
			if cfTag == "" || cfTag == "multi" {
				vs = strings.Split(opt.defaultValue, ",")
			}
		}

		if ok, err = trySetUsingParser(vs[0], value, opt.parser); ok {
			return ok, err
		} else if ok, err = trySetCustom(vs[0], value); ok {
			return ok, err
		}

		if vs, err = trySplit(vs, field); err != nil {
			return false, err
		}

		if len(vs) != value.Len() {
			return false, fmt.Errorf("%q is not valid value for %s", vs, value.Type().String())
		}

		return true, setArray(vs, value, field, opt)
	default:
		var val string
		if !ok || len(vs) == 0 || (len(vs) > 0 && vs[0] == "") {
			val = opt.defaultValue
		} else if len(vs) > 0 {
			val = vs[0]
		}

		if ok, err = trySetUsingParser(val, value, opt.parser); ok {
			return ok, err
		} else if ok, err = trySetCustom(val, value); ok {
			return ok, err
		}
		return true, setWithProperType(val, value, field, opt)
	}
}

func setWithProperType(
	val string,
	value reflect.Value,
	field reflect.StructField,
	opt setOptions,
) error {
	// this if-check is required for parsing nested types like []MyId, where MyId is [12]byte
	if ok, err := trySetUsingParser(val, value, opt.parser); ok {
		return err
	} else if ok, err = trySetCustom(val, value); ok {
		return err
	}

	// If it is a string type, no spaces are removed, and the user data is not modified here
	if value.Kind() != reflect.String {
		val = strings.TrimSpace(val)
	}

	switch value.Kind() {
	case reflect.Int:
		return setIntField(val, 0, value)
	case reflect.Int8:
		return setIntField(val, 8, value)
	case reflect.Int16:
		return setIntField(val, 16, value)
	case reflect.Int32:
		return setIntField(val, 32, value)
	case reflect.Int64:
		if _, ok := reflect.TypeAssert[time.Duration](value); ok {
			return setTimeDuration(val, value)
		}
		return setIntField(val, 64, value)
	case reflect.Uint:
		return setUintField(val, 0, value)
	case reflect.Uint8:
		return setUintField(val, 8, value)
	case reflect.Uint16:
		return setUintField(val, 16, value)
	case reflect.Uint32:
		return setUintField(val, 32, value)
	case reflect.Uint64:
		return setUintField(val, 64, value)
	case reflect.Bool:
		return setBoolField(val, value)
	case reflect.Float32:
		return setFloatField(val, 32, value)
	case reflect.Float64:
		return setFloatField(val, 64, value)
	case reflect.String:
		value.SetString(val)
	case reflect.Struct:
		switch value.Interface().(type) {
		case time.Time:
			return setTimeField(val, field, value)
		case multipart.FileHeader:
			return nil
		}
		return json.API.Unmarshal(bytesconv.StringToBytes(val), value.Addr().Interface())
	case reflect.Map:
		return json.API.Unmarshal(bytesconv.StringToBytes(val), value.Addr().Interface())
	case reflect.Pointer:
		if !value.Elem().IsValid() {
			value.Set(reflect.New(value.Type().Elem()))
		}
		return setWithProperType(val, value.Elem(), field, opt)
	default:
		return errUnknownType
	}
	return nil
}

func setIntField(val string, bitSize int, field reflect.Value) error {
	if val == "" {
		val = "0"
	}
	intVal, err := strconv.ParseInt(val, 10, bitSize)
	if err == nil {
		field.SetInt(intVal)
	}
	return err
}

func setUintField(val string, bitSize int, field reflect.Value) error {
	if val == "" {
		val = "0"
	}
	uintVal, err := strconv.ParseUint(val, 10, bitSize)
	if err == nil {
		field.SetUint(uintVal)
	}
	return err
}

func setBoolField(val string, field reflect.Value) error {
	if val == "" {
		val = "false"
	}
	boolVal, err := strconv.ParseBool(val)
	if err == nil {
		field.SetBool(boolVal)
	}
	return err
}

func setFloatField(val string, bitSize int, field reflect.Value) error {
	if val == "" {
		val = "0.0"
	}
	floatVal, err := strconv.ParseFloat(val, bitSize)
	if err == nil {
		field.SetFloat(floatVal)
	}
	return err
}

func setTimeField(val string, structField reflect.StructField, value reflect.Value) error {
	timeFormat := structField.Tag.Get("time_format")
	if timeFormat == "" {
		timeFormat = time.RFC3339
	}

	if val == "" {
		setTimeValue(value, time.Time{})
		return nil
	}

	switch tf := strings.ToLower(timeFormat); tf {
	case "unix", "unixmilli", "unixmicro", "unixnano":
		tv, err := strconv.ParseInt(val, 10, 64)
		if err != nil {
			return err
		}

		var t time.Time
		switch tf {
		case "unix":
			t = time.Unix(tv, 0)
		case "unixmilli":
			t = time.UnixMilli(tv)
		case "unixmicro":
			t = time.UnixMicro(tv)
		default:
			t = time.Unix(0, tv)
		}

		setTimeValue(value, t)
		return nil
	}

	l := time.Local
	if isUTC, _ := strconv.ParseBool(structField.Tag.Get("time_utc")); isUTC {
		l = time.UTC
	}

	if locTag := structField.Tag.Get("time_location"); locTag != "" {
		loc, err := time.LoadLocation(locTag)
		if err != nil {
			return err
		}
		l = loc
	}

	t, err := time.ParseInLocation(timeFormat, val, l)
	if err != nil {
		return err
	}

	setTimeValue(value, t)
	return nil
}

func setArray(vals []string, value reflect.Value, field reflect.StructField, opt setOptions) error {
	for i, s := range vals {
		err := setWithProperType(s, value.Index(i), field, opt)
		if err != nil {
			return err
		}
	}
	return nil
}

func setSlice(vals []string, value reflect.Value, field reflect.StructField, opt setOptions) error {
	slice := reflect.MakeSlice(value.Type(), len(vals), len(vals))
	err := setArray(vals, slice, field, opt)
	if err != nil {
		return err
	}
	value.Set(slice)
	return nil
}

func setTimeDuration(val string, value reflect.Value) error {
	if val == "" {
		val = "0"
	}

	d, err := time.ParseDuration(val)
	if err != nil {
		return err
	}
	value.Set(reflect.ValueOf(d))
	return nil
}

func head(str, sep string) (head, tail string) {
	head, tail, _ = strings.Cut(str, sep)
	return head, tail
}

func setFormMap(ptr any, form map[string][]string) error {
	el := reflect.TypeOf(ptr).Elem()

	if el.Kind() == reflect.Slice {
		ptrMap, ok := ptr.(map[string][]string)
		if !ok {
			return ErrConvertMapStringSlice
		}
		maps.Copy(ptrMap, form)

		return nil
	}

	ptrMap, ok := ptr.(map[string]string)
	if !ok {
		return ErrConvertToMapString
	}
	for k, v := range form {
		if len(v) == 0 {
			continue
		}
		ptrMap[k] = v[len(v)-1] // pick last
	}

	return nil
}
