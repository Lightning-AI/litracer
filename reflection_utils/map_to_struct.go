package reflection_utils

import (
	"reflect"
	"strings"
)

func MapToStruct(data map[string]string, target interface{}) error {
	targetValue := reflect.ValueOf(target).Elem()
	targetType := targetValue.Type()

	for i := 0; i < targetType.NumField(); i++ {
		field := targetType.Field(i)
		fieldName := field.Name

		if tag := field.Tag.Get("json"); tag != "" {
			fieldName = strings.Split(tag, ",")[0]
		}

		mapValue, ok := data[fieldName]
		if !ok {
			continue
		}
		fieldValue := targetValue.FieldByName(field.Name)
		if !fieldValue.IsValid() || !fieldValue.CanSet() {
			continue
		}

		convertedValue, err := ConvertToType(mapValue, fieldValue.Type())
		if err != nil {
			continue
		}
		fieldValue.Set(convertedValue)
		delete(data, fieldName)
	}

	argsField := targetValue.FieldByName("Args")
	if argsField.IsValid() && argsField.CanSet() && argsField.Type() == reflect.TypeOf(map[string]string{}) {
		if len(data) == 0 {
			argsField.Set(reflect.Zero(argsField.Type()))
		} else {
			argsField.Set(reflect.ValueOf(data))
		}
	}
	return nil
}
