package reflection_utils

import (
	"fmt"
	"reflect"
	"strconv"
)

// ConvertToType attempts to convert a map value to the desired type
func ConvertToType(value interface{}, targetType reflect.Type) (reflect.Value, error) {
	v := reflect.ValueOf(value)

	// Direct type match
	if v.Type() == targetType {
		return v, nil
	}

	s, isString := value.(string)

	switch targetType.Kind() {
	case reflect.Int:
		if isString {
			i, err := strconv.Atoi(s)
			if err == nil {
				return reflect.ValueOf(i), nil
			}
		}
	case reflect.Float64:
		if isString {
			f, err := strconv.ParseFloat(s, 64)
			if err == nil {
				return reflect.ValueOf(f), nil
			}
		}
	case reflect.String:
		if isString {
			return reflect.ValueOf(s).Convert(targetType), nil
		}
		return reflect.ValueOf(fmt.Sprint(value)).Convert(targetType), nil
	case reflect.Ptr:
		elem := targetType.Elem()
		converted, err := ConvertToType(value, elem)
		if err != nil {
			return reflect.Value{}, err
		}
		ptr := reflect.New(elem)
		ptr.Elem().Set(converted)
		return ptr, nil
	default:
		if v.Type().ConvertibleTo(targetType) {
			return v.Convert(targetType), nil
		}
	}
	return reflect.Value{}, fmt.Errorf("unable to convert %v to type %v", value, targetType)
}
