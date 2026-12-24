package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/hashicorp/terraform-plugin-framework/attr"
	"github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"github.com/hashicorp/terraform-plugin-framework/types/basetypes"

	"github.com/takos-inc/takoform-provider-sdk-go/tfprovider"
)

// edgeObjectToWire converts a wholly known types.Object into a Takoform v1 wire
// JSON map, extending tfprovider.ObjectToWire with Float64 and MapNestedAttribute.
func edgeObjectToWire(ctx context.Context, value types.Object, attrs map[string]schema.Attribute) (map[string]any, error) {
	return convertObjectToWire(ctx, value, attrs, false, nil)
}

// edgePartialObjectToWire converts a possibly partially unknown types.Object into
// a wire map, substituting unknownSentinel wherever values are unknown.
func edgePartialObjectToWire(ctx context.Context, value types.Object, attrs map[string]schema.Attribute, unknownSentinel any) (map[string]any, error) {
	return convertObjectToWire(ctx, value, attrs, true, unknownSentinel)
}

func convertObjectToWire(ctx context.Context, value types.Object, attrs map[string]schema.Attribute, allowUnknown bool, unknownSentinel any) (map[string]any, error) {
	out := make(map[string]any, len(attrs))
	for key, attribute := range attrs {
		item := value.Attributes()[key]
		if item == nil {
			if allowUnknown {
				continue
			}
			return nil, fmt.Errorf("spec.%s is missing", key)
		}
		if item.IsUnknown() {
			if allowUnknown {
				out[tfprovider.SnakeToCamel(key)] = unknownSentinel
				continue
			}
			return nil, fmt.Errorf("spec.%s must be wholly known", key)
		}
		if item.IsNull() {
			continue
		}
		wire, err := convertValueToWire(ctx, item, attribute, allowUnknown, unknownSentinel)
		if err != nil {
			return nil, fmt.Errorf("spec.%s: %w", key, err)
		}
		out[tfprovider.SnakeToCamel(key)] = wire
	}
	return out, nil
}

func convertValueToWire(ctx context.Context, value attr.Value, attribute schema.Attribute, allowUnknown bool, unknownSentinel any) (any, error) {
	if value.IsUnknown() {
		if allowUnknown {
			return unknownSentinel, nil
		}
		return nil, errors.New("required value is unknown")
	}
	if value.IsNull() {
		return nil, errors.New("required value is null")
	}
	switch v := value.(type) {
	case basetypes.StringValuable:
		sv, diags := v.ToStringValue(ctx)
		if diags.HasError() {
			return nil, errors.New("invalid string value")
		}
		return sv.ValueString(), nil
	case types.Int64:
		return json.Number(strconv.FormatInt(v.ValueInt64(), 10)), nil
	case types.Float64:
		return json.Number(strconv.FormatFloat(v.ValueFloat64(), 'f', -1, 64)), nil
	case types.Bool:
		return v.ValueBool(), nil
	case types.Object:
		nested, ok := attribute.(schema.SingleNestedAttribute)
		if !ok {
			return nil, errors.New("unexpected nested object")
		}
		return convertObjectToWire(ctx, v, nested.Attributes, allowUnknown, unknownSentinel)
	case types.List:
		return convertCollectionToWire(ctx, v.Elements(), attribute, false, allowUnknown, unknownSentinel)
	case types.Set:
		return convertCollectionToWire(ctx, v.Elements(), attribute, true, allowUnknown, unknownSentinel)
	case types.Map:
		if nested, ok := attribute.(schema.MapNestedAttribute); ok {
			elemAttr := schema.SingleNestedAttribute{Attributes: nested.NestedObject.Attributes}
			out := make(map[string]any, len(v.Elements()))
			for name, elem := range v.Elements() {
				converted, err := convertValueToWire(ctx, elem, elemAttr, allowUnknown, unknownSentinel)
				if err != nil {
					return nil, fmt.Errorf("%s: %w", name, err)
				}
				out[name] = converted
			}
			return out, nil
		}
		out := make(map[string]any, len(v.Elements()))
		for name, elem := range v.Elements() {
			if elem.IsUnknown() {
				if allowUnknown {
					out[name] = unknownSentinel
					continue
				}
				return nil, errors.New("string map values must be wholly known")
			}
			str, ok := elem.(types.String)
			if !ok || str.IsNull() {
				return nil, errors.New("string map values must be non-null strings")
			}
			out[name] = str.ValueString()
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported typed spec attribute %T", value)
	}
}

func convertCollectionToWire(ctx context.Context, elements []attr.Value, attribute schema.Attribute, unordered, allowUnknown bool, unknownSentinel any) ([]any, error) {
	var itemAttr schema.Attribute
	switch nested := attribute.(type) {
	case schema.ListNestedAttribute:
		itemAttr = schema.SingleNestedAttribute{Attributes: nested.NestedObject.Attributes}
	case schema.SetNestedAttribute:
		itemAttr = schema.SingleNestedAttribute{Attributes: nested.NestedObject.Attributes}
	default:
		itemAttr = schema.StringAttribute{}
	}
	out := make([]any, 0, len(elements))
	for _, elem := range elements {
		converted, err := convertValueToWire(ctx, elem, itemAttr, allowUnknown, unknownSentinel)
		if err != nil {
			return nil, err
		}
		out = append(out, converted)
	}
	if unordered && !allowUnknown {
		var sortErr error
		sort.Slice(out, func(i, j int) bool {
			left, err := tfprovider.CanonicalJSON(out[i])
			if err != nil {
				sortErr = err
				return false
			}
			right, err := tfprovider.CanonicalJSON(out[j])
			if err != nil {
				sortErr = err
				return false
			}
			return left < right
		})
		if sortErr != nil {
			return nil, errors.New("unordered collection cannot be encoded as strict JSON")
		}
	}
	return out, nil
}

// edgeWireToObject converts a Host wire JSON map into a types.Object matching attrs,
// supporting Float64Attribute and MapNestedAttribute in addition to tfprovider defaults.
func edgeWireToObject(ctx context.Context, wire map[string]any, attrs map[string]schema.Attribute) (types.Object, error) {
	if wire == nil {
		wire = map[string]any{}
	}
	raw, err := tfprovider.CanonicalJSON(wire)
	if err != nil {
		return types.Object{}, errors.New("wire spec cannot be encoded as strict JSON")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.UseNumber()
	var decoded map[string]any
	if err := dec.Decode(&decoded); err != nil {
		return types.Object{}, errors.New("wire spec is not strict JSON")
	}
	return convertWireToObject(ctx, decoded, attrs)
}

func convertWireToObject(ctx context.Context, wire map[string]any, attrs map[string]schema.Attribute) (types.Object, error) {
	attrTypes := make(map[string]attr.Type, len(attrs))
	values := make(map[string]attr.Value, len(attrs))
	for name, attribute := range attrs {
		attrTypes[name] = attribute.GetType()
		wireKey := tfprovider.SnakeToCamel(name)
		item, exists := wire[wireKey]
		if !exists || item == nil {
			nullVal, err := tfprovider.NullForType(ctx, attribute.GetType())
			if err != nil {
				return types.Object{}, fmt.Errorf("spec.%s: %w", name, err)
			}
			values[name] = nullVal
			continue
		}
		val, err := convertWireToValue(ctx, attribute, item)
		if err != nil {
			return types.Object{}, fmt.Errorf("spec.%s is invalid: %w", name, err)
		}
		values[name] = val
	}
	object, diags := types.ObjectValue(attrTypes, values)
	if diags.HasError() {
		return types.Object{}, errors.New("wire spec cannot enter typed state")
	}
	return object, nil
}

func convertWireToValue(ctx context.Context, attribute schema.Attribute, wire any) (attr.Value, error) {
	switch typed := attribute.(type) {
	case schema.StringAttribute:
		value, ok := wire.(string)
		if !ok {
			return nil, errors.New("expected string")
		}
		if typed.CustomType != nil {
			customValue, diags := typed.CustomType.ValueFromString(ctx, types.StringValue(value))
			if diags.HasError() {
				return nil, errors.New("invalid custom string value")
			}
			return customValue, nil
		}
		return types.StringValue(value), nil
	case schema.Int64Attribute:
		num, ok := wire.(json.Number)
		if !ok {
			return nil, errors.New("expected integer")
		}
		value, err := num.Int64()
		if err != nil {
			return nil, err
		}
		return types.Int64Value(value), nil
	case schema.Float64Attribute:
		num, ok := wire.(json.Number)
		if !ok {
			return nil, errors.New("expected number")
		}
		value, err := num.Float64()
		if err != nil {
			return nil, err
		}
		return types.Float64Value(value), nil
	case schema.BoolAttribute:
		value, ok := wire.(bool)
		if !ok {
			return nil, errors.New("expected boolean")
		}
		return types.BoolValue(value), nil
	case schema.MapAttribute:
		object, ok := wire.(map[string]any)
		if !ok {
			return nil, errors.New("expected string map")
		}
		values := make(map[string]attr.Value, len(object))
		for name, raw := range object {
			value, ok := raw.(string)
			if !ok {
				return nil, errors.New("expected string map")
			}
			values[name] = types.StringValue(value)
		}
		result, diags := types.MapValue(typed.ElementType, values)
		if diags.HasError() {
			return nil, errors.New("invalid string map")
		}
		return result, nil
	case schema.MapNestedAttribute:
		object, ok := wire.(map[string]any)
		if !ok {
			return nil, errors.New("expected nested map")
		}
		values := make(map[string]attr.Value, len(object))
		for name, raw := range object {
			elemObj, ok := raw.(map[string]any)
			if !ok {
				return nil, errors.New("expected object entry in map")
			}
			val, err := convertWireToObject(ctx, elemObj, typed.NestedObject.Attributes)
			if err != nil {
				return nil, err
			}
			values[name] = val
		}
		mapType, ok := typed.GetType().(basetypes.MapType)
		if !ok {
			return nil, errors.New("invalid nested map schema")
		}
		result, diags := types.MapValue(mapType.ElemType, values)
		if diags.HasError() {
			return nil, errors.New("invalid nested map")
		}
		return result, nil
	case schema.SingleNestedAttribute:
		object, ok := wire.(map[string]any)
		if !ok {
			return nil, errors.New("expected object")
		}
		return convertWireToObject(ctx, object, typed.Attributes)
	case schema.ListAttribute:
		list, ok := wire.([]any)
		if !ok {
			return nil, errors.New("expected list")
		}
		values := make([]attr.Value, 0, len(list))
		for _, item := range list {
			value, ok := item.(string)
			if !ok {
				return nil, errors.New("expected string list")
			}
			values = append(values, types.StringValue(value))
		}
		result, diags := types.ListValue(typed.ElementType, values)
		if diags.HasError() {
			return nil, errors.New("invalid list")
		}
		return result, nil
	case schema.SetAttribute:
		list, ok := wire.([]any)
		if !ok {
			return nil, errors.New("expected string set")
		}
		values := make([]attr.Value, 0, len(list))
		for _, item := range list {
			value, ok := item.(string)
			if !ok {
				return nil, errors.New("expected string set")
			}
			values = append(values, types.StringValue(value))
		}
		result, diags := types.SetValue(typed.ElementType, values)
		if diags.HasError() {
			return nil, errors.New("invalid set")
		}
		return result, nil
	default:
		return nil, fmt.Errorf("unsupported typed spec attribute %T", attribute)
	}
}
